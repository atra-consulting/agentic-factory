package blackbox

// `factory publish` against a fake GitHub and a local Git remote. Each run goes
// through `guard` and `fetch` of the same program first. The test writes what
// the agent would write, then calls `publish`. The fake ticket takes over every
// comment and label the program writes, so one run follows the other.

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

type publishBox struct {
	*guardBox
	labels       []string
	events       []event
	comments     []comment
	minute, read int
	title, body  string
	runID        string
	seenBefore   int
}

func newPublishBox(t *testing.T) *publishBox {
	t.Helper()
	p := &publishBox{guardBox: newGuardBox(t), title: guardTitle, body: guardBody, runID: "77"}
	// A ticket run starts without a factory branch: publish makes it.
	p.git(p.tmp, "--git-dir", p.remote, "update-ref", "-d", "refs/heads/factory/7")
	p.person(1001, "intent")
	return p
}

// --- the simulated ticket ------------------------------------------------------

func (p *publishBox) tick() int {
	p.minute++
	return p.minute
}

// person: a person moves the ticket.
func (p *publishBox) person(uid int, state string) {
	p.t.Helper()
	p.absorb()
	for _, old := range p.labels {
		p.events = append(p.events, event{p.tick(), personDoc(uid), "-", old})
	}
	p.labels = []string{state}
	p.events = append(p.events, event{p.tick(), personDoc(uid), "+", state})
}

// head is the commit of the factory branch, or "".
func (p *publishBox) head() string {
	out, err := exec.Command("git", "--git-dir", p.remote, "rev-parse", "-q", "--verify",
		"refs/heads/factory/7").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func unescape(t testing.TB, text string) string {
	t.Helper()
	out, err := url.PathUnescape(text)
	must(t, err)
	return out
}

// lastSegment is the last path segment, decoded.
func lastSegment(t testing.TB, path string) string {
	return unescape(t, path[strings.LastIndex(path, "/")+1:])
}

func addedLabels(t testing.TB, body []byte) []any {
	return dig(parseJSON(t, string(body)), "labels").([]any)
}

// absorb takes over what the program wrote since the last call.
func (p *publishBox) absorb() {
	p.t.Helper()
	if p.fake == nil {
		return
	}
	states := dig(sliceConfig(p.t), "tracker", "states").(*strictjson.Object)
	stateOf := map[string]string{}
	for _, key := range states.Keys {
		stateOf[states.Value(key).(string)] = key
	}
	all := p.fake.requests()
	for _, r := range all[p.read:] {
		method, path, _ := strings.Cut(r.route, " ")
		switch {
		case r.route == "POST "+ghPath+"/issues/7/comments":
			p.comments = append(p.comments,
				comment{p.tick(), botDoc(), dig(parseJSON(p.t, string(r.body)), "body").(string), false})
		case r.route == "POST "+ghPath+"/issues/7/labels":
			for _, label := range addedLabels(p.t, r.body) {
				state := stateOf[label.(string)]
				p.labels = append(p.labels, state)
				p.events = append(p.events, event{p.tick(), botDoc(), "+", state})
			}
		case method == "DELETE" && strings.Contains(path, "/issues/7/labels/"):
			state := stateOf[lastSegment(p.t, path)]
			i := slices.Index(p.labels, state)
			if i < 0 {
				p.t.Fatalf("removed a label the ticket does not hold: %s", state)
			}
			p.labels = slices.Delete(p.labels, i, i+1)
			p.events = append(p.events, event{p.tick(), botDoc(), "-", state})
		}
	}
	p.read = len(all)
}

const pullsRoute = ghPath + "/pulls?per_page=100&head=example-org%3Afactory%2F7&state=all&sort=created&direction=asc"

func (p *publishBox) pull() any {
	ref := func(name string) any {
		return obj("ref", name, "sha", p.base, "repo", obj("full_name", "example-org/example-repo"))
	}
	return obj("number", 12, "title", "factory: x", "state", "open", "merged_at", nil, "merged", false,
		"merge_commit_sha", nil, "draft", false, "head", ref("factory/7"), "base", ref("main"), "user", botDoc(),
		"html_url", "https://github.com/example-org/example-repo/pull/12")
}

func (p *publishBox) serve() *fakeGitHub {
	p.t.Helper()
	p.absorb()
	head := p.head()
	fake := p.ticket(ticketDoc{labels: p.labels, events: p.events, comments: p.comments, branch: head,
		title: p.title, body: p.body})
	for _, sha := range []string{p.base, head} {
		if sha == "" {
			continue
		}
		archive := p.gitRaw(p.tmp, "--git-dir", p.remote, "archive", "--format=tar", "--prefix=repo-"+sha[:7]+"/", sha)
		fake.serve("GET "+ghPath+"/tarball/"+sha, []byte(gzipped(p.t, []byte(archive))), 200)
	}
	fake.serve("GET "+pullsRoute, arr(), 200)
	fake.serve("POST "+ghPath+"/pulls", p.pull(), 201)
	fake.serve("POST "+ghPath+"/statuses/*", obj("id", 1, "state", "success", "context", "factory/check",
		"description", "d", "target_url", nil, "creator", botDoc()), 201)
	return fake
}

// start runs `guard` and `fetch`: the run is ready for the agent.
func (p *publishBox) start(runID string) any {
	p.t.Helper()
	p.serve()
	must(p.t, os.RemoveAll(p.work))
	for _, d := range []string{"in", "out"} {
		must(p.t, os.MkdirAll(filepath.Join(p.work, d), 0o755))
	}
	p.exit(p.guard("GITHUB_RUN_ID", runID), 0)
	p.serve()
	p.exit(p.exec(runOpts{env: map[string]string{"FACTORY_TRACKER_TOKEN": trackerToken}},
		"--repo", p.repo, "fetch", "--workdir", p.work), 0)
	p.runID = runID
	return p.get("in/guard.json")
}

var intentHarnessDoc = obj("version", 1, "calls", arr(callDoc()), "tools", arr(), "mode", "read_only")

var readyDoc = obj("version", 1, "kind", "assess", "verdict", "ready", "reasons", arr())

// agent writes what the agent job would write.
func (p *publishBox) agent(result any, patch string) {
	p.t.Helper()
	phase := dig(p.get("in/guard.json"), "phase").(string)
	harness := any(intentHarnessDoc)
	if phase != "intent" {
		set := "plan"
		if phase == "build" {
			set = "build"
		}
		harness = obj("version", 1, "calls", arr(callDoc()), "tools", tools[set])
	}
	p.put("out/result.json", result)
	p.put("out/harness.json", harness)
	p.put("out/patch", patch)
}

func (p *publishBox) publish(env ...string) result {
	p.t.Helper()
	p.serve()
	p.seenBefore = len(p.fake.requests())
	all := map[string]string{"FACTORY_TRACKER_TOKEN": trackerToken, "FACTORY_GIT_TOKEN": gitToken,
		"GITHUB_REF_NAME": "main", "GITHUB_RUN_ID": p.runID, "PATH": p.bin + ":/usr/bin:/bin"}
	for i := 0; i < len(env); i += 2 {
		all[env[i]] = env[i+1]
	}
	return p.exec(runOpts{env: all}, "--repo", p.repo, "publish", "--workdir", p.work)
}

// writesNow are the tracker and host writes of the last publish, in order.
func (p *publishBox) writesNow() []string {
	p.t.Helper()
	out := []string{}
	for _, r := range p.fake.requests()[p.seenBefore:] {
		method, path, _ := strings.Cut(r.route, " ")
		if method != "POST" && method != "DELETE" || path == "/graphql" {
			continue
		}
		switch {
		case strings.Contains(path, "/statuses/"):
			out = append(out, "status")
		case method == "DELETE":
			out = append(out, "-"+lastSegment(p.t, path))
		case strings.HasSuffix(path, "/labels"):
			out = append(out, "+"+addedLabels(p.t, r.body)[0].(string))
		case strings.HasSuffix(path, "/comments"):
			body := dig(parseJSON(p.t, string(r.body)), "body").(string)
			kind := body[strings.LastIndex(body, "kind=")+len("kind="):]
			out = append(out, "comment "+strings.Fields(kind)[0])
		default:
			out = append(out, path[strings.LastIndex(path, "/")+1:])
		}
	}
	return out
}

// marker is the fields of the last marker of a kind.
func (p *publishBox) marker(kind string) map[string]string {
	p.t.Helper()
	p.absorb()
	body := ""
	for _, c := range p.comments {
		if strings.Contains(c.body, " kind="+kind+" ") {
			body = c.body
		}
	}
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	out := map[string]string{}
	for _, part := range strings.Fields(lines[len(lines)-1])[2:] {
		name, value, _ := strings.Cut(part, "=")
		out[name] = value
	}
	return out
}

// files are the names a commit changes.
func (p *publishBox) files(sha string) []string {
	p.t.Helper()
	return strings.Fields(p.git(p.tmp, "--git-dir", p.remote, "diff-tree", "-r", "--name-only", "--no-commit-id", sha))
}

func (p *publishBox) log(sha, form string) string {
	p.t.Helper()
	return p.git(p.tmp, "--git-dir", p.remote, "log", "-1", "--format="+form, sha)
}

func (p *publishBox) bodies() []string {
	p.t.Helper()
	p.absorb()
	var out []string
	for _, c := range p.comments {
		out = append(out, c.body)
	}
	return out
}

// fromEnd is the n-th comment from the end; 1 is the last.
func (p *publishBox) fromEnd(n int) string {
	p.t.Helper()
	all := p.bodies()
	return all[len(all)-n]
}

func (p *publishBox) intentRun() {
	p.t.Helper()
	p.start("77")
	p.agent(readyDoc, "")
	p.exit(p.publish(), 0)
}

// --- the tests ----------------------------------------------------------------

func TestPublishATicketGoesFromIntentToPullRequest(t *testing.T) {
	p := newPublishBox(t)
	// Intent: the section is copied word for word, Gate 2 passes by itself.
	run := p.start("77")
	p.agent(readyDoc, "")
	r := p.exit(p.publish(), 0)
	sha := p.head()
	contains(t, r.err, "factory publish: pushed "+sha+" to factory/7\n")
	equal(t, p.writesNow(), []string{"comment assess", "comment intent", "-factory:intent", "+factory:spec"})
	equal(t, p.files(sha), []string{change7 + "/intent.md"})
	same(t, p.log(sha, "%P|%an <%ae>|%s"),
		p.base+"|atra factory <factory@users.noreply.github.com>|factory: intent for ticket 7")
	same(t, p.log(sha, "%b"), "Copied from the ticket. Run "+dig(run, "run").(string)+", run key "+
		dig(run, "runkey").(string)+".")
	marker := p.marker("intent")
	equal(t, []string{marker["commit"], marker["base"], marker["source"], marker["assumes"]},
		[]string{sha, p.base, "ticket", "-"})
	contains(t, p.fromEnd(2),
		"[AI] Intent check passed: the Intent section is complete.\n\nFACTORY v1 kind=assess")

	// Spec.
	run = p.start("78")
	equal(t, dig(run, "phase"), "spec")
	spec := []file{{change7 + "/.openspec.yaml", "schema: spec-driven\n"},
		{change7 + "/proposal.md", "# Proposal\n\nSave.\n"}}
	p.agent(obj("version", 1, "kind", "spec", "change", "7", "assumptions", arr(obj("id", "A1", "text", "One."))),
		adds(t, spec...))
	p.exit(p.publish(), 0)
	parent := sha
	sha = p.head()
	same(t, p.log(sha, "%P"), parent)
	equal(t, slices.Sorted(slices.Values(p.files(sha))), []string{spec[0].name, spec[1].name})
	equal(t, p.writesNow(), []string{"comment spec", "-factory:spec", "+factory:spec-review"})
	review := regexp.MustCompile(`^\[AI\] Spec written\. Please review it\.\n\nAssumptions:\n- A1: One\.` +
		`\n\nFACTORY v1 kind=spec key=7 phase=spec run=78-1 [^\n]*assumes=A1 source=drafted\n$`)
	if !review.MatchString(p.fromEnd(1)) {
		t.Errorf("%q", p.fromEnd(1))
	}

	// Plan.
	p.person(1001, "plan")
	run = p.start("79")
	equal(t, dig(run, "phase"), "plan")
	p.agent(obj("version", 1, "kind", "plan", "change", "7"),
		adds(t, file{change7 + "/tasks.md", "- [ ] Save the search\n"}))
	p.exit(p.publish(), 0)
	parent, sha = sha, p.head()
	same(t, p.log(sha, "%P"), parent)
	equal(t, p.files(sha), []string{change7 + "/tasks.md"})
	equal(t, p.writesNow(), []string{"comment plan", "-factory:plan", "+factory:plan-review"})

	// Build: the pull request and the status.
	p.person(1002, "build")
	run = p.start("80")
	equal(t, dig(run, "phase"), "build")
	p.agent(obj("version", 1, "kind", "build"), adds(t, file{"src/search.py", "SAVED = []\n"}))
	p.exit(p.publish(), 0)
	parent, sha = sha, p.head()
	same(t, p.log(sha, "%P"), parent)
	equal(t, p.files(sha), []string{"src/search.py"})
	equal(t, p.writesNow(),
		[]string{"pulls", "status", "comment build", "-factory:build", "+factory:code-review"})
	sent := map[string]any{}
	for _, q := range p.fake.requests() {
		if strings.HasPrefix(q.route, "POST ") && len(q.body) > 0 {
			sent[q.route] = parseJSON(t, string(q.body))
		}
	}
	equal(t, sent["POST "+ghPath+"/pulls"], obj("title", "factory: "+guardTitle, "head", "factory/7", "base", "main",
		"draft", false, "maintainer_can_modify", false, "body", "Built by the factory for ticket #7. Review the "+
			"intent, spec, plan and code here. The factory never merges."))
	equal(t, sent["POST "+ghPath+"/statuses/"+sha], obj("state", "success", "context", "factory/check",
		"description", "factory checks and tests passed"))
	marker = p.marker("build")
	equal(t, []string{marker["commit"], marker["plan"], marker["pr"]}, []string{sha, parent, "12"})
	equal(t, authorizations(p.fake), []string{"Bearer " + gitToken, "Bearer " + trackerToken})
}

func TestPublishQuestionsWaitAndPushNothing(t *testing.T) {
	p := newPublishBox(t)
	p.intentRun()
	head := p.head()
	p.start("78")
	p.agent(obj("version", 1, "kind", "questions", "questions", arr(obj("id", "Q1", "text", "Which one?",
		"suggested", "The first.", "blocks", "spec")),
		"assumptions", arr(obj("id", "A1", "text", "Only people search."))), "")
	p.exit(p.publish(), 0)
	same(t, p.head(), head)
	equal(t, p.writesNow(), []string{"comment questions", "-factory:spec", "+factory:spec-waiting"})
	contains(t, p.fromEnd(1),
		"\n\n- Q1: Which one? Suggested: The first.\nAssumptions:\n- A1: Only people search.\n\n")
	marker := p.marker("questions")
	equal(t, []string{marker["round"], marker["asks"], marker["assumes"]}, []string{"1", "Q1", "A1"})
}

func TestPublishNotReadyWaits(t *testing.T) {
	p := newPublishBox(t)
	p.start("77")
	p.agent(obj("version", 1, "kind", "assess", "verdict", "not_ready", "reasons", arr("No goal."),
		"reason_ids", arr("model_not_ready")), "")
	p.exit(p.publish(), 0)
	equal(t, p.writesNow(), []string{"comment assess", "-factory:intent", "+factory:intent-waiting"})
	contains(t, p.fromEnd(1), "\n\n- No goal.\n\nFACTORY v1 kind=assess ")
	same(t, p.marker("assess")["reasons"], "model_not_ready")
	same(t, p.head(), "")
}

func TestPublishReadyWithABadSectionIsRefused(t *testing.T) {
	p := newPublishBox(t)
	p.body = "No intent here.\n"
	p.start("77")
	p.agent(readyDoc, "")
	r := p.exit(p.publish(), 3)
	contains(t, r.err, "ready verdict, but the intent section fails: no_intent_section")
	equal(t, p.writesNow(), []string{})
	same(t, p.head(), "")
}

func TestPublishTicketEditedDuringTheRunStops(t *testing.T) {
	p := newPublishBox(t)
	p.start("77")
	p.agent(readyDoc, "")
	p.body = guardBody + "More.\n"
	r := p.exit(p.publish(), 2)
	contains(t, r.err, "factory publish: re-verification failed: ")
	equal(t, p.writesNow(), []string{"+factory:stopped", "comment stop", "-factory:intent"})
	first, _, _ := strings.Cut(p.fromEnd(1), "\n")
	same(t, first, "[AI] Stopped (ticket_changed). A person must look at this ticket.")
	same(t, p.head(), "")
}

// The ticket changes after the first re-check: the one right before the push
// must see it (6.7).
func TestPublishATicketEditedRightBeforeThePushStops(t *testing.T) {
	p := newPublishBox(t)
	p.start("77")
	p.agent(readyDoc, "")
	p.body = guardBody + "More.\n"
	edited := p.serve().table["graphql issue"]
	p.body = guardBody
	p.fake.afterNext("graphql issue", edited)
	r := p.exit(p.publish(), 2)
	contains(t, r.err, "factory publish: re-verification failed: ")
	equal(t, p.writesNow(), []string{"+factory:stopped", "comment stop", "-factory:intent"})
	same(t, p.head(), "")
}

func TestPublishAStopInTheLabelHistoryStops(t *testing.T) { // ADR-0041
	p := newPublishBox(t)
	p.start("77")
	p.agent(readyDoc, "")
	p.events = append(p.events, event{p.tick(), personDoc(1001), "+", "stopped"})
	// Only a person's removal resets.
	p.events = append(p.events, event{p.tick(), botDoc(), "-", "stopped"})
	r := p.exit(p.publish(), 2)
	contains(t, r.err, "the stopped label was added after the last reset")
	same(t, p.head(), "")
}

func TestPublishADisabledFactoryWritesNothing(t *testing.T) {
	p := newPublishBox(t)
	p.start("77")
	p.agent(readyDoc, "")
	p.project(set(sliceConfig(t), false, "enabled"))
	r := p.exit(p.publish(), 2)
	contains(t, r.err, "kill_switch: enabled is false")
	equal(t, p.writesNow(), []string{})
}

func TestPublishTheChecksRunAgainWithTheOwnSecrets(t *testing.T) {
	p := newPublishBox(t)
	p.intentRun()
	head := p.head()
	p.start("78")
	p.agent(obj("version", 1, "kind", "spec", "change", "7"),
		adds(t, file{change7 + "/proposal.md", "token " + gitToken + "\n"}, file{"src/x.py", "x\n"}))
	r := p.exit(p.publish(), 3)
	contains(t, r.err, "factory publish: check failed: secret_scan: ")
	contains(t, r.err, "factory publish: check failed: spec_plan_scope: src/x.py: ")
	contains(t, r.err, "check(s) failed at publish")
	lacks(t, r.err, gitToken)
	equal(t, p.writesNow(), []string{})
	same(t, p.head(), head)
}

// --- ADR-0049: the commit holds what the parsed patch says ---------------------

// buildRun takes a ticket up to the build run. The build may change `app.py`.
func (p *publishBox) buildRun(tasks string) string {
	p.t.Helper()
	if tasks == "" {
		tasks = "- [ ] Save\n"
	}
	p.project(set(sliceConfig(p.t), arr(`^app\.py$`, "^src/"), "build_paths"))
	p.intentRun()
	p.start("78")
	p.agent(obj("version", 1, "kind", "spec", "change", "7"), adds(p.t,
		file{change7 + "/.openspec.yaml", "schema: spec-driven\n"}, file{change7 + "/proposal.md", "# P\n"}))
	p.exit(p.publish(), 0)
	p.person(1001, "plan")
	p.start("79")
	p.agent(obj("version", 1, "kind", "plan", "change", "7"), adds(p.t, file{change7 + "/tasks.md", tasks}))
	p.exit(p.publish(), 0)
	p.person(1002, "build")
	equal(p.t, dig(p.start("80"), "phase"), "build")
	return p.head()
}

var buildResult = obj("version", 1, "kind", "build")

// nothingWritten: publish wrote nothing and left the branch alone.
func (p *publishBox) nothingWritten(head string) {
	p.t.Helper()
	equal(p.t, p.writesNow(), []string{})
	same(p.t, p.head(), head)
}

func (p *publishBox) assertCommitRefused(patch string) {
	p.t.Helper()
	head := p.buildRun("")
	p.agent(buildResult, patch)
	p.exit(p.factory("--repo", p.repo, "check", "--workdir", p.work), 0)
	r := p.exit(p.publish(), 3)
	contains(p.t, r.err, "factory: the commit does not match the patch: app.py\n")
	p.nothingWritten(head)
}

func appPatch(header, new string) string {
	return "diff --git a/app.py b/app.py\n" + header + "--- a/app.py\n+++ b/app.py\n@@ -1 +1 @@\n" +
		"-print('hi')\n+" + new + "\n"
}

var (
	ones = strings.Repeat("1", 40)
	twos = strings.Repeat("2", 40)
)

func tasksPatch(hunk string) string {
	tasks := change7 + "/tasks.md"
	return "diff --git a/" + tasks + " b/" + tasks + "\nindex " + ones + ".." + twos + " 100644\n--- a/" + tasks +
		"\n+++ b/" + tasks + "\n" + hunk
}

func TestPublishACheckedOffTaskIsPublished(t *testing.T) {
	// Publish reads the file as Git writes it, as check does (ADR-0052).
	p := newPublishBox(t)
	p.buildRun("")
	p.agent(buildResult, tasksPatch("@@ -1 +1 @@\n-- [ ] Save\n+- [x] Save\n"))
	p.exit(p.publish(), 0)
}

func TestPublishTheRulesJudgeTheCommitNotAConvertedCopy(t *testing.T) {
	// `text=auto` turns CRLF into LF in the check's export. The commit keeps the
	// CR, so Git applies the hunk elsewhere and joins two tasks (ADR-0051,
	// ADR-0052).
	p := newPublishBox(t)
	p.mainWith(file{".gitattributes", "* text=auto\n"})
	head := p.buildRun("- [ ] run\n- [ ] commit\n- [ ] review\n- [ ] run\r\n- [ ] commit")
	p.agent(buildResult, tasksPatch("@@ -4,2 +4,2 @@\n-- [ ] run\n+- [x] run\n - [ ] commit\n"+noEOL+"\n"))
	r := p.exit(p.publish(), 3)
	contains(t, r.err, "check failed: patch_validation: "+change7+"/tasks.md: 4 lines after the patch, not 5")
	p.nothingWritten(head)
}

// mainWith adds a commit with these files to main, before the first run.
func (p *publishBox) mainWith(files ...file) {
	p.t.Helper()
	source := filepath.Join(p.tmp, "source")
	p.git(source, "checkout", "-q", "-B", "more", p.base)
	for _, f := range files {
		writeFile(p.t, filepath.Join(source, f.name), f.text)
	}
	p.base = p.commit(source, "more")
	p.git(source, "push", "-q", "-f", p.remote, p.base+":refs/heads/main")
}

func TestPublishAFolderAndAFileMaySwap(t *testing.T) {
	// `cat-file` names a folder as a tree: that is no file, not lines to count.
	p := newPublishBox(t)
	p.mainWith(file{"src/d/x", "a\n"}, file{"src/f", "a\n"})
	p.buildRun("")
	added := func(path string) string {
		return "diff --git a/" + path + " b/" + path + "\nnew file mode 100644\n--- /dev/null\n+++ b/" + path +
			"\n@@ -0,0 +1 @@\n+b\n"
	}
	gone := func(path string) string {
		return "diff --git a/" + path + " b/" + path + "\ndeleted file mode 100644\n--- a/" + path +
			"\n+++ /dev/null\n@@ -1 +0,0 @@\n-a\n"
	}
	p.agent(buildResult, added("src/d")+gone("src/d/x")+gone("src/f")+added("src/f/x"))
	p.exit(p.publish(), 0)
}

func TestPublishAClaimedExecutableModeIsRefused(t *testing.T) {
	// The check sees 100755 to 100755. Git adds the executable bit to a 100644
	// file.
	newPublishBox(t).assertCommitRefused(appPatch("old mode 100755\nnew mode 100755\n", "print(2)"))
}

func TestPublishAPatchThatChangesNothingIsRefused(t *testing.T) {
	newPublishBox(t).assertCommitRefused(appPatch("index "+ones+".."+ones+" 100644\n", "print('hi')"))
}

func TestPublishAQuoteInAHeaderPathIsNotPushed(t *testing.T) {
	// Without hunks Git takes the shorter name after the quote. The parser
	// refuses it (ADR-0050).
	p := newPublishBox(t)
	head := p.buildRun("")
	p.agent(buildResult, "diff --git a/src/t \"b/src/t\" b/src/t \"b/src/t\"\nnew file mode 100644\n")
	r := p.exit(p.publish(), 3)
	contains(t, r.err, "quoted path in ")
	p.nothingWritten(head)
}

func TestPublishAnEmptyBuildIsRefused(t *testing.T) {
	p := newPublishBox(t)
	head := p.buildRun("")
	p.agent(buildResult, "")
	r := p.exit(p.publish(), 3)
	contains(t, r.err, "factory publish: check failed: build_scope: a build result needs a patch")
	p.nothingWritten(head)
}

func TestPublishABuildThatEditsAndDeletesIsPublished(t *testing.T) {
	p := newPublishBox(t)
	p.buildRun("")
	p.agent(buildResult, makePatch(t, func(root string) {
		must(t, os.Remove(filepath.Join(root, "app.py")))
		writeFile(t, filepath.Join(root, "src", "a b.py"), "")
		writeFile(t, filepath.Join(root, "src", "new.py"), "x\n")
	}, []file{{"app.py", "print('hi')\n"}}))
	p.exit(p.publish(), 0)
}

// Someone pushes to the branch after the guard ran.
func TestPublishAMovedBranchIsNotOverwritten(t *testing.T) {
	p := newPublishBox(t)
	p.intentRun()
	p.start("78")
	p.agent(obj("version", 1, "kind", "spec", "change", "7", "assumptions", arr()),
		adds(t, file{change7 + "/proposal.md", "# Proposal\n\nSave.\n"}))
	p.git(p.tmp, "--git-dir", p.remote, "update-ref", "refs/heads/factory/7", p.base)
	r := p.publish()
	if r.code == 0 {
		t.Fatal(r.err)
	}
	same(t, p.head(), p.base)
	lacks(t, strings.Join(p.writesNow(), "|"), "comment spec")
}

func TestPublishTheIntentRunPassesTheChecksOfItsPhase(t *testing.T) {
	p := newPublishBox(t)
	p.start("77")
	// A ready verdict needs a model call.
	p.agent(readyDoc, "")
	p.put("out/harness.json", obj("version", 1, "calls", arr(), "tools", arr(), "mode", "read_only"))
	p.exit(p.publish(), 3)
	// An intent run has no code, so it has no patch.
	p.agent(readyDoc, adds(t, file{"x", "x\n"}))
	p.exit(p.publish(), 3)
	same(t, p.head(), "")
}

func TestPublishMissingOutputs(t *testing.T) {
	p := newPublishBox(t)
	p.start("77")
	p.agent(readyDoc, "")
	must(t, os.Remove(filepath.Join(p.work, "out", "patch")))
	r := p.exit(p.publish(), 3)
	contains(t, r.err, "out/patch is missing")
	p.put("out/result.json", "{}")
	p.exit(p.publish(), 3)
	must(t, os.Remove(filepath.Join(p.work, "out", "result.json")))
	r = p.exit(p.publish(), 1)
	contains(t, r.err, "out/result.json: ")
	equal(t, p.writesNow(), []string{})
}

func TestPublishGatesOfTheCommand(t *testing.T) {
	p := newPublishBox(t)
	p.start("77")
	p.agent(readyDoc, "")
	r := p.exit(p.publish("FACTORY_MODEL_TOKEN", "x"), 1)
	contains(t, r.err, "FACTORY_MODEL_TOKEN must not be present in the publish job")
	p.exit(p.publish("FACTORY_GIT_TOKEN", ""), 1)
	must(t, os.Remove(filepath.Join(p.repo, ".factory", "assessment.md")))
	p.exit(p.publish(), 7)
}
