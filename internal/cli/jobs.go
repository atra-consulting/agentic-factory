package cli

// The cloud jobs `guard` and `fetch`, as factory/guard_cmd.py and
// factory/fetch.py with their commands in factory/cli.py.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/adapters"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/config"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/effects"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/envcheck"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/fetch"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/gitrepo"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/guard"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/httpclient"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/roles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/runfiles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/snapshot"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/trackers"
)

// The largest code export (OQ 44).
const maxTarball = 200 * 1024 * 1024

type job struct {
	repo, workdir string
	env           map[string]string
	stderr        io.Writer
	options       Options
}

// failure is the exit code and message of an error.
func failure(err error) (int, string) {
	var stop exit
	var coded *exits.Error
	var tracker *trackers.ExitError
	var transport *httpclient.Error
	var git *gitrepo.Error
	var check *fetch.Failed
	switch {
	case errors.As(err, &stop):
		return stop.code, stop.message
	case errors.As(err, &coded):
		return coded.Code, coded.Message
	case errors.As(err, &tracker):
		return int(tracker.Code), tracker.Message
	case errors.As(err, &transport):
		return exitTransport, transport.Message
	case errors.As(err, &git):
		return exitTransport, git.Message
	case errors.As(err, &check):
		if check.Bug {
			return exitCrash, check.Message
		}
		return exitCheckFailed, check.Message
	}
	return exitCrash, err.Error()
}

func crash(message string) error { return exit{exitCrash, message} }

// start is the init gate, the config and the work folder, in that order.
func (j *job) start() (any, int, error) {
	if missing := config.InitProblems(j.repo); len(missing) > 0 {
		fmt.Fprintln(j.stderr, pycompat.Printable("factory: init is not complete; run `factory init`: "+strings.Join(missing, "; ")))
		return nil, exitInitIncomplete, nil
	}
	cfg, err := loadConfig(j.repo)
	if j.workdir == "" {
		j.workdir = j.env["FACTORY_WORKDIR"]
	}
	if j.workdir == "" {
		j.workdir = "."
	}
	return cfg, 0, err
}

func (j *job) checkEnv(name string) error {
	problems := envcheck.Check(name, j.env)
	if len(problems) == 0 {
		return nil
	}
	more := ""
	if len(problems) > 5 {
		more = fmt.Sprintf("; and %d more", len(problems)-5)
	}
	return crash("environment refused: " + strings.Join(problems[:min(5, len(problems))], "; ") + more)
}

func (j *job) effective(raw any) (*strictjson.Object, error) {
	report, err := config.Validate(raw, j.repo)
	if err != nil {
		return nil, err
	}
	if len(report.Problems) > 0 {
		return nil, invalid(fmt.Sprintf("config invalid: %d problem(s)", len(report.Problems)))
	}
	cfg, _, err := config.Effective(raw)
	return cfg, err
}

// encodable says whether every string is UTF-8. Python cannot write others.
func encodable(v any) bool {
	switch t := v.(type) {
	case string:
		return utf8.ValidString(t)
	case []any:
		return !slices.ContainsFunc(t, func(e any) bool { return !encodable(e) })
	case *strictjson.Object:
		return !slices.ContainsFunc(t.Keys, func(k string) bool { return !utf8.ValidString(k) || !encodable(t.Value(k)) })
	}
	return true
}

// writeJSON writes a file in one step.
func writeJSON(path string, doc any) error {
	if !encodable(doc) {
		return crash("cannot write " + filepath.Base(path) + ": a value is not UTF-8")
	}
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp")
	if err := os.WriteFile(tmp, []byte(strictjson.Dumps(doc, strictjson.Style{Indent: true})+"\n"), 0o666); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// outputs writes GitHub step outputs, when the runner gives a file.
func (j *job) outputs(pairs ...[2]string) error {
	path := j.env["GITHUB_OUTPUT"]
	if path == "" {
		return nil
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o666)
	if err != nil {
		return err
	}
	for _, pair := range pairs {
		if strings.Contains(pair[1], "\n") {
			err = crash("step output holds a newline")
			break
		}
		if _, err = fmt.Fprintf(file, "%s=%s\n", pair[0], pair[1]); err != nil {
			break
		}
	}
	return errors.Join(err, file.Close())
}

// sources are the real adapters: tracker with the tracker token, host and
// mirror with the Git token. API and Git URLs are fixed: no variable can
// redirect a token (12.4).
func (j *job) sources(cfg *strictjson.Object) (snapshot.Sources, error) {
	none := snapshot.Sources{}
	trackerToken, gitToken := j.env["FACTORY_TRACKER_TOKEN"], j.env["FACTORY_GIT_TOKEN"]
	if trackerToken == "" || gitToken == "" {
		return none, crash("FACTORY_TRACKER_TOKEN and FACTORY_GIT_TOKEN must be set")
	}
	host := roles.Section(cfg, "git_host")
	name := roles.Text(host, "repo")
	tracker, _, err := trackers.Make(cfg, trackerToken, j.options.Transport, nil)
	if err != nil {
		return none, err
	}
	client, err := httpclient.New("https://api.github.com", gitToken, j.options.Transport, httpclient.Options{})
	if err != nil {
		return none, err
	}
	github, err := adapters.NewGitHubHost(client, name, roles.Text(host, "status_context"), 0)
	if err != nil {
		return none, err
	}
	mirror, err := gitrepo.Open(filepath.Join(j.workdir, "mirror.git"), "https://github.com/"+name+".git",
		gitrepo.Options{Token: gitToken, PathEnv: j.envOr("PATH", "/bin:/usr/bin")})
	if err != nil {
		return none, err
	}
	teams, _ := tracker.(snapshot.Teams)
	return snapshot.Sources{Tracker: tracker, Teams: teams, Host: github, Repo: mirror}, nil
}

// The input commit each phase works on (6.7), from in/guard.json fields.
var inputCommit = map[string]string{"intent": "base", "spec": "intent", "plan": "spec", "build": "plan", "test": "plan"}

func (j *job) envOr(name, fallback string) string {
	if v, ok := j.env[name]; ok {
		return v
	}
	return fallback
}

// guard reads, decides, acts and hands off (6.1, 7.6, 11.4).
func (j *job) guard() (int, error) {
	raw, code, err := j.start()
	if code != 0 || err != nil {
		return code, err
	}
	if err := j.checkEnv("guard"); err != nil {
		return 0, err
	}
	cfg, err := j.effective(raw)
	if err != nil {
		return 0, err
	}
	// Key pattern before any use (12.8). Branch names come only from the checked key.
	key, err := trackers.CheckKey(cfg, j.env["FACTORY_KEY"])
	if err != nil {
		return 0, err
	}
	run := snapshot.Run{Key: key, ID: j.envOr("GITHUB_RUN_ID", "local") + "-" + j.envOr("GITHUB_RUN_ATTEMPT", "1"),
		Ref: j.env["GITHUB_REF_NAME"], PhaseHint: j.env["FACTORY_PHASE_HINT"], FrameworkHint: j.env["FACTORY_FRAMEWORK"]}

	indir := filepath.Join(j.workdir, "in")
	if err := os.MkdirAll(indir, 0o777); err != nil {
		return 0, err
	}
	src, err := j.sources(cfg)
	if err != nil {
		return 0, err
	}
	run.Now = time.Now().Unix()
	snap, err := snapshot.Build(cfg, run, src)
	if err != nil {
		return 0, err
	}
	decision, err := guard.Decide(snap)
	if err != nil {
		return 0, err
	}
	fmt.Fprintln(j.stderr, pycompat.Printable(fmt.Sprintf("factory guard: %s: %s", decision.Outcome, decision.Reason)))
	doc := decision.GuardFile
	runs := decision.Outcome == "run" && doc != nil
	if runs { // before any post and the download: the failure job needs the run key (ADR-0047)
		if err := j.outputs([2]string{"proceed", "true"}, [2]string{"phase", roles.Text(doc, "phase")},
			[2]string{"runkey", roles.Text(doc, "runkey")}, [2]string{"run_value", run.ID}); err != nil {
			return 0, err
		}
	}
	if err := effects.Apply(src.Tracker, key, cfg, decision.Actions); err != nil {
		return 0, err
	}

	if !runs {
		err := j.outputs([2]string{"proceed", "false"}, [2]string{"phase", decision.Phase}, [2]string{"runkey", ""}, [2]string{"run_value", ""})
		return decision.ExitCode, err
	}
	if err := writeJSON(filepath.Join(indir, "guard.json"), doc); err != nil {
		return 0, err
	}
	if err := writeJSON(filepath.Join(indir, "authors.json"), snapshot.AuthorsDoc(snap.GroupMembers)); err != nil {
		return 0, err
	}
	phase := roles.Text(doc, "phase")
	commit := roles.Text(doc, inputCommit[phase])
	if commit != "" && phase != "refine" && phase != "intent" { // 6.1: no code export for those
		if _, err := src.Host.DownloadTarball(commit, filepath.Join(indir, "base.tar"), maxTarball); err != nil {
			return 0, err
		}
	}
	return decision.ExitCode, nil
}

// authors reads `in/authors.json`. Missing means no members.
func authors(path string) (roles.Members, error) {
	members := roles.Members{}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return members, nil
	}
	doc, err := strictjson.LoadFile(path)
	if err != nil {
		return nil, &fetch.Failed{Message: "in/authors.json: " + err.Error()}
	}
	if problems := runfiles.Authors(doc); len(problems) > 0 {
		return nil, &fetch.Failed{Message: "in/authors.json: " + strings.Join(problems, "; ")}
	}
	lists := roles.Section(doc.(*strictjson.Object), "members")
	for _, name := range lists.Keys {
		set := map[string]bool{}
		for _, id := range roles.Strings(lists, name) {
			set[id] = true
		}
		members[name] = set
	}
	return members, nil
}

// fetch writes the ticket and the authorized comments for the agent.
func (j *job) fetch() (int, error) {
	raw, code, err := j.start()
	if code != 0 || err != nil {
		return code, err
	}
	object, _ := raw.(*strictjson.Object)
	if kind := roles.Text(roles.Section(object, "tracker"), "type"); kind != "github-issues" && kind != "youtrack" {
		return 0, invalid("fetch supports tracker types github-issues and youtrack")
	}
	if err := j.checkEnv("fetch"); err != nil {
		return 0, err
	}
	token := j.env["FACTORY_TRACKER_TOKEN"]
	if token == "" {
		return 0, crash("FACTORY_TRACKER_TOKEN is not set")
	}
	cfg, err := j.effective(raw)
	if err != nil {
		return 0, err
	}

	indir := filepath.Join(j.workdir, "in")
	loaded, err := strictjson.LoadFile(filepath.Join(indir, "guard.json"))
	if err != nil {
		return 0, crash("in/guard.json: " + err.Error())
	}
	if problems := runfiles.Guard(loaded); len(problems) > 0 {
		return 0, crash("in/guard.json: " + strings.Join(problems, "; "))
	}
	doc := loaded.(*strictjson.Object)
	phase, key := roles.Text(doc, "phase"), roles.Text(doc, "key")
	if phase == "refine" || !trackers.KeyOK(cfg, key) {
		return 0, crash("fetch does not serve " + phase + " runs of key " + key)
	}
	members, err := authors(filepath.Join(indir, "authors.json"))
	if err != nil {
		return 0, err
	}

	ticket, comments, err := func() (ticket, comments *strictjson.Object, err error) {
		tracker, _, err := trackers.Make(cfg, token, j.options.Transport, nil)
		if err != nil {
			return nil, nil, err
		}
		issue, err := tracker.GetIssue(key)
		if err != nil {
			return nil, nil, err
		}
		list, err := tracker.ListComments(key)
		if err != nil {
			return nil, nil, err
		}
		return fetch.Build(doc, cfg, issue, list, members)
	}()
	var transport *httpclient.Error
	if errors.As(err, &transport) {
		return 0, exit{exitTransport, "tracker: " + transport.Message}
	}
	if err != nil {
		return 0, err
	}
	for _, file := range []struct {
		name string
		doc  *strictjson.Object
	}{{"ticket.json", ticket}, {"comments.json", comments}} {
		if err := writeJSON(filepath.Join(indir, file.name), file.doc); err != nil {
			return 0, err
		}
	}
	return 0, nil
}
