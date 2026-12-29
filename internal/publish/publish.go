// Package publish is factory/publish.py, `factory publish` (6.1, 6.7, 7): the
// only step that acts on agent output.
//
// It trusts only `out/patch` and `out/result.json`, as data, and derives the
// rest again: a fresh snapshot and guard.Reverify, then every 12.8 check with
// its own secrets in the scan. Effect order (6.7): push the branch with a
// lease, open or find the pull request (build), post the result marker, move
// the state last.
package publish

import (
	"errors"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/agent"
	checks "github.com/atra-consulting/ksilz-atra-agent-factory/internal/check"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/effects"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/gitrepo"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/guard"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/intake"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/markers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/patch"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/roles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/runfiles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/snapshot"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/trackers"
)

type object = strictjson.Object

const (
	refused = 2
	// publish runs only after the test job passed (11.4).
	statusText = "factory checks and tests passed"
)

var (
	reviewState = map[string]string{"spec": "spec_review", "plan": "plan_review", "build": "code_review"}
	// The input commit each phase works on (6.7), from in/guard.json fields.
	inputCommit = map[string]string{"spec": "intent", "plan": "spec", "build": "plan"}
)

// Run is one run of the publish job. Cfg is valid and effective. Env is the
// checked job environment.
type Run struct {
	Cfg           *object
	Repo, Workdir string
	Env           map[string]string
	Sources       func() (snapshot.Sources, error)
	Log           func(string)
}

// publication is a Run with its inputs.
type publication struct {
	checked checks.Inputs // what verify judged
	Run
	src                   snapshot.Sources
	guard, ticket, result *object
	phase, key, runID     string
	runkey                string
}

func (p *publication) env(name, fallback string) string {
	if v, ok := p.Env[name]; ok {
		return v
	}
	return fallback
}

func load(path, name string, valid func(any) []string) (*object, error) {
	doc, err := strictjson.LoadFile(path)
	if err != nil {
		return nil, exits.Fail(exits.Crash, "%s: %s", name, err)
	}
	if problems := valid(doc); len(problems) > 0 {
		return nil, exits.Fail(exits.CheckFailed, "%s: %s", name, strings.Join(problems[:min(5, len(problems))], "; "))
	}
	return doc.(*object), nil
}

var stopReasons = []struct{ prefix, reason string }{{"tickethash", "ticket_changed"},
	{"head_changed", "head_changed"}, {"marker_edited", "marker_edited"}, {"kill_switch", "kill_switch"}}

func reason(problem string) string {
	for _, r := range stopReasons {
		if strings.HasPrefix(problem, r.prefix) {
			return r.reason
		}
	}
	return "bad_transition"
}

// ids are the `id` values of a list in the result.
func ids(result *object, name string) []string {
	out := []string{}
	list, _ := result.Value(name).([]any)
	for _, v := range list {
		item, _ := v.(*object)
		out = append(out, roles.Text(item, "id"))
	}
	return out
}

// itemsText is questions and assumptions as plain lines. The 12.8 posted-text
// rows checked them.
func itemsText(result *object) string {
	var lines []string
	for _, x := range roles.Strings(result, "reasons") {
		lines = append(lines, "- "+x)
	}
	list := func(name string) []*object {
		var out []*object
		values, _ := result.Value(name).([]any)
		for _, v := range values {
			item, _ := v.(*object)
			out = append(out, item)
		}
		return out
	}
	for _, q := range list("questions") {
		extra := ""
		if s := roles.Text(q, "suggested"); s != "" {
			extra = " Suggested: " + s
		}
		lines = append(lines, "- "+roles.Text(q, "id")+": "+roles.Text(q, "text")+extra)
	}
	if assumptions := list("assumptions"); len(assumptions) > 0 {
		lines = append(lines, "Assumptions:")
		for _, a := range assumptions {
			lines = append(lines, "- "+roles.Text(a, "id")+": "+roles.Text(a, "text"))
		}
	}
	return strings.Join(lines, "\n")
}

// commitDiffers are the paths where a commit and the parsed patch differ in
// change kind or mode (ADR-0049).
func commitDiffers(changes []patch.FileChange, commit []gitrepo.Change) []string {
	const none = "000000"
	// +1: only in the patch. -1: only in the commit. A path is in each once.
	rows := map[gitrepo.Change]int{}
	for _, ch := range changes {
		row := gitrepo.Change{Status: strings.ToUpper(ch.Status[:1]), OldMode: ch.OldMode, NewMode: ch.NewMode,
			Path: ch.Path}
		if ch.Status == "added" {
			row.OldMode = none
		}
		if ch.Status == "deleted" {
			row.NewMode = none
		}
		rows[row]++
	}
	for _, row := range commit {
		rows[row]--
	}
	var out []string
	for row, n := range rows {
		if n != 0 {
			out = append(out, row.Path)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// round is the number of this round of questions in the phase.
func round(snap *guard.Snapshot, phase, bot string) int {
	n := 1
	for _, c := range snap.Comments {
		if c.Author == bot && c.AuthorIsBot && !c.Edited {
			m, err := markers.Extract(c.Body)
			if err == nil && m != nil && m.Kind == "questions" && m.Fields["phase"] == phase {
				n++
			}
		}
	}
	return n
}

var (
	lookAhead = regexp.MustCompile(`\(\?![^()]*\)`)
	plainPath = regexp.MustCompile(`\A[A-Za-z0-9._/-]+\z`)
)

// intentPath is the intent file's path: the change folder of `spec_change_re`
// plus `intent_file`. It refuses a pattern it cannot turn into a plain path.
func intentPath(block *object, change string) (string, error) {
	rx := strings.TrimLeft(roles.Text(block, "spec_change_re"), "^")
	rx = lookAhead.ReplaceAllString(rx, "") // drop look-aheads such as (?!archive/)
	rx = strings.ReplaceAll(strings.Replace(rx, "([a-z0-9-]+)", change, 1), `\.`, ".")
	path := rx + roles.Text(block, "intent_file")
	ok := plainPath.MatchString(path)
	if ok {
		var err error
		if ok, err = guard.FileOfKind(block, change, "intent", path); err != nil {
			return "", exits.Fail(exits.ConfigInvalid, "%s", err)
		}
	}
	if !ok {
		return "", exits.Fail(exits.ConfigInvalid, "cannot place the intent file from spec_change_re")
	}
	return path, nil
}

// newFilePatch is a Git patch that adds one text file. text ends with one
// newline.
func newFilePatch(path, text string) []byte {
	lines := strings.Split(text, "\n")
	lines = lines[:len(lines)-1]
	out := "diff --git a/" + path + " b/" + path + "\nnew file mode 100644\n--- /dev/null\n+++ b/" + path +
		"\n@@ -0,0 +1," + strconv.Itoa(len(lines)) + " @@\n"
	return []byte(out + "+" + strings.Join(lines, "\n+") + "\n")
}

func (p *publication) fresh() (*guard.Snapshot, error) {
	return snapshot.Build(p.Cfg, snapshot.Run{Key: p.key, ID: p.runID, Ref: p.Env["GITHUB_REF_NAME"],
		Now: time.Now().Unix()}, p.src)
}

// stopIfChanged stops the ticket when the facts no longer hold.
func (p *publication) stopIfChanged(snap *guard.Snapshot) error {
	found, err := guard.Reverify(snap, p.guard)
	if err != nil || len(found) == 0 {
		return err
	}
	p.Log("re-verification failed: " + strings.Join(found[:min(5, len(found))], "; "))
	if snap.Config.Value("enabled") == true {
		if err := effects.Apply(p.src.Tracker, p.key, p.Cfg, []guard.Action{
			{Kind: "set_state", State: "stopped"},
			{Kind: "post_marker", MarkerKind: "stop", Fields: p.fields(
				markers.Field{Name: "reason", Value: reason(found[0])})},
		}); err != nil {
			return err
		}
	}
	return exits.Fail(refused, "%s", found[0])
}

func (p *publication) checkAgain() (*guard.Snapshot, error) {
	snap, err := p.fresh()
	if err != nil {
		return nil, err
	}
	return snap, p.stopIfChanged(snap)
}

// fields are the fields of every marker of this run, plus more.
func (p *publication) fields(more ...markers.Field) []markers.Field {
	return append([]markers.Field{{Name: "key", Value: p.key}, {Name: "phase", Value: p.phase},
		{Name: "run", Value: p.runID}, {Name: "runkey", Value: p.runkey}}, more...)
}

func (p *publication) post(kind string, fields []markers.Field, extra string) error {
	body, err := effects.CommentBody(kind, fields, extra)
	if err != nil {
		return err
	}
	_, err = p.src.Tracker.AddComment(p.key, body)
	return err
}

func (p *publication) move(target string) error {
	return effects.SetState(p.src.Tracker, p.key, p.Cfg, target, p.phase)
}

// verify runs every 12.8 row again, with this step's own secrets in the scan.
func (p *publication) verify(patch []byte) error {
	in := checks.Inputs{Cfg: p.Cfg, Guard: p.guard, Ticket: p.ticket, Patch: patch, Result: p.result}
	for name, value := range p.Env {
		if value != "" && slices.Contains([]string{"FACTORY_TRACKER_TOKEN", "FACTORY_GIT_TOKEN",
			"FACTORY_MODEL_TOKEN"}, name) {
			in.Secrets = append(in.Secrets, value)
		}
	}
	// The order decides the exit code when two job files are broken: the base
	// archive for the patch, then the harness record, then the base files.
	base := ""
	if p.phase != "intent" {
		base = filepath.Join(p.Workdir, "in", "base.tar")
		if len(patch) > 0 {
			dir, git, err := checks.Scratch(base, p.Workdir, "factory-check-", p.env("PATH", "/bin:/usr/bin"))
			if dir != "" {
				defer os.RemoveAll(dir)
			}
			if err != nil {
				return err
			}
			if in.ApplyError, in.Applied, err = checks.ApplyPatch(git, filepath.Join(p.Workdir, "out", "patch"), patch); err != nil {
				return err
			}
		}
	}
	harness := filepath.Join(p.Workdir, "out", "harness.json")
	if info, err := os.Stat(harness); err == nil && info.Mode().IsRegular() {
		if in.Harness, err = strictjson.LoadFile(harness); err != nil {
			return exits.Fail(exits.Crash, "out/harness.json: %s", err)
		}
	}
	if base != "" {
		var err error
		if in.BaseFiles, in.BaseSkipped, in.BaseLinks, err = checks.ReadBase(base); err != nil {
			return err
		}
	}
	p.checked = in
	return p.refuse(in)
}

// refuse fails if a row fails.
func (p *publication) refuse(in checks.Inputs) error {
	failures, err := checks.Evaluate(in)
	if err != nil {
		return err
	}
	if len(failures) == 0 {
		return nil
	}
	for _, f := range failures[:min(10, len(failures))] {
		p.Log("check failed: " + f.Check + ": " + f.Detail)
	}
	return exits.Fail(exits.CheckFailed, "%d check(s) failed at publish", len(failures))
}

// Do publishes the run.
func (r Run) Do() error {
	p := &publication{Run: r}
	indir, outdir := filepath.Join(r.Workdir, "in"), filepath.Join(r.Workdir, "out")
	var err error
	if p.guard, err = load(filepath.Join(indir, "guard.json"), "in/guard.json", runfiles.Guard); err != nil {
		return err
	}
	p.phase, p.key, p.runkey = roles.Text(p.guard, "phase"), roles.Text(p.guard, "key"), roles.Text(p.guard, "runkey")
	if _, ok := reviewState[p.phase]; !ok && p.phase != "intent" {
		return exits.Fail(exits.Crash, "factory publish: the %s phase is not built yet", p.phase)
	}
	if p.ticket, err = load(filepath.Join(indir, "ticket.json"), "in/ticket.json", runfiles.Ticket); err != nil {
		return err
	}
	if _, err = load(filepath.Join(indir, "comments.json"), "in/comments.json", runfiles.Comments); err != nil {
		return err
	}
	limit, _ := strconv.Atoi(roles.Text(roles.Section(r.Cfg, "caps"), "max_question_chars"))
	if p.result, err = load(filepath.Join(outdir, "result.json"), "out/result.json", func(doc any) []string {
		return runfiles.Result(doc, limit, false)
	}); err != nil {
		return err
	}
	patchPath := filepath.Join(outdir, "patch")
	info, err := os.Stat(patchPath)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !info.Mode().IsRegular() {
		return exits.Fail(exits.CheckFailed, "out/patch is missing")
	}
	patch, err := os.ReadFile(patchPath)
	if err != nil {
		return err
	}

	// The key goes into a branch name and into API paths.
	if !trackers.KeyOK(r.Cfg, p.key) {
		return exits.Fail(refused, "key %s does not match key_pattern", pycompat.Repr(p.key))
	}
	p.runID = p.env("GITHUB_RUN_ID", "local") + "-" + p.env("GITHUB_RUN_ATTEMPT", "1")
	if p.src, err = r.Sources(); err != nil {
		return err
	}
	snap, err := p.checkAgain()
	if err != nil {
		return err
	}
	if err := p.verify(patch); err != nil {
		return err
	}

	text := itemsText(p.result)
	if p.phase == "intent" {
		return p.intent(snap, text)
	}
	if p.result.Value("kind") == "questions" {
		bot := roles.Text(roles.Section(r.Cfg, "tracker"), "bot_account_id")
		if err := p.post("questions", p.fields(
			markers.Field{Name: "round", Value: strconv.Itoa(round(snap, p.phase, bot))},
			markers.Field{Name: "asks", Value: ids(p.result, "questions")},
			markers.Field{Name: "assumes", Value: ids(p.result, "assumptions")}), text); err != nil {
			return err
		}
		return p.move(p.phase + "_waiting")
	}
	return p.deliverable(snap, patch, text)
}

// commit commits the patch on parent and returns what the commit holds.
func (p *publication) commit(parent string, patch []byte, message string) (guard.Commit, error) {
	sha, err := p.src.Repo.CommitPatch(parent, patch, message, time.Now().Unix())
	if err != nil {
		return guard.Commit{}, err
	}
	commit, err := p.src.Repo.Commit(sha)
	commit.SHA = sha
	return commit, err
}

// holds runs the rows again, on the files as this commit holds them: the check's
// export can convert line ends, so Git can apply a hunk elsewhere there
// (ADR-0051, ADR-0052).
func (p *publication) holds(parent, sha string, data []byte) error {
	changes, err := patch.Parse(data)
	if err != nil {
		return exits.Fail(exits.CheckFailed, "cannot read the patch: %s", err)
	}
	paths := checks.Compared(changes)
	before, err := p.src.Repo.Blobs(parent, paths)
	if err != nil {
		return err
	}
	after, err := p.src.Repo.Blobs(sha, paths)
	if err != nil {
		return err
	}
	in := p.checked
	in.ApplyError, in.Applied = "", checks.Pairs(paths, before, after)
	return p.refuse(in)
}

// matches fails if the commit holds other paths or modes than the patch says.
func (p *publication) matches(sha string, data []byte) error {
	changes, err := patch.Parse(data)
	if err != nil {
		return exits.Fail(exits.CheckFailed, "cannot read the patch: %s", err)
	}
	made, err := p.src.Repo.Changes(sha)
	if err != nil {
		return err
	}
	if differs := commitDiffers(changes, made); len(differs) > 0 {
		return exits.Fail(exits.CheckFailed, "the commit does not match the patch: %s",
			strings.Join(differs[:min(5, len(differs))], ", "))
	}
	return nil
}

func (p *publication) filesHash(commit guard.Commit, problem string) (string, error) {
	digest, ok, err := p.src.Repo.FilesHash(commit.SHA, commit.Added)
	if err == nil && !ok {
		err = exits.Fail(exits.CheckFailed, "%s", problem)
	}
	return digest, err
}

// push re-checks the approval and the source state right before it (6.7).
func (p *publication) push(branch, sha, expected string) error {
	if _, err := p.checkAgain(); err != nil {
		return err
	}
	if err := p.src.Repo.Push(branch, sha, expected); err != nil {
		return err
	}
	p.Log("pushed " + sha + " to " + branch)
	return nil
}

// deliverable commits on the input commit and pushes with a lease.
func (p *publication) deliverable(snap *guard.Snapshot, patch []byte, text string) error {
	parent := roles.Text(p.guard, inputCommit[p.phase])
	branch := snapshot.BranchName(p.key)
	commit, err := p.commit(parent, patch,
		"factory: "+p.phase+" for ticket "+p.key+"\n\nRun "+p.runID+", run key "+p.runkey+".\n")
	if err != nil {
		return err
	}
	if err := p.matches(commit.SHA, patch); err != nil {
		return err
	}
	if err := p.holds(parent, commit.SHA, patch); err != nil {
		return err
	}
	var more []markers.Field
	if p.phase == "spec" || p.phase == "plan" {
		if len(commit.Changed) > 0 || len(commit.Added) == 0 {
			return exits.Fail(exits.CheckFailed, "the %s commit must only add files", p.phase)
		}
		digest, err := p.filesHash(commit, "the "+p.phase+" files are not regular files")
		if err != nil {
			return err
		}
		more = []markers.Field{{Name: "commit", Value: commit.SHA}, {Name: "base", Value: roles.Text(p.guard, "base")},
			{Name: "framework", Value: roles.Text(p.guard, "framework")},
			{Name: "change", Value: roles.Text(p.guard, "change")}, {Name: "hash", Value: digest},
			{Name: "assumes", Value: ids(p.result, "assumptions")}}
		if p.phase == "spec" {
			more = append(more, markers.Field{Name: "source", Value: "drafted"})
		}
	} else {
		more = []markers.Field{{Name: "commit", Value: commit.SHA}, {Name: "plan", Value: roles.Text(p.guard, "plan")}}
	}

	if err := p.push(branch, commit.SHA, snap.BranchHead); err != nil {
		return err
	}
	if p.phase == "build" {
		number, err := p.pullRequest(branch)
		if err != nil {
			return err
		}
		more = append(more, markers.Field{Name: "pr", Value: strconv.FormatInt(number, 10)})
		if _, err := p.src.Host.SetStatus(commit.SHA, "success", statusText, nil); err != nil {
			return err
		}
	}
	if err := p.post(p.phase, p.fields(more...), text); err != nil {
		return err
	}
	return p.move(reviewState[p.phase])
}

// pullRequest finds the open pull request of the branch, or opens one.
func (p *publication) pullRequest(branch string) (int64, error) {
	pulls, err := p.src.Host.ListPullsForHead(branch)
	if err != nil {
		return 0, err
	}
	for i := len(pulls) - 1; i >= 0; i-- {
		if pulls[i].State == "open" {
			return pulls[i].Number, nil
		}
	}
	ref := p.key
	if strings.Trim(ref, "0123456789") == "" {
		ref = "#" + ref
	}
	pull, err := p.src.Host.CreatePull("factory: "+pycompat.Truncate(roles.Text(p.ticket, "title"), 200),
		"Built by the factory for ticket "+ref+". Review the intent, spec, plan and code here. The factory never merges.",
		branch, roles.Text(roles.Section(p.Cfg, "git_host"), "default_branch"))
	if err != nil {
		return 0, err
	}
	return pull.Number, nil
}

// intent posts the assessment. On `ready` it copies the ticket's section word
// for word into the intent file (7.7).
func (p *publication) intent(snap *guard.Snapshot, text string) error {
	reasonIDs := roles.Strings(p.result, "reason_ids")
	if reasonIDs == nil {
		reasonIDs = []string{}
	}
	verdict := roles.Text(p.result, "verdict")
	assess := p.fields(markers.Field{Name: "verdict", Value: verdict},
		markers.Field{Name: "reasons", Value: reasonIDs})
	if verdict != "ready" {
		if err := p.post("assess", assess, text); err != nil {
			return err
		}
		return p.move("intent_waiting")
	}

	// `ready` is the model's half. The fixed half runs here again, on the
	// ticket text verified above: the model alone can never complete it.
	heading := roles.Text(roles.Section(p.Cfg, "intake"), "intent_heading")
	caps := roles.Section(p.Cfg, "caps")
	if _, ok := caps.Value("max_intent_chars").(*big.Int); !ok {
		return exits.Fail(exits.ConfigInvalid, "caps.max_intent_chars is not a whole number")
	}
	section, why := intake.Extract(roles.Text(p.ticket, "body"), heading, roles.Int(caps, "max_intent_chars"))
	if why != "" {
		return exits.Fail(exits.CheckFailed, "ready verdict, but the intent section fails: %s", why)
	}
	framework, change := roles.Text(p.guard, "framework"), roles.Text(p.guard, "change")
	block := roles.Section(p.Cfg, "frameworks", framework)
	_, failed, err := agent.IntentAutoLines(p.Repo, section, roles.Text(block, "intent_file"))
	if err != nil {
		return err
	}
	if len(failed) > 0 {
		return exits.Fail(exits.CheckFailed, "ready verdict, but the intent fails its definition of done")
	}
	path, err := intentPath(block, change)
	if err != nil {
		return err
	}
	base := roles.Text(p.guard, "base")
	if base == "" {
		return exits.Fail(exits.Crash, "in/guard.json names no base commit")
	}
	branch := snapshot.BranchName(p.key)
	commit, err := p.commit(base, newFilePatch(path, section+"\n"), "factory: intent for ticket "+p.key+
		"\n\nCopied from the ticket. Run "+roles.Text(p.guard, "run")+", run key "+p.runkey+".\n")
	if err != nil {
		return err
	}
	if len(commit.Changed) > 0 || !slices.Equal(commit.Added, []string{path}) {
		return exits.Fail(exits.CheckFailed, "the intent commit must add exactly the intent file")
	}
	digest, err := p.filesHash(commit, "the intent file is not a regular file")
	if err != nil {
		return err
	}

	if err := p.push(branch, commit.SHA, snap.BranchHead); err != nil {
		return err
	}
	if err := p.post("assess", assess, ""); err != nil {
		return err
	}
	if err := p.post("intent", p.fields(markers.Field{Name: "commit", Value: commit.SHA},
		markers.Field{Name: "base", Value: base}, markers.Field{Name: "framework", Value: framework},
		markers.Field{Name: "change", Value: change}, markers.Field{Name: "hash", Value: digest},
		markers.Field{Name: "assumes", Value: []string{}},
		markers.Field{Name: "source", Value: "ticket"}), ""); err != nil {
		return err
	}
	// Publish moves; the next guard run verifies Gate 2 (7.7). Nobody makes a second move.
	return p.move("spec")
}
