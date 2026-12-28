// Package initcmd is `factory init` (13.5, 13.7, 13.8), as factory/init_cmd.py:
// set up or complete a project's config.
//
//   - Scan: ask nothing; print the assessment of what the repo shows.
//   - Ask: ask the questions, show the report and the proposed files as a diff,
//     keep answers and diff in a draft under the home folder, and print the
//     hash that names them.
//   - Apply: scan again and write exactly that diff. With no draft, another
//     hash, a changed HEAD or a changed target: write nothing, exit 2.
//
// The repo is hostile input: committed files are read as Git blobs, no repo
// code runs, no token is asked for, no tracker or host API is called. An
// existing config is only completed and tightened, never loosened.
package initcmd

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/assess"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/config"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pattern"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/repoblob"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const (
	assessmentRel = ".factory/assessment.md"
	unknown       = "?" // the answer for "not known yet": writes null (13.5)
)

type object = strictjson.Object

type question struct {
	path    string // dotted
	text    string
	isList  bool
	pattern *regexp.Regexp
}

func full(p string) *regexp.Regexp { return regexp.MustCompile(`\A(?:` + p + `)\z`) }

var (
	repoName  = full(`[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+`)
	approvers = full(`users:[0-9]+(,[0-9]+)*`)

	questions = []question{
		{path: "tracker.repo", text: "Which GitHub repo holds the tickets (owner/repo)?", pattern: repoName},
		{path: "key_pattern", text: "What do ticket keys look like (a regex)?"},
		{path: "tracker.bot_account_id", text: "Which account ID is the bot (a number)?", pattern: full(`[0-9]{1,20}`)},
		{path: "tracker.gate1_actors", text: "Who passes Gate 1 (users:<id>,<id>)?", pattern: approvers},
		{path: "git_host.repo", text: "Which GitHub repo holds the code (owner/repo)?", pattern: repoName},
		{path: "git_host.default_branch", text: "Which branch is the default branch?",
			pattern: full(`[A-Za-z0-9._/-]{1,100}`)},
		{path: "harness.version", text: "Which Claude Code version, exactly?", pattern: full(`[0-9]+\.[0-9]+\.[0-9]+`)},
		{path: "harness.model", text: "Which model?", pattern: full(`[a-z0-9][a-z0-9.-]{1,63}`)},
		{path: "test_command", text: "Which command runs the tests?"},
		{path: "build_paths", text: "Which paths may a build change (regexes, comma-separated)?", isList: true},
		{path: "gates.intent_approvers", text: "Who approves intents (users:<id>,<id>)?", pattern: approvers},
		{path: "gates.spec_approvers", text: "Who approves specs (users:<id>,<id>)?", pattern: approvers},
		{path: "gates.plan_approvers", text: "Who approves plans (users:<id>,<id>)?", pattern: approvers},
	}
	// Optional keys that may not be null: unknown means left out (the shipped
	// default holds).
	omitWhenUnknown = []string{"gates.intent_approvers", "git_host.default_branch"}

	headBranch = full(`ref: refs/heads/([A-Za-z0-9._/-]{1,100})`)
	makeTest   = regexp.MustCompile(`(?m)^test[` + pycompat.SpaceClass + `]*:`)
	states     = []string{"intent", "intent_waiting", "intent_review", "spec", "spec_waiting", "spec_review", "plan",
		"plan_waiting", "plan_review", "build", "build_waiting", "build_failed", "code_review", "stopped"}
)

// Command is one run of `init`.
type Command struct {
	Repo    string
	Environ map[string]string
	Home    string // absolute; scan does not use it
	Version string
	Out     io.Writer
}

func refused(format string, a ...any) error { return exits.Fail(exits.Refused, format, a...) }

func invalid(format string, a ...any) error { return exits.Fail(exits.ConfigInvalid, format, a...) }

// shape panics where Python raises.
func shape(name string) { panic(config.PyError(name)) }

// --- detection --------------------------------------------------------------

// detect gives defaults from what the repo shows. Never from file contents
// beyond fixed names.
func detect(repo string, blobs *repoblob.Blobs) (map[string]any, error) {
	paths := map[string]bool{}
	for _, e := range blobs.Files() {
		paths[e.Path] = true
	}
	remote, err := repoblob.RemoteRepo(repo)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"key_pattern": "^[0-9]+$"}
	if remote != "" {
		out["tracker.repo"], out["git_host.repo"] = remote, remote
	}
	head, err := repoblob.ASCII(pycompat.PathJoin(repo, ".git/HEAD"))
	if err != nil {
		return nil, err
	}
	if m := headBranch.FindStringSubmatch(pycompat.Strip(head)); m != nil {
		out["git_host.default_branch"] = m[1]
	}
	makefile, _, err := blobs.ReadText("Makefile")
	if err != nil {
		return nil, err
	}
	switch {
	case makeTest.MatchString(makefile):
		out["test_command"] = "make test"
	case paths["go.mod"]:
		out["test_command"] = "go test ./..."
	case paths["Cargo.toml"]:
		out["test_command"] = "cargo test"
	case paths["package.json"]:
		pkg, _, err := blobs.ReadText("package.json")
		if err != nil {
			return nil, err
		}
		if strings.Contains(pkg, `"test"`) {
			out["test_command"] = "npm test"
		}
	}
	var build []any
	for _, top := range []string{"app", "cmd", "internal", "lib", "pkg", "spec", "src", "test", "tests"} {
		for path := range paths {
			if strings.HasPrefix(path, top+"/") {
				build = append(build, "^"+top+"/")
				break
			}
		}
	}
	if build != nil {
		out["build_paths"] = build
	}
	return out, nil
}

// --- config -----------------------------------------------------------------

func obj(pairs ...any) *object {
	o := strictjson.NewObject()
	for i := 0; i < len(pairs); i += 2 {
		o.Set(pairs[i].(string), pairs[i+1])
	}
	return o
}

// skeleton is a new config: every slice key, `enabled: false`, nulls where
// unknown.
func skeleton() *object {
	labels := strictjson.NewObject()
	for _, s := range states {
		labels.Set(s, "factory:"+strings.ReplaceAll(s, "_", "-"))
	}
	return obj(
		"version", 1, "enabled", false, "key_pattern", nil,
		"tracker", obj("type", "github-issues", "repo", nil, "bot_account_id", nil, "states", labels,
			"gate1_actors", nil),
		"identities", obj(),
		"git_host", obj("type", "github", "repo", nil),
		"harness", obj("type", "claude-code", "version", nil, "model", nil),
		"frameworks", obj("enabled", []any{"openspec"},
			"openspec", obj("version", shipped.Block("openspec").Value("version"))),
		"gates", obj("spec_approvers", nil, "plan_approvers", nil),
		"test_command", nil, "build_paths", nil)
}

func get(cfg *object, path string) any {
	var v any = cfg
	for _, key := range strings.Split(path, ".") {
		o, ok := v.(*object)
		if !ok {
			return nil
		}
		v = o.Value(key)
	}
	return v
}

func set(cfg *object, path string, value any) {
	keys := strings.Split(path, ".")
	for _, key := range keys[:len(keys)-1] {
		next, found := cfg.Get(key)
		if !found {
			next = strictjson.NewObject()
			cfg.Set(key, next)
		}
		o, ok := next.(*object)
		if !ok {
			shape("TypeError")
		}
		cfg = o
	}
	cfg.Set(keys[len(keys)-1], value)
}

// nullPaths are the dotted paths that hold null, in the order of the objects.
func nullPaths(v any, prefix []string) []string {
	if o, ok := v.(*object); ok {
		var out []string
		for _, k := range o.Keys {
			out = append(out, nullPaths(o.Value(k), append(slices.Clone(prefix), k))...)
		}
		return out
	}
	if v == nil {
		return []string{strings.Join(prefix, ".")}
	}
	return nil
}

// compiles says whether Go and Python read the regex the same way (ADR-0038).
// Python's init takes any regex; a config outside the subset fails there later.
func compiles(p string) bool {
	_, why := pattern.Compile(p, false)
	return why == ""
}

// parseAnswer: empty takes the default; `?` means not known yet (null).
func parseAnswer(q question, raw string, def any) (value any, ok bool) {
	raw = pycompat.Strip(raw)
	switch {
	case raw == unknown:
		return nil, true
	case raw == "":
		return def, def != nil
	case q.isList:
		var items []any
		for _, item := range strings.Split(raw, ",") {
			if item = pycompat.Strip(item); item == "" {
				continue
			}
			if !compiles(item) {
				return nil, false
			}
			items = append(items, item)
		}
		return items, len(items) > 0
	case q.pattern != nil && !q.pattern.MatchString(raw):
		return nil, false
	case q.path == "key_pattern" && !compiles(raw):
		return nil, false
	}
	return raw, true
}

func shownDefault(def any) string {
	switch t := def.(type) {
	case nil:
		return "none"
	case []any:
		var parts []string
		for _, v := range t {
			parts = append(parts, v.(string))
		}
		return strings.Join(parts, ",")
	}
	return def.(string)
}

// askAll asks each question whose path is in only (nil: all). It re-asks until
// the answer is valid (13.5).
func askAll(cfg *object, defaults map[string]any, ask func(string) (string, error), only []string) error {
questions:
	for _, q := range questions {
		if only != nil && !slices.Contains(only, q.path) {
			continue
		}
		def := defaults[q.path]
		prompt := fmt.Sprintf("%s [%s; %s = not known yet] ", q.text, shownDefault(def), unknown)
		for range 5 {
			raw, err := ask(prompt)
			if err != nil {
				return err
			}
			value, ok := parseAnswer(q, raw, def)
			if !ok {
				continue
			}
			if value == nil && slices.Contains(omitWhenUnknown, q.path) {
				parent, key, _ := strings.Cut(q.path, ".")
				o, ok := cfg.Value(parent).(*object)
				if !ok {
					shape("AttributeError")
				}
				o.Delete(key)
			} else {
				set(cfg, q.path, value)
			}
			continue questions
		}
		return invalid("no valid answer for %s", q.path)
	}
	return nil
}

// --- proposal, draft and apply ----------------------------------------------

type file struct{ rel, content, base string }

type proposal struct {
	head     string
	files    []file // in the order Python builds them
	findings []assess.Finding
}

func (p proposal) sorted() []file {
	return slices.SortedFunc(slices.Values(p.files), func(a, b file) int { return strings.Compare(a.rel, b.rel) })
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (p proposal) hash() string {
	var b strings.Builder
	b.WriteString("init v1\n" + p.head + "\n")
	for _, f := range p.sorted() {
		b.WriteString(f.rel + "\x00" + f.base + "\x00" + digest([]byte(f.content)) + "\n")
	}
	return digest([]byte(b.String()))[:16]
}

func isLink(path string) (bool, error) {
	info, err := repoblob.Lstat(path)
	return info != nil && info.Mode()&fs.ModeSymlink != 0, err
}

// fileSHA is the hash of the current file, or "-".
func fileSHA(path string) (string, error) {
	link, err := isLink(path)
	if err != nil {
		return "", err
	}
	name := path[strings.LastIndexByte(path, '/')+1:]
	if link {
		return "", refused("%s is a symlink; init writes no file through a link", name)
	}
	info, err := repoblob.Stat(path)
	if err != nil || info == nil {
		return "-", err
	}
	if !info.Mode().IsRegular() {
		return "", refused("%s is not a regular file", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return digest(data), nil
}

// safeTarget is repo/rel, if no folder on the way is a link.
func safeTarget(repo, rel string) (string, error) {
	parts := strings.Split(rel, "/")
	for i := range parts[:len(parts)-1] {
		dir := strings.Join(parts[:i+1], "/")
		cur := pycompat.PathJoin(repo, dir)
		link, err := isLink(cur)
		if err != nil {
			return "", err
		}
		info, err := repoblob.Stat(cur)
		if err != nil {
			return "", err
		}
		if link || info != nil && !info.IsDir() {
			return "", refused("%s is a link or not a folder", dir)
		}
	}
	return pycompat.PathJoin(repo, rel), nil
}

// parent is Path.parent of a joined path: no cleaning, so ".." stays.
func parent(path string) string {
	switch i := strings.LastIndexByte(path, '/'); {
	case i < 0:
		return "."
	case i == 0:
		return "/"
	default:
		return path[:i]
	}
}

// writeNew writes through no link: a fresh temp file with a random name in the
// checked folder, then a rename, which replaces a link and never follows it.
func writeNew(repo, rel, text string) (err error) {
	target, err := safeTarget(repo, rel)
	if err != nil {
		return err
	}
	dir := parent(target)
	if err = mkdirAll(dir, 0o777); err != nil {
		return err
	}
	if _, err = safeTarget(repo, rel); err != nil { // again, after mkdir
		return err
	}
	fh, err := os.CreateTemp(dir, ".factory-init-*")
	if err != nil {
		return err
	}
	tmp := fh.Name()
	defer func() {
		if err != nil {
			os.Remove(tmp)
		}
	}()
	_, err = fh.WriteString(text)
	if closed := fh.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	if err = os.Chmod(tmp, 0o644); err != nil {
		return err
	}
	if _, err = safeTarget(repo, rel); err != nil {
		return err
	}
	link, err := isLink(target)
	if err != nil {
		return err
	}
	if link {
		return refused("%s became a link", rel)
	}
	return os.Rename(tmp, target)
}

// mkdirAll is Path.mkdir(parents=True, exist_ok=True, mode=leaf): only the last
// folder gets the mode. The path is not cleaned: ".." after a link counts.
func mkdirAll(path string, leaf fs.FileMode) error {
	info, err := repoblob.Stat(path)
	if err != nil || info != nil && info.IsDir() {
		return err
	}
	if up := parent(path); up != path && up != "." && up != "/" {
		if err := mkdirAll(up, 0o777); err != nil {
			return err
		}
	}
	return os.Mkdir(path, leaf)
}

// propose builds the files of the answered config. answered may come from a
// draft, so it can be any JSON value: only an object gets through.
func (c Command) propose(answered any, blobs *repoblob.Blobs) (p proposal, err error) {
	cfg := strictjson.Copy(answered)
	findings, err := assess.Assess(blobs, cfg)
	if err != nil {
		return p, err
	}
	o, ok := cfg.(*object)
	if !ok {
		shape("TypeError")
	}
	if len(assess.Blockers(findings)) > 0 {
		o.Set("enabled", false) // 13.7: a new blocker only ever turns the factory off
	}
	if len(nullPaths(o, nil)) == 0 {
		o.Set("init", obj("completed_by", c.Version))
	} else {
		o.Delete("init")
	}
	p = proposal{head: blobs.Commit, findings: findings, files: []file{
		{rel: config.Rel, content: strictjson.Dumps(o, strictjson.Style{Indent: true}) + "\n"},
		{rel: assessmentRel, content: assess.Report(findings)},
	}}
	for _, name := range shipped.DodFiles {
		rel := ".factory/dod/" + name
		info, err := repoblob.Stat(pycompat.PathJoin(c.Repo, rel))
		if err != nil {
			return p, err
		}
		if info != nil {
			continue
		}
		if _, found, err := blobs.Read(rel, repoblob.MaxBlob); err != nil {
			return p, err
		} else if !found { // only those that do not exist yet
			text, ok := shipped.DodDefault(name)
			if !ok {
				return p, fmt.Errorf("no shipped definition of done %s", name)
			}
			p.files = append(p.files, file{rel: rel, content: text})
		}
	}
	for i, f := range p.files {
		target, err := safeTarget(c.Repo, f.rel)
		if err != nil {
			return p, err
		}
		if p.files[i].base, err = fileSHA(target); err != nil {
			return p, err
		}
	}
	// Python encodes each file before it hashes it, and fails on text that is
	// not UTF-8. It does so after it has checked every target.
	for _, f := range p.files {
		if !utf8.ValidString(f.content) {
			return p, fmt.Errorf("%s would hold text that is not UTF-8", f.rel)
		}
	}
	return p, nil
}

// lfLines splits after each LF only, so no other character starts a line.
func lfLines(s string) []string {
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// ShownDiff is shown_diff() in factory/init_cmd.py: the diff as a person reads
// it. Repo text is escaped, tabs stay (ADR-0056).
func ShownDiff(old, content, rel string) string {
	var out strings.Builder
	for _, line := range pycompat.UnifiedDiff(lfLines(old), lfLines(content), "a/"+rel, "b/"+rel) {
		body, ended := strings.CutSuffix(line, "\n")
		parts := strings.Split(body, "\t")
		for i := range parts {
			parts[i] = pycompat.Printable(parts[i])
		}
		out.WriteString(strings.Join(parts, "\t") + "\n")
		if !ended {
			out.WriteString("\\ No newline at end of file\n")
		}
	}
	return out.String()
}

func (c Command) diff(p proposal) (string, error) {
	var out strings.Builder
	for _, f := range p.sorted() {
		path := pycompat.PathJoin(c.Repo, f.rel)
		info, err := repoblob.Stat(path)
		if err != nil {
			return "", err
		}
		old := ""
		if info != nil && info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return "", err
			}
			old = strings.ReplaceAll(pycompat.DecodeReplace(data), "\r\n", "\n")
		}
		out.WriteString(ShownDiff(old, f.content, f.rel))
	}
	return out.String(), nil
}

func (c Command) draftPath() (string, error) {
	resolved, err := repoblob.Resolve(pycompat.PathJoin(c.Repo))
	if err != nil {
		return "", err
	}
	if !utf8.ValidString(resolved) {
		return "", fmt.Errorf("the repo path is not UTF-8")
	}
	return pycompat.PathJoin(c.Home, ".factory/drafts/init-"+digest([]byte(resolved))[:16]+".json"), nil
}

// saveDraft writes through a fresh temp file, so a planted link is not
// followed.
func (c Command) saveDraft(answered *object, p proposal) (err error) {
	path, err := c.draftPath()
	if err != nil {
		return err
	}
	dir := parent(path)
	if err = mkdirAll(dir, 0o700); err != nil {
		return err
	}
	fh, err := os.CreateTemp(dir, "init-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(fh.Name())
		}
	}()
	draft := obj("version", 1, "head", p.head, "hash", p.hash(), "config", answered)
	_, err = fh.WriteString(strictjson.Dumps(draft, strictjson.Style{ASCII: true}))
	if closed := fh.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	return os.Rename(fh.Name(), path)
}

// existing is the committed config, or nil.
func existing(blobs *repoblob.Blobs) (*object, error) {
	found, cfg, refusal, err := blobs.CommittedJSON(config.Rel)
	if refusal != "" {
		return nil, invalid("%s", refusal)
	}
	if err != nil || !found {
		return nil, err
	}
	report, err := config.Validate(cfg, "")
	if err != nil {
		return nil, err
	}
	if len(report.Problems) > 0 {
		return nil, invalid("the committed config fails the schema (%d problem(s))", len(report.Problems))
	}
	o, ok := cfg.(*object)
	if !ok {
		shape("AttributeError")
	}
	return o, nil
}

func (c Command) open() (blobs *repoblob.Blobs, current *object, defaults map[string]any, err error) {
	if blobs, err = repoblob.Open(c.Repo, c.Environ); err != nil {
		return nil, nil, nil, err
	}
	if current, err = existing(blobs); err == nil {
		defaults, err = detect(c.Repo, blobs)
	}
	if err != nil {
		blobs.Close()
	}
	return blobs, current, defaults, err
}

// Scan prints the assessment of what the repo shows.
func (c Command) Scan() error {
	blobs, base, defaults, err := c.open()
	if err != nil {
		return err
	}
	defer blobs.Close()
	if base == nil {
		base = skeleton()
	}
	for path, value := range defaults {
		// Only the paths the assessment reads decide its report, and each is
		// set once: the order does not show.
		if get(base, path) == nil {
			set(base, path, value)
		}
	}
	findings, err := assess.Assess(blobs, base)
	if err != nil {
		return err
	}
	_, err = io.WriteString(c.Out, assess.Report(findings))
	return err
}

// Ask asks the questions and keeps the answers in a draft. ask is nil without
// a terminal.
func (c Command) Ask(ask func(prompt string) (string, error)) error {
	blobs, current, defaults, err := c.open()
	if err != nil {
		return err
	}
	defer blobs.Close()
	if ask == nil {
		return invalid("init asks questions and needs a terminal; try --scan")
	}
	base := skeleton()
	var only []string
	if current != nil {
		base = current
		only = append([]string{}, nullPaths(base, nil)...)
	}
	answered := strictjson.Copy(base).(*object)
	if err := askAll(answered, defaults, ask, only); err != nil {
		return err
	}
	p, err := c.propose(answered, blobs)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(c.Out, assess.Report(p.findings)); err != nil {
		return err
	}
	changes, err := c.diff(p)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(c.Out, changes); err != nil {
		return err
	}
	if err := c.saveDraft(answered, p); err != nil {
		return err
	}
	next := "\nReview the diff, then run: factory init --apply " + p.hash() + "\n"
	if left := nullPaths(answered, nil); len(left) > 0 {
		next += fmt.Sprintf("Not known yet (%d): %s. Rerun init later.\n", len(left), strings.Join(left, ", "))
	}
	_, err = io.WriteString(c.Out, next)
	return err
}

// Apply writes the files of the draft that hash names.
func (c Command) Apply(hash string) error {
	blobs, _, _, err := c.open()
	if err != nil {
		return err
	}
	defer blobs.Close()
	path, err := c.draftPath()
	if err != nil {
		return err
	}
	info, err := repoblob.Stat(path)
	if err != nil {
		return err
	}
	if info == nil || !info.Mode().IsRegular() {
		return refused("no init draft; run factory init first")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !utf8.Valid(data) {
		return fmt.Errorf("the draft is not UTF-8")
	}
	parsed, err := strictjson.ParseLenient(pycompat.Newlines(string(data)))
	if err != nil {
		return fmt.Errorf("the draft is not JSON: %w", err)
	}
	draft, ok := parsed.(*object)
	if !ok {
		shape("AttributeError")
	}
	if draft.Value("hash") != hash || draft.Value("head") != blobs.Commit {
		return refused("the hash or HEAD differs from the draft; run factory init again")
	}
	answered, found := draft.Get("config")
	if !found {
		shape("KeyError")
	}
	p, err := c.propose(answered, blobs)
	if err != nil {
		return err
	}
	if p.hash() != hash {
		return refused("a target file or the scan changed since the draft; run factory init again")
	}
	// Lost output is an error, but never a reason to leave the repo half written.
	var lost error
	say := func(line string) {
		if _, err := io.WriteString(c.Out, line); err != nil && lost == nil {
			lost = err
		}
	}
	for _, f := range p.sorted() {
		if err := writeNew(c.Repo, f.rel, f.content); err != nil {
			return err
		}
		say("wrote " + f.rel + "\n")
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	say("Open a PR with these files. Set `enabled: true` by hand once no blocker is left.\n")
	return lost
}
