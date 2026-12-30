package blackbox

// `factory doctor` on committed files.

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atra-consulting/agentic-factory/internal/strictjson"
)

const (
	configPath = ".factory/config.json"
	factoryYML = ".github/workflows/factory.yml"
	eventsYML  = ".github/workflows/factory-events.yml"
	imagesYML  = ".github/workflows/factory-images.yml"
	ownersRow  = "CODEOWNERS covers code, .factory/, CI files and itself"
	cannot     = "cannot verify here: needs the host or tracker API (13.3)"
)

var hostOnly = []string{
	"Required factory status, project checks and code-owner review on the default branch",
	"No repo or org secrets outside default-branch-only environments; read-only default workflow token",
	"Stale-approval dismissal and approval of the most recent push",
	"Egress from the agent, test and project jobs on factory branches is closed, behind the proxy",
	"Each spec and plan approver has triage access",
	"The bot ID matches the tracker's whoami",
	"Harness and framework versions in the images match the pins",
}

// doctorBox makes the repos that `doctor` reads.
type doctorBox struct{ initBox }

func newDoctorBox(t *testing.T) doctorBox {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is needed")
	}
	return doctorBox{initBox{newBox(t)}}
}

// without marks a file as not there.
const without = "\x00"

// merged is `base` with `changes`: a new text, a new file, or `without`.
func merged(base []file, changes ...file) []file {
	out := append([]file{}, base...)
	for _, c := range changes {
		found := false
		for i := range out {
			if out[i].name == c.name {
				out[i], found = c, true
			}
		}
		if !found {
			out = append(out, c)
		}
	}
	kept := out[:0]
	for _, f := range out {
		if f.text != without {
			kept = append(kept, f)
		}
	}
	return kept
}

// ready makes a repo that `doctor` finds in order, changed by `changes`.
func (b doctorBox) ready(cfg any, changes ...file) {
	b.t.Helper()
	if cfg == nil {
		cfg = sliceConfig(b.t)
	}
	files := merged(healthy(), file{configPath, toJSON(b.t, cfg)}, file{".factory/assessment.md", "# A\n"},
		file{factoryYML, render(b.t, "factory.yml")}, file{eventsYML, render(b.t, "factory-events.yml")})
	dods := filepath.Join(root, "internal", "shipped", "files", "dod")
	for _, name := range listDir(b.t, dods) {
		files = append(files, file{".factory/dod/" + name, readFile(b.t, filepath.Join(dods, name))})
	}
	makeRepo(b.t, b.repo, merged(files, changes...), origin)
}

func (b doctorBox) doctor(repo string) result {
	b.t.Helper()
	if repo == "" {
		repo = b.repo
	}
	return b.factory("--repo", repo, "doctor")
}

type row struct {
	ok     bool
	detail string
}

// rows is check name -> result, from the printed lines.
func (b doctorBox) rows() map[string]row {
	b.t.Helper()
	r := b.exit(b.doctor(""), 3) // the host checks always fail
	same(b.t, r.err, "")
	lines := strings.Split(strings.TrimSuffix(r.out, "\n"), "\n")
	out := map[string]row{}
	for _, line := range lines[:len(lines)-1] {
		check, detail, _ := strings.Cut(line[6:], ": ")
		out[check] = row{strings.HasPrefix(line, "ok    "), detail}
	}
	return out
}

func (b doctorBox) assertRow(name string, ok bool, detail string) {
	b.t.Helper()
	got, found := b.rows()[name]
	if !found {
		b.t.Fatalf("no row %q", name)
	}
	same(b.t, got, row{ok, detail})
}

func (b doctorBox) assertCrash(r result) {
	b.t.Helper()
	b.exit(r, 1)
	same(b.t, r.out, "")
	if r.err == "" {
		b.t.Error("nothing on stderr")
	}
}

func TestDoctorAReadyProject(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil)
	r := b.exit(b.doctor(""), 3)
	want := ""
	for _, c := range []string{"config schema", "forbidden lists present", "spec and plan approvers set",
		"enabled", "init completed (13.8)", "no assessment blocker (13.6)", "definition-of-done files", ownersRow,
		"workflow " + factoryYML, "workflow " + eventsYML} {
		want += "ok    " + c + "\n"
	}
	for _, c := range hostOnly {
		want += "FAIL  " + c + ": " + cannot + "\n"
	}
	same(t, r.out, want+"7 check(s) failed.\n")
}

func TestDoctorFindsProblems(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil, file{".github/CODEOWNERS", "/src/ @owner\n"}, file{".factory/assessment.md", without},
		file{factoryYML, strings.Replace(render(t, "factory.yml"), checkout, "actions/checkout@v7", 1)},
		file{eventsYML, "on: pull_request_target\n"}, file{".factory/dod/spec.md", "nonsense line\n"},
		file{".factory/dod/plan.md", without})
	rows := b.rows()
	same(t, rows["init completed (13.8)"], row{false, ".factory/assessment.md"})
	same(t, rows[ownersRow], row{false, ".factory/config.json, .factory/dod/build.md, " + factoryYML + ", " +
		eventsYML + ", .github/CODEOWNERS"})
	got := rows["workflow "+factoryYML]
	same(t, got.ok, false)
	first := itoa(lineOf(t, render(t, "factory.yml"), checkout))
	if !strings.HasPrefix(got.detail, "line "+first+" differs from the shipped template; line ") {
		t.Error(got.detail)
	}
	contains(t, got.detail, "action not pinned by commit SHA: actions/checkout@v7")
	out := b.doctor("").out
	contains(t, out, "FAIL  workflow "+eventsYML+": line 1 differs from the shipped template\n")
	contains(t, out, "ok    workflow "+eventsYML+": warning: pull_request_target runs with secrets on outside code\n")
	same(t, rows["definition-of-done files"].ok, false)
	contains(t, rows["definition-of-done files"].detail, "plan.md missing")
}

func TestDoctorConfigRows(t *testing.T) {
	b := newDoctorBox(t)
	cfg := sliceConfig(t)
	set(cfg, nil, "gates", "spec_approvers")
	set(cfg, nil, "gates", "plan_approvers")
	cfg.Set("enabled", false)
	cfg.Set("test_command", nil)
	cfg.Set("build_paths", nil)
	set(cfg, nil, "harness", "model")
	b.ready(cfg)
	rows := b.rows()
	same(t, rows["spec and plan approvers set"], row{false, "spec_approvers, plan_approvers"})
	same(t, rows["enabled"], row{false, "enabled is not true"})
	same(t, rows["no assessment blocker (13.6)"], row{false, "No build paths.; No test command."})
	contains(t, rows["init completed (13.8)"].detail, "null values: ")
}

func TestDoctorASchemaProblem(t *testing.T) {
	b := newDoctorBox(t)
	cfg := sliceConfig(t)
	cfg.Set("surprise", 1)
	b.ready(cfg)
	rows := b.rows()
	same(t, rows["config schema"].ok, false)
	contains(t, rows["config schema"].detail, "surprise")
	if _, found := rows["forbidden lists present"]; found {
		t.Error("forbidden lists checked")
	}
}

func TestDoctorNoConfigOrNoJSON(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil, file{configPath, without})
	b.assertRow("config", false, "no committed .factory/config.json")
	b.assertRow("init completed (13.8)", false, "init block")
	commitAll(t, b.repo, file{configPath, "{"})
	b.assertRow("config", false, "not JSON")
}

func TestDoctorABuildPathOutsideTheSharedSubsetIsReported(t *testing.T) {
	b := newDoctorBox(t)
	cfg := sliceConfig(t)
	cfg.Set("build_paths", arr("^src/(?!x)", "^tests/"))
	b.ready(cfg)
	rows := b.rows()
	same(t, rows["config schema"].ok, false)
	contains(t, rows["config schema"].detail, "build_paths")
	if _, found := rows["no assessment blocker (13.6)"]; !found {
		t.Error("no assessment row")
	}
}

func TestDoctorABuildPathNobodyCanReadCrashes(t *testing.T) {
	b := newDoctorBox(t)
	cfg := sliceConfig(t)
	cfg.Set("build_paths", arr("src/**"))
	b.ready(cfg)
	b.exit(b.doctor(""), 1)
}

// loneKey is the slice config's text with one more key: a lone surrogate.
func loneKey(t testing.TB) string {
	cfg := sliceConfig(t)
	cfg.Set("LONE", 1)
	return strings.Replace(toJSON(t, cfg), `"LONE"`, `"\ud800"`, 1)
}

func TestDoctorALoneSurrogateInAKeyIsNotJSON(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil, file{configPath, loneKey(t)})
	b.assertRow("config", false, "not JSON")
}

func TestDoctorRepoTextMakesNoNewLine(t *testing.T) {
	b := newDoctorBox(t)
	cfg := sliceConfig(t)
	cfg.Set("x\nok    forged\x1b\u2028", 1)
	b.ready(cfg)
	r := b.exit(b.doctor(""), 3)
	contains(t, r.out, `x\u000aok    forged\u001b\u2028`)
	lines := strings.Split(strings.TrimSuffix(r.out, "\n"), "\n")
	for _, line := range lines[:len(lines)-1] {
		matches(t, line, "^(ok  |FAIL)  ")
	}
	lacks(t, r.out, "\x1b")
}

func TestDoctorACommittedConfigThatCannotBeRead(t *testing.T) {
	b := newDoctorBox(t)
	big := toJSON(t, sliceConfig(t)) + strings.Repeat(" ", 1_000_000)
	for i, x := range []struct{ content, detail string }{
		{big, "the committed config is over 1000000 bytes"},
		{"\xff", "the committed config is not UTF-8"},
		{`{"version": 1, "version": 1}`, "not JSON"},
	} {
		repo := filepath.Join(b.tmp, "unreadable"+itoa(i))
		makeRepo(t, repo, merged(healthy(), file{configPath, x.content}), origin)
		r := b.exit(b.doctor(repo), 3)
		contains(t, r.out, "FAIL  config: "+x.detail+"\n")
	}
}

func TestDoctorAClosedPipeIsAnExitCodeNotASignal(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil)
	command, env := b.command([]string{"--repo", b.repo, "doctor"}, runOpts{})
	read, write, err := os.Pipe()
	must(t, err)
	must(t, read.Close())
	defer write.Close()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	var errOut bytes.Buffer
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = b.tmp, env, write, &errOut
	_ = cmd.Run()
	if code := cmd.ProcessState.ExitCode(); code != 1 {
		t.Errorf("exit %d: %s", code, &errOut)
	}
}

func TestDoctorShapesThatCrash(t *testing.T) {
	b := newDoctorBox(t)
	makeRepo(t, b.repo, merged(healthy(), file{configPath, `{"build_paths": ["("]}`}), origin)
	b.assertCrash(b.doctor(""))
}

func TestDoctorAFolderThatIsNoRepo(t *testing.T) {
	b := newDoctorBox(t)
	b.assertCrash(b.doctor(""))
}

func TestDoctorReadsTheCommitNotTheWorkTree(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil)
	writeFile(t, filepath.Join(b.repo, configPath), "{broken")
	b.assertRow("config schema", true, "")
}

func TestDoctorYouTrackNeedsNoEventsWorkflow(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(youTrackConfig(t), file{eventsYML, without})
	rows := b.rows()
	same(t, rows["config schema"], row{true, ""})
	if _, found := rows["workflow "+eventsYML]; found {
		t.Error("events workflow checked")
	}
	same(t, rows["workflow "+factoryYML].ok, true)
	for name := range rows {
		lacks(t, name, "triage access")
	}
}

func TestDoctorYouTrackChecksAnEventsWorkflowThatIsThere(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(youTrackConfig(t), file{eventsYML, render(t, "factory-events.yml") + "# own\n"})
	contains(t, b.doctor("").out, "FAIL  workflow "+eventsYML+": line ")
}

func TestDoctorChecksAnImageWorkflowThatIsThere(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(youTrackConfig(t), file{imagesYML, render(t, "factory-images.yml") + "# own\n"})
	contains(t, b.doctor("").out, "FAIL  workflow "+imagesYML+": line ")
}

func (b doctorBox) assertDiffers(path, text string, line int) {
	b.t.Helper()
	commitAll(b.t, b.repo, file{path, text})
	contains(b.t, b.doctor("").out,
		"FAIL  workflow "+path+": line "+itoa(line)+" differs from the shipped template")
}

func TestDoctorEveryEditOfAFactoryWorkflowFails(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil)
	good := render(t, "factory.yml")
	lines := strings.Split(good, "\n")
	at := func(start string) int {
		t.Helper()
		for n, line := range lines {
			if strings.HasPrefix(line, start) {
				return n
			}
		}
		t.Fatalf("no line starts with %q", start)
		return 0
	}
	jobs, guard, top := at("jobs:"), at("  guard:"), at("permissions:")
	checksum, limit := at("          echo '"), at("    timeout-minutes:")
	// edit replaces line n with `new`; the first difference is the next line
	// when the old line stays.
	edit := func(name string, n int, new ...string) {
		t.Helper()
		out := append(append(append([]string{}, lines[:n]...), new...), lines[n+1:]...)
		line := n + 1
		if new[0] == lines[n] {
			line++
		}
		t.Log(name)
		b.assertDiffers(factoryYML, strings.Join(out, "\n"), line)
	}
	edit("comment after jobs", jobs, "jobs: # x")
	edit("anchor", guard, "  guard: &g")
	edit("space before the colon", guard, "  guard :")
	edit("write-all", top, "permissions: write-all")
	edit("form feed", guard, lines[guard]+"\f")
	edit("trailing space", guard, lines[guard]+" ")
	edit("local action", guard, lines[guard], "    uses: ./x")
	edit("secret", guard, lines[guard], "    env: { X: ${{ Secrets.X }} }")
	edit("added line", guard, lines[guard], "")
	edit("lone CR", guard, lines[guard]+"\r    run : x")
	edit("line separator", guard, lines[guard]+"\u2028    x: 1")
	edit("another job limit", limit, "    timeout-minutes: 26")

	// The first use of the checksum sets the value, the second differs.
	old, other := strings.Repeat("b", 64), strings.Repeat("c", 64)
	uses := []int{}
	for n, line := range lines {
		if strings.Contains(line, old) {
			uses = append(uses, n+1)
		}
	}
	changed := append([]string{}, lines...)
	changed[checksum] = strings.ReplaceAll(changed[checksum], old, other)
	b.assertDiffers(factoryYML, strings.Join(changed, "\n"), uses[1])

	b.assertDiffers(factoryYML, good+"\n", len(lines)+1)
	b.assertDiffers(factoryYML, strings.TrimSuffix(good, "\n"), len(lines))
	commitAll(t, b.repo, file{factoryYML, strings.ReplaceAll(good, "\n", "\r\n")})
	b.assertRow("workflow "+factoryYML, true, "")
}

func TestDoctorASecretInTheEventsWorkflowFails(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil)
	text := strings.Replace(render(t, "factory-events.yml"), "          ACTOR:",
		"          T: ${{ secrets.X }}\n          ACTOR:", 1)
	b.assertDiffers(eventsYML, text, lineOf(t, text, "secrets.X"))
}

func TestDoctorTheJobLimitFollowsTheConfig(t *testing.T) {
	b := newDoctorBox(t)
	cfg := sliceConfig(t)
	cfg.Set("caps", obj("step_minutes", 30))
	b.ready(cfg)
	contains(t, b.rows()["workflow "+factoryYML].detail, "differs from the shipped template")
	longer := strings.Replace(render(t, "factory.yml"), "timeout-minutes: 25", "timeout-minutes: 35", -1)
	commitAll(t, b.repo, file{factoryYML, longer})
	b.assertRow("workflow "+factoryYML, true, "")
}

func TestDoctorTheFactoryWorkflowNeedsAConfig(t *testing.T) {
	b := newDoctorBox(t)
	cfg := sliceConfig(t)
	cfg.Set("surprise", 1)
	b.ready(cfg)
	b.assertRow("workflow "+factoryYML, false, "the job limit needs a config that passes the schema")
	b.assertRow("workflow "+eventsYML, true, "")
}

func TestDoctorCodeowners(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil, file{".github/CODEOWNERS", without})
	b.assertRow("CODEOWNERS", false, "no CODEOWNERS file")
	commitAll(t, b.repo, file{"docs/CODEOWNERS", "* @o\n"})
	b.assertRow(ownersRow, true, "")
	commitAll(t, b.repo, file{".github/CODEOWNERS", ""}) // an empty file still wins
	same(t, b.rows()[ownersRow].ok, false)
}

func TestDoctorAnUnreadableCodeownersDoesNotFallThrough(t *testing.T) {
	b := newDoctorBox(t)
	big := "* @o\n" + strings.Repeat("# x\n", 250_000)
	for i, x := range []file{{".github/CODEOWNERS", "\xff @o\n"}, {".github/CODEOWNERS", big},
		{".github/CODEOWNERS/x", "* @o\n"}} {
		repo := filepath.Join(b.tmp, "owners"+itoa(i))
		makeRepo(t, repo, merged(healthy(), file{configPath, toJSON(t, sliceConfig(t))},
			file{"CODEOWNERS", "* @o\n"}, file{".github/CODEOWNERS", without}, x), origin)
		contains(t, b.doctor(repo).out,
			"FAIL  "+ownersRow+": .github/CODEOWNERS is not a UTF-8 file of at most 1000000 bytes\n")
	}
}

func TestDoctorALinkedCodeownersDoesNotFallThrough(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil, file{".github/CODEOWNERS", without}, file{"CODEOWNERS", "* @o\n"})
	symlink(t, "../CODEOWNERS", filepath.Join(b.repo, ".github", "CODEOWNERS"))
	commitAll(t, b.repo)
	same(t, b.rows()[ownersRow].ok, false)
}

func TestDoctorAnUnsupportedCodeownersLine(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil, file{".github/CODEOWNERS", "* @o\n# [x] !y \\ \u2028\n\r\n[Docs] @o\n"})
	b.assertRow(ownersRow, false, ".github/CODEOWNERS: line 4 is not supported")
}

func TestDoctorCodeownersNeedsCommittedFiles(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil, file{".github/CODEOWNERS", "/src/*.txt @o\n/src/a/ @o\n/.factory/config.json @o\n" +
		"/.factory/dod/build.md @o\n/.github/workflows/factory*.yml @o\n/.github/CODEOWNERS @o\n"},
		file{"tests/test_x.py", "x\n"}, file{".github/workflows/ci.yml", "on: push\n"}, file{"other/x", "x\n"})
	b.assertRow(ownersRow, false, ".factory/assessment.md, .factory/dod/intent.md, .factory/dod/plan.md, "+
		".factory/dod/pr.md, .factory/dod/spec.md")
	commitAll(t, b.repo, file{".github/CODEOWNERS", "* @o\n/.factory/\n/.factory/* @o\n"})
	b.assertRow(ownersRow, false, ".factory/dod/build.md, .factory/dod/intent.md, .factory/dod/plan.md, "+
		".factory/dod/pr.md, .factory/dod/spec.md")
	commitAll(t, b.repo, file{".github/CODEOWNERS", "* @o\n/tests/\n/.github/workflows/ci.yml\n"})
	b.assertRow(ownersRow, false, ".github/workflows/ci.yml, tests/test_app.py, tests/test_x.py")
}

func TestDoctorCodeownersAndInvalidBuildPaths(t *testing.T) {
	b := newDoctorBox(t)
	cfg := sliceConfig(t)
	cfg.Set("build_paths", arr("^src/(?=x)")) // outside the shared subset
	b.ready(cfg, file{".github/CODEOWNERS", "* @o\n"})
	contains(t, b.doctor("").out, "FAIL  "+ownersRow+": build_paths is not valid\n")
}

func TestDoctorABuildPathIsMatchedInItsNormalizedForm(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil, file{".github/CODEOWNERS", "/src/ @o\n/tests/ @o\n/.factory/ @o\n/.github/ @o\n"})
	b.assertRow(ownersRow, true, "")
	addEntry(t, b.repo, "\uff33rc/x.py", "x\n", "100644") // NFKC gives Src/x.py
	b.assertRow(ownersRow, false, "\uff33rc/x.py")
}

func TestDoctorAYouTrackCommentAuthorsOfTheWrongType(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil)
	for _, value := range []any{5, true} {
		cfg := youTrackConfig(t)
		set(cfg, value, "tracker", "comment_authors")
		commitAll(t, b.repo, file{configPath, toJSON(t, cfg)})
		contains(t, b.rows()["config schema"].detail, "comment_authors")
	}
}

func TestDoctorCodeownersWorkLimit(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil, file{".github/CODEOWNERS", "* @o\n" + strings.Repeat("/b @o\n", 100_000)})
	deep := func(number int) { // one walk of a rule costs a step for each part
		t.Helper()
		addEntry(t, b.repo, ".factory/"+itoa(number)+"/"+strings.Repeat("a/", 1500)+"f", "x\n", "100644")
	}
	for number := range 3 {
		deep(number)
	}
	b.assertRow(ownersRow, true, "")
	deep(3)
	b.assertRow(ownersRow, false, ".github/CODEOWNERS: more than 500000000 matching steps")
}

func TestDoctorAConfigThatIsNoObject(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil)
	for _, text := range []string{"[]", "[1]", "5", `"init"`, "false", "null"} {
		commitAll(t, b.repo, file{configPath, text})
		b.assertRow("config", false, "not a JSON object")
		b.assertRow("init completed (13.8)", false, "init block")
	}
}

func TestDoctorAConfigSectionOfTheWrongType(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil)
	for _, x := range []struct {
		key   string
		value any
	}{{"tracker", "youtrack"}, {"tracker", arr(obj())}, {"git_host", 5}, {"harness", "x"}, {"build_paths", 5},
		{"tracker", obj("comment_authors", 5)}} {
		cfg := strictjson.Copy(sliceConfig(t)).(*strictjson.Object)
		cfg.Set(x.key, x.value)
		commitAll(t, b.repo, file{configPath, toJSON(t, cfg)})
		same(t, b.rows()["config schema"].ok, false)
	}
}

func TestDoctorBlankLinesDoNotSlowTheLint(t *testing.T) {
	b := newDoctorBox(t)
	text := strings.Replace(render(t, "factory.yml"), "  guard:\n", "  guard:\n"+strings.Repeat("\n", 200_000), 1)
	b.ready(nil, file{factoryYML, text})
	got := b.rows()["workflow "+factoryYML] // the harness timeout bounds the run
	same(t, got.ok, false)
	lacks(t, got.detail, "environment")
}

func TestDoctorAnEmptyDefinitionOfDone(t *testing.T) {
	b := newDoctorBox(t)
	b.ready(nil, file{".factory/dod/pr.md", ""})
	same(t, b.rows()["definition-of-done files"].ok, false)
}

// --- CODEOWNERS matching, through the probe -------------------------------------

var ownedPaths = []any{".factory/config.json", "src/x.py", "src/a/b.py", "docs/x.md", "a/docs/y/z.md",
	"apps/w", "x/logs/1"}

func TestDoctorCodeownersMatching(t *testing.T) {
	// One letter per path: y is owned.
	cases := []struct{ text, want string }{
		{"* @all\n/docs/ @docs\n.factory/ @ops\n", "yyyyyyy"},
		{"* @a\n.factory/\n", "nyyyyyy"},
		{"/src/ @a\n", "nyynnnn"},
		{"src/* @a\n", "nynnnnn"},
		{"docs/* @a\n", "nnnynnn"},
		{"docs/ @a\n", "nnnyynn"},
		{"docs @a\n", "nnnyynn"},
		{"/docs @a\n", "nnnynnn"},
		{"apps/ @a\n", "nnnnnyn"},
		{"**/logs @a\n", "nnnnnny"},
		{"a/**/z.md @a\n", "nnnnynn"},
		{"src/**/x.py @a\n", "nynnnnn"},
		{"src/** @a\n", "nyynnnn"},
		{"*.py @a # @b\n", "nyynnnn"},
		{"src/?.py @a\n", "nynnnnn"},
		{"s?? @a\n", "nnnnnnn"},    // a wildcard names a file only
		{"* @a\ns??\n", "ynnyyyy"}, // without owner it names folders too
		{"* @a\n*.py nobody\n", "ynnyyyy"},
		{"* @a b@c.example\n", "yyyyyyy"},
		{"* @org/team-1.x @u_x\r\n", "yyyyyyy"},
		{"* @a owner\n", "nnnnnnn"},
		{"* owner\n", "nnnnnnn"},
		{"* @\n", "nnnnnnn"},
		{"*\t@a\n", "yyyyyyy"},
		{"**" + strings.Repeat("/*", 40) + "/nothing @a\n" + strings.Repeat("a*", 2000) + "b @a\n",
			"nnnnnnn"}, // no backtracking
	}
	var requests []any
	for _, c := range cases {
		requests = append(requests, obj("op", "codeowners_cover", "text", c.text, "paths", ownedPaths))
	}
	for i, answer := range probe(t, requests) {
		want := []any{}
		for _, letter := range cases[i].want {
			want = append(want, letter == 'y')
		}
		t.Log(cases[i].text[:min(60, len(cases[i].text))])
		equal(t, answer, obj("ok", want))
	}
}

func TestDoctorCodeownersUnsupported(t *testing.T) {
	cases := []string{"!x @a", "[x] @a", "a\\ b @a", "a**/x @a", "x** @a", "/ @a", "a//b @a", "x\u00a0@a",
		"x @a\u2028* @b", "x @a\fy", "x\r\r\n", "x\x00 @a"}
	var requests []any
	for _, c := range cases {
		requests = append(requests, obj("op", "codeowners_cover", "text", "* @o\n"+c, "paths", arr("x")))
	}
	for i, answer := range probe(t, requests) {
		t.Log(cases[i])
		equal(t, answer, obj("error", "line 2 is not supported"))
	}
}
