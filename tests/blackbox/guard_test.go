package blackbox

// `guard` against a fake GitHub and a local Git remote. The program asks for
// `https://github.com/<repo>.git`. A `git` shim on PATH sends that to a bare
// repository, so no test needs a switch in the program.

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const (
	trackerToken = "ghs_TRACKERtoken0123456789"
	gitToken     = "ghs_GITtoken9876543210"
	ghPath       = "/repos/example-org/example-repo"
	guardTitle   = "Save a search"
	guardBody    = "## Intent\n\nLet customers save a search, so they find it again faster.\n"
	intentPath   = "openspec/changes/7/intent.md"
	intentText   = "# Intent\n"
)

func personDoc(uid int) *strictjson.Object {
	return obj("login", fmt.Sprintf("user%d", uid), "id", uid, "type", "User")
}

func botDoc() *strictjson.Object {
	return obj("login", "github-actions[bot]", "id", 41898282, "type", "Bot")
}

func at(minute int) string { return fmt.Sprintf("2026-12-01T%02d:%02d:00Z", 9+minute/60, minute%60) }

func sha256Hex(data string) string {
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:])
}

// guardBox is a box with a fake GitHub and a local Git remote. The publish
// tests use it too.
type guardBox struct {
	*box
	remote, bin, argvLog, envLog string
	base, intent                 string // commits of `main` and of the ticket branch
}

func newGuardBox(t *testing.T) *guardBox {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	g := &guardBox{box: newBox(t)}
	g.project(sliceConfig(t))
	g.remote = filepath.Join(g.tmp, "remote.git")
	source := filepath.Join(g.tmp, "source")
	must(t, os.Mkdir(source, 0o755))
	g.git(source, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(source, "app.py"), "print('hi')\n")
	writeFile(t, filepath.Join(source, "CODEOWNERS"), "# owners\n* @User1001 @example-org/devs\n")
	g.base = g.commit(source, "base")
	writeFile(t, filepath.Join(source, intentPath), intentText)
	g.intent = g.commit(source, "intent")
	g.git(g.tmp, "init", "-q", "--bare", g.remote)
	g.git(source, "push", "-q", g.remote, g.base+":refs/heads/main", g.intent+":refs/heads/factory/7")
	g.shim()
	return g
}

// --- local Git ----------------------------------------------------------------

func (g *guardBox) git(dir string, args ...string) string {
	g.t.Helper()
	return strings.TrimSpace(g.gitRaw(dir, args...))
}

// gitRaw is what Git printed, byte for byte.
func (g *guardBox) gitRaw(dir string, args ...string) string {
	g.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + g.home, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid"}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		g.t.Fatalf("git %q: %v: %s", args, err, &errOut)
	}
	return out.String()
}

func (g *guardBox) commit(source, message string) string {
	g.t.Helper()
	g.git(source, "add", "-A")
	g.git(source, "commit", "-q", "-m", message)
	return g.git(source, "rev-parse", "HEAD")
}

// shim is a `git` that records its arguments and points GitHub at the local
// remote.
func (g *guardBox) shim() {
	g.t.Helper()
	real, err := exec.LookPath("git")
	must(g.t, err)
	g.bin = filepath.Join(g.tmp, "bin")
	must(g.t, os.Mkdir(g.bin, 0o755))
	g.argvLog, g.envLog = filepath.Join(g.tmp, "git-argv"), filepath.Join(g.tmp, "git-env")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" >> '" + g.argvLog + "'\n" +
		"env >> '" + g.envLog + "'\n" +
		"exec '" + real + "' -c protocol.file.allow=always " +
		"-c 'url.file://" + g.remote + ".insteadOf=https://github.com/example-org/example-repo.git' \"$@\"\n"
	must(g.t, os.WriteFile(filepath.Join(g.bin, "git"), []byte(script), 0o755))
}

// --- the fake ticket ----------------------------------------------------------

// event is one label change: the minute, who, "+" or "-", and the state.
type event struct {
	minute int
	actor  *strictjson.Object
	sign   string
	state  string
}

type comment struct {
	minute int
	user   *strictjson.Object
	body   string
	edited bool
}

type ticketDoc struct {
	labels   []string
	events   []event
	comments []comment
	branch   string // head of the ticket branch; "": no branch
	state    string // "": OPEN
	title    string // "": guardTitle
	body     string // "": guardBody
	edited   int    // minute of the last edit of the description; 0: never
}

func stateLabel(t testing.TB, name string) string {
	if v, ok := dig(sliceConfig(t), "tracker", "states", name).(string); ok {
		return v
	}
	return name
}

func graphqlActor(user *strictjson.Object) any {
	return obj("__typename", user.Value("type"), "login", strings.TrimSuffix(user.Value("login").(string), "[bot]"),
		"databaseId", user.Value("id"))
}

func gitRef(branch, sha string) any {
	return obj("ref", "refs/heads/"+branch, "object", obj("type", "commit", "sha", sha))
}

// ticket serves the ticket. A second call changes it.
func (g *guardBox) ticket(x ticketDoc) *fakeGitHub {
	g.t.Helper()
	fake := g.fake
	if fake == nil {
		fake = g.github()
	}
	if x.state == "" {
		x.state = "OPEN"
	}
	if x.title == "" {
		x.title = guardTitle
	}
	if x.body == "" {
		x.body = guardBody
	}
	labels := []any{}
	for _, name := range x.labels {
		labels = append(labels, obj("name", stateLabel(g.t, name)))
	}
	var lastEdit any
	if x.edited != 0 {
		lastEdit = at(x.edited)
	}
	fake.serve("graphql issue", obj("data", obj("repository", obj("issue", obj(
		"id", "I_1", "number", 7, "title", x.title, "body", x.body, "state", x.state, "createdAt", at(0),
		"updatedAt", at(0), "lastEditedAt", lastEdit, "author", graphqlActor(personDoc(1001)),
		"labels", obj("totalCount", len(labels), "pageInfo", obj("hasNextPage", false), "nodes", labels),
		"userContentEdits", obj("totalCount", 0))))), 200)
	nodes := []any{}
	for i, c := range x.comments {
		var edited any
		if c.edited {
			edited = at(c.minute + 1)
		}
		nodes = append(nodes, obj("id", fmt.Sprintf("IC_%d", i), "fullDatabaseId", fmt.Sprint(2500000000+i),
			"body", c.body, "createdAt", at(c.minute), "updatedAt", at(c.minute), "lastEditedAt", edited,
			"author", graphqlActor(c.user)))
	}
	fake.serve("graphql comments", obj("data", obj("repository", obj("issue", obj("comments", obj(
		"pageInfo", obj("hasNextPage", false, "endCursor", nil), "nodes", nodes))))), 200)
	events := []any{}
	for i, e := range x.events {
		action := "unlabeled"
		if e.sign == "+" {
			action = "labeled"
		}
		events = append(events, obj("id", 9000+i, "node_id", fmt.Sprintf("LE_%d", i), "event", action,
			"label", obj("name", stateLabel(g.t, e.state)), "actor", e.actor, "created_at", at(e.minute),
			"performed_via_github_app", nil))
	}
	fake.serve("GET "+ghPath+"/issues/7/timeline?per_page=100", events, 200)
	fake.serve("GET "+ghPath, obj("default_branch", "main"), 200)
	fake.serve("GET "+ghPath+"/git/ref/heads/main", gitRef("main", g.base), 200)
	if x.branch != "" {
		fake.serve("GET "+ghPath+"/git/ref/heads/factory/7", gitRef("factory/7", x.branch), 200)
	} else {
		fake.serve("GET "+ghPath+"/git/ref/heads/factory/7", obj("message", "Not Found"), 404)
	}
	fake.serve("GET "+ghPath+
		"/pulls?per_page=100&head=example-org%3Afactory%2F7&state=all&sort=created&direction=asc", arr(), 200)
	created := obj("id", 2500000099, "node_id", "IC_new", "user", botDoc(), "body", "x", "created_at", at(59),
		"updated_at", at(59))
	fake.serve("POST "+ghPath+"/issues/7/comments", created, 201)
	fake.serve("POST "+ghPath+"/issues/7/labels", arr(), 200)
	states := dig(sliceConfig(g.t), "tracker", "states").(*strictjson.Object)
	for _, key := range states.Keys {
		name := states.Value(key).(string)
		fake.serve("DELETE "+ghPath+"/issues/7/labels/"+strings.ReplaceAll(name, ":", "%3A"), arr(), 200)
	}
	return fake
}

func (g *guardBox) guardKey(key string, env ...string) result {
	g.t.Helper()
	all := map[string]string{"FACTORY_KEY": key, "FACTORY_TRACKER_TOKEN": trackerToken, "FACTORY_GIT_TOKEN": gitToken,
		"GITHUB_REF_NAME": "main", "GITHUB_RUN_ID": "77", "GITHUB_OUTPUT": filepath.Join(g.tmp, "gh-output"),
		"PATH": g.bin + string(os.PathListSeparator) + os.Getenv("PATH")}
	for i := 0; i < len(env); i += 2 {
		all[env[i]] = env[i+1]
	}
	return g.exec(runOpts{env: all}, "--repo", g.repo, "guard", "--workdir", g.work)
}

func (g *guardBox) guard(env ...string) result {
	g.t.Helper()
	return g.guardKey("7", env...)
}

// outputs is the text of GITHUB_OUTPUT.
func (g *guardBox) outputs() string {
	data, err := os.ReadFile(filepath.Join(g.tmp, "gh-output"))
	if err != nil {
		return ""
	}
	return string(data)
}

func (g *guardBox) posted() []string {
	g.t.Helper()
	var out []string
	for _, r := range g.fake.requests() {
		if r.route == "POST "+ghPath+"/issues/7/comments" {
			out = append(out, dig(parseJSON(g.t, string(r.body)), "body").(string))
		}
	}
	return out
}

// writes are the comment and label calls in order, as `METHOD tail`.
func (g *guardBox) writes() []string {
	out := []string{}
	for _, r := range g.fake.requests() {
		method, path, _ := strings.Cut(r.route, " ")
		if _, tail, found := strings.Cut(path, "/issues/7/"); found && (method == "POST" || method == "DELETE") {
			out = append(out, method+" "+tail)
		}
	}
	return out
}

func (g *guardBox) gatedHistory() ([]event, []comment) {
	marker := func(kind, extra string) string {
		phase := "intent"
		if kind == "gate2" {
			phase = "spec"
		}
		return "[AI] text\n\nFACTORY v1 kind=" + kind + " key=7 phase=" + phase +
			" run=r1 runkey=0123456789abcdef " + extra + "\n"
	}
	files := sha256Hex(intentPath + "\t100644\t" + sha256Hex(intentText) + "\n")
	events := []event{{1, personDoc(1001), "+", "intent"}, {4, botDoc(), "-", "intent"},
		{4, botDoc(), "+", "intent_review"}, {6, personDoc(1001), "-", "intent_review"},
		{6, personDoc(1001), "+", "spec"}}
	comments := []comment{{2, botDoc(), marker("gate1", "actor=1001 tickethash="+ticketHash), false},
		{3, botDoc(), marker("intent", "commit="+g.intent+" base="+g.base+" framework=openspec change=7 hash="+
			files+" assumes=- source=drafted"), false}}
	return events, comments
}

func (g *guardBox) tarball(fake *fakeGitHub, data string) {
	fake.serve("GET "+ghPath+"/tarball/"+g.intent, []byte(data), 200)
}

func intentStart() ticketDoc {
	return ticketDoc{labels: []string{"intent"}, events: []event{{1, personDoc(1001), "+", "intent"}}}
}

// --- the tests ----------------------------------------------------------------

func TestGuardGate1StartsAnIntentRun(t *testing.T) {
	g := newGuardBox(t)
	fake := g.ticket(intentStart())
	r := g.exit(g.guard(), 0)
	contains(t, r.err, "factory guard: run: Gate 1 passed")
	posted := g.posted()
	same(t, len(posted), 2)
	runkey := sha256Hex("7|intent|-|")[:16]
	same(t, posted[0], "[AI] Gate 1 passed: the ticket entered the factory.\n\n"+
		"FACTORY v1 kind=gate1 key=7 phase=intent run=77-1 runkey="+runkey+" actor=1001 tickethash="+ticketHash+"\n")
	start := regexp.MustCompile(`^\[AI\] Run started\.\n\nFACTORY v1 kind=start key=7 phase=intent run=77-1 ` +
		`runkey=` + runkey + ` attempt=1 expires=[0-9]{10}\n$`)
	if !start.MatchString(posted[1]) {
		t.Errorf("start comment: %q", posted[1])
	}
	equal(t, g.get("in/guard.json"), obj("version", 1, "key", "7", "phase", "intent", "run", "77-1",
		"runkey", runkey, "ref", "main", "base", g.base, "input", nil, "intent", nil, "spec", nil, "plan", nil,
		"framework", "openspec", "change", "7", "tickethash", ticketHash, "approver", nil))
	equal(t, g.get("in/authors.json"), obj("version", 1, "members", obj("codeowners", arr("1001"))))
	noFile(t, filepath.Join(g.work, "in", "base.tar")) // intent runs get no code export
	same(t, g.outputs(), "proceed=true\nphase=intent\nrunkey="+runkey+"\nrun_value=77-1\n")
	equal(t, authorizations(fake), []string{"Bearer " + gitToken, "Bearer " + trackerToken})
}

func TestGuardTheRunValueOutputNamesTheAttempt(t *testing.T) {
	g := newGuardBox(t)
	g.ticket(intentStart())
	g.exit(g.guard("GITHUB_RUN_ATTEMPT", "2"), 0)
	contains(t, g.outputs(), "\nrun_value=77-2\n")
	posted := g.posted()
	contains(t, posted[len(posted)-1], " run=77-2 ")
}

func TestGuardGitGetsTheTokenAsAHeaderOnly(t *testing.T) {
	g := newGuardBox(t)
	g.ticket(intentStart())
	g.exit(g.guard(), 0)
	argv, env := readFile(t, g.argvLog), readFile(t, g.envLog)
	contains(t, argv, "fetch\n")
	// Any local process can read the arguments. The header holds the token in
	// base64, so that form must not be there either.
	lacks(t, argv, gitToken)
	lacks(t, argv, base64.StdEncoding.EncodeToString([]byte("x-access-token:"+gitToken)))
	lacks(t, argv, "extraHeader")
	lacks(t, argv+env, trackerToken)
	contains(t, env, "extraHeader")
	for _, name := range []string{"FACTORY_", "GITHUB_"} {
		lacks(t, env, name) // Git gets an environment of its own
	}
}

func TestGuardGate2ExportsTheApprovedCommit(t *testing.T) {
	g := newGuardBox(t)
	events, comments := g.gatedHistory()
	fake := g.ticket(ticketDoc{labels: []string{"spec"}, events: events, comments: comments, branch: g.intent})
	var out bytes.Buffer
	w := tar.NewWriter(&out)
	must(t, w.WriteHeader(&tar.Header{Name: "example/app.py", Mode: 0o644, Typeflag: tar.TypeReg,
		Format: tar.FormatUSTAR}))
	must(t, w.Close())
	g.tarball(fake, gzipped(t, out.Bytes()))
	r := g.exit(g.guard(), 0)
	contains(t, r.err, "factory guard: run: gate2 passed")
	var kinds []string
	for _, body := range g.posted() {
		lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
		kinds = append(kinds, strings.Fields(lines[len(lines)-1])[2])
	}
	equal(t, kinds, []string{"kind=gate2", "kind=start"})
	doc := g.get("in/guard.json")
	equal(t, arr(dig(doc, "phase"), dig(doc, "intent"), dig(doc, "base")), arr("spec", g.intent, g.base))
	same(t, readFile(t, filepath.Join(g.work, "in", "base.tar")), out.String())
}

func TestGuardADownloadThatIsNoTarFileFails(t *testing.T) {
	g := newGuardBox(t)
	events, comments := g.gatedHistory()
	fake := g.ticket(ticketDoc{labels: []string{"spec"}, events: events, comments: comments, branch: g.intent})
	g.tarball(fake, gzipped(t, []byte(strings.Repeat("<html>", 200))))
	g.exit(g.guard(), 5)
	noFile(t, filepath.Join(g.work, "in", "base.tar"))
}

func TestGuardMovedBranchStopsTheTicket(t *testing.T) {
	g := newGuardBox(t)
	events, comments := g.gatedHistory()
	g.ticket(ticketDoc{labels: []string{"spec"}, events: events, comments: comments, branch: g.base})
	r := g.exit(g.guard(), 2)
	contains(t, r.err, "head_changed: the branch head is not the commit of the latest marker")
	equal(t, g.writes(), []string{"POST labels", "POST comments", "DELETE labels/factory%3Aspec"})
}

func TestGuardActorNotAllowedStopsTheTicket(t *testing.T) {
	g := newGuardBox(t)
	g.ticket(ticketDoc{labels: []string{"intent"}, events: []event{{1, personDoc(9999), "+", "intent"}}})
	g.exit(g.guard(), 2)
	posted := g.posted()
	same(t, len(posted) > 0, true)
	first, _, _ := strings.Cut(posted[0], "\n")
	same(t, first, "[AI] Stopped (actor_not_allowed). A person must look at this ticket.")
	equal(t, g.writes(), []string{"POST labels", "POST comments", "DELETE labels/factory%3Aintent"})
	same(t, g.outputs(), "proceed=false\nphase=intent\nrunkey=\nrun_value=\n")
	noFile(t, filepath.Join(g.work, "in", "guard.json"))
}

// stoppedThenMovedBack is a stop, then a removal of the label by someone outside
// gate1_actors (ADR-0041).
func (g *guardBox) stoppedThenMovedBack(comments ...comment) {
	g.t.Helper()
	events := []event{{1, personDoc(1001), "+", "intent"}, {2, botDoc(), "-", "intent"},
		{2, botDoc(), "+", "stopped"}, {3, personDoc(9999), "-", "stopped"}, {3, personDoc(9999), "+", "intent"}}
	g.ticket(ticketDoc{labels: []string{"intent"}, events: events,
		comments: append(comments, comment{4, personDoc(1001), "[Human] please go on", false})})
}

func TestGuardADeletedStopCommentDoesNotRestart(t *testing.T) {
	g := newGuardBox(t)
	g.stoppedThenMovedBack()
	r := g.exit(g.guard(), 10)
	contains(t, r.err, "the stopped label was added after the last reset")
	equal(t, g.writes(), []string{})
}

func TestGuardAnEmptiedStopCommentDoesNotRestart(t *testing.T) {
	g := newGuardBox(t)
	g.stoppedThenMovedBack(comment{2, botDoc(), "[AI] ok", false})
	g.exit(g.guard(), 10)
	equal(t, g.writes(), []string{})
}

func TestGuardClosedTicketIsIgnored(t *testing.T) {
	g := newGuardBox(t)
	x := intentStart()
	x.state = "CLOSED"
	g.ticket(x)
	g.exit(g.guard(), 10)
	equal(t, g.writes(), []string{})
	same(t, g.outputs(), "proceed=false\nphase=\nrunkey=\nrun_value=\n")
}

func TestGuardOtherRefIsRefused(t *testing.T) {
	g := newGuardBox(t)
	g.ticket(intentStart())
	g.exit(g.guard("GITHUB_REF_NAME", "feature"), 2)
	equal(t, g.writes(), []string{})
}

func TestGuardBadKeyIsRefusedBeforeAnyCall(t *testing.T) {
	g := newGuardBox(t)
	fake := g.github()
	for _, key := range []string{"../main", "07", "", "7;x"} {
		g.exit(g.guardKey(key), 2)
	}
	equal(t, fake.routes(), []any(nil))
	noFile(t, g.argvLog)
}

func TestGuardSecretOfAnotherJobAborts(t *testing.T) {
	g := newGuardBox(t)
	fake := g.github()
	for _, x := range [][2]string{{"FACTORY_MODEL_TOKEN", "m"}, {"GH_TOKEN", "x"}, {"FACTORY_EXITS", "1"},
		{"SURPRISE", "1"}} {
		r := g.exit(g.guard(x[0], x[1]), 1)
		contains(t, r.err, "environment refused: "+x[0])
	}
	equal(t, fake.routes(), []any(nil))
}

func TestGuardTokensAreRequired(t *testing.T) {
	g := newGuardBox(t)
	fake := g.github()
	r := g.exit(g.guard("FACTORY_GIT_TOKEN", ""), 1)
	contains(t, r.err, "FACTORY_TRACKER_TOKEN and FACTORY_GIT_TOKEN must be set")
	equal(t, fake.routes(), []any(nil))
}

func TestGuardTrackerErrorIsATransportError(t *testing.T) {
	g := newGuardBox(t)
	g.github().serve("graphql issue", obj("message", "Not Found"), 404)
	r := g.exit(g.guard(), 5)
	lacks(t, r.out+r.err, trackerToken)
}

func TestGuardGroupsAndCodeownersResolveToAccountIDs(t *testing.T) {
	g := newGuardBox(t)
	cfg := sliceConfig(t)
	set(cfg, "group:example-org/devs", "tracker", "gate1_actors")
	set(cfg, arr("gate1_actors", "codeowners"), "tracker", "comment_authors")
	g.project(cfg)
	x := intentStart()
	x.comments = []comment{{2, personDoc(1002), "[Human] hi\n", false}, {3, personDoc(1003), "hi\n", false},
		{4, botDoc(), "hi\n", false}}
	fake := g.ticket(x)
	const team = "/orgs/example-org/teams/devs"
	fake.serve("GET "+team, obj("slug", "devs"), 200)
	fake.serve("GET "+team+"/memberships/user1001", obj("state", "active", "role", "member"), 200)
	// The login of account 1002 names another account now (ADR-0016).
	fake.serve("GET "+team+"/memberships/user1002", obj("state", "active", "role", "member"), 200)
	fake.serve("GET /users/user1002", personDoc(9999), 200)
	// An unreadable membership is no membership.
	fake.serve("GET "+team+"/memberships/user1003", obj("message", "Forbidden"), 403)
	// A bot holds no role, whatever the team says.
	fake.serve("GET "+team+"/memberships/github-actions*", obj("state", "active", "role", "member"), 200)
	fake.serve("GET /users/github-actions*", botDoc(), 200)
	fake.serve("GET /users/user1001", personDoc(1001), 200)
	g.exit(g.guard(), 0)
	equal(t, g.get("in/authors.json"), obj("version", 1, "members", obj(
		"codeowners", arr("1001"), "group:example-org/devs", arr("1001"))))
	equal(t, dig(g.get("in/guard.json"), "input"), nil) // the writers of the comments hold no role
}

func TestGuardOddEnvironmentsFailClosed(t *testing.T) {
	g := newGuardBox(t)
	fake := g.ticket(intentStart())
	r := g.exit(g.guard("", "x"), 1) // a variable with no name
	contains(t, r.err, "environment refused:  is neither")
	g.exit(g.guard("PATH", ""), 1) // an empty PATH finds no git
	equal(t, fake.routes(), []any(nil))
	g.exit(g.guard("FACTORY_FRAMEWORK", "\xff"), 1) // a value that is not UTF-8 is not written
	noFile(t, filepath.Join(g.work, "in", "guard.json"))
	// The run key is out already, so the failure job can record the crash (ADR-0047).
	out := regexp.MustCompile(`\Aproceed=true\nphase=intent\nrunkey=[0-9a-f]{16}\nrun_value=77-1\n\z`)
	if !out.MatchString(g.outputs()) {
		t.Errorf("outputs: %q", g.outputs())
	}
}

func TestGuardAFailedStartPostStillGivesTheRunKey(t *testing.T) { // ADR-0047
	g := newGuardBox(t)
	fake := g.ticket(intentStart())
	fake.serve("POST "+ghPath+"/issues/7/comments", obj("message", "boom"), 500)
	g.exit(g.guard(), 5)
	contains(t, g.outputs(), "runkey=")
}

func TestGuardInitGate(t *testing.T) {
	g := newGuardBox(t)
	must(t, os.Remove(filepath.Join(g.repo, ".factory", "assessment.md")))
	g.exit(g.guard(), 7)
}

// Only the factory's own bot counts, by its account ID. Another app with write
// access is not the factory.
func otherBot() *strictjson.Object { return obj("login", "other-app[bot]", "id", 999, "type", "Bot") }

func TestGuardAMarkerOfAnotherBotPassesNoGate(t *testing.T) {
	for _, forged := range []int{0, 1} { // the gate1 marker, then the intent marker
		g := newGuardBox(t)
		events, comments := g.gatedHistory()
		comments[forged].user = otherBot()
		g.ticket(ticketDoc{labels: []string{"spec"}, events: events, comments: comments, branch: g.intent})
		r := g.guard()
		if r.code == 0 {
			t.Error(forged, "a run started:", r.err)
		}
		lacks(t, r.err, "gate2 passed")
	}
}

// A marker that someone edited proves nothing (7.2).
func TestGuardAnEditedMarkerPassesNoGate(t *testing.T) {
	for _, edited := range []int{0, 1} { // the gate1 marker, then the intent marker
		g := newGuardBox(t)
		events, comments := g.gatedHistory()
		comments[edited].edited = true
		g.ticket(ticketDoc{labels: []string{"spec"}, events: events, comments: comments, branch: g.intent})
		r := g.guard()
		if r.code == 0 {
			t.Error(edited, "a run started:", r.err)
		}
		lacks(t, r.err, "gate2 passed")
	}
}

// The description must be the one a person moved to intent (7.3).
func TestGuardADescriptionEditedAfterGate1Stops(t *testing.T) {
	g := newGuardBox(t)
	x := intentStart()
	x.edited = 30
	g.ticket(x)
	r := g.exit(g.guard(), 2)
	contains(t, r.err, "ticket_changed: the description was edited after the Gate 1 move")
}

func TestGuardAnotherBotDoesNotResumeATicket(t *testing.T) {
	move := func(by *strictjson.Object) (*guardBox, result) {
		g := newGuardBox(t)
		events := []event{{1, personDoc(1001), "+", "intent"}, {4, botDoc(), "-", "intent"},
			{4, botDoc(), "+", "intent_waiting"}, {6, by, "-", "intent_waiting"}, {6, by, "+", "intent"}}
		g.ticket(ticketDoc{labels: []string{"intent"}, events: events, comments: []comment{
			{2, botDoc(), "FACTORY v1 kind=gate1 key=7 phase=intent run=r1 runkey=0123456789abcdef actor=1001 " +
				"tickethash=" + ticketHash + "\n", false},
			{5, personDoc(1001), "[Human] here is the answer", false}}})
		return g, g.guard()
	}
	g, own := move(botDoc())
	g.exit(own, 0)
	_, other := move(otherBot())
	if other.code == 0 {
		t.Error("another bot resumed the ticket:", other.err)
	}
}
