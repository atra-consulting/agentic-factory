package blackbox

// `factory publish --failure`, the exit table of 11.4.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const failRunkey = "0123456789abcdef"

var otherRunkey = strings.Repeat("f", 16)

// runMarker is a comment with a marker of the build run.
func runMarker(kind, run, runkey string, user *strictjson.Object) comment {
	more := map[string]string{"start": "attempt=1 expires=1800000000", "stop": "reason=crash",
		"build": "commit=" + strings.Repeat("a", 40) + " plan=" + strings.Repeat("b", 40)}[kind]
	return comment{user: user, body: "[AI] x\n\nFACTORY v1 kind=" + kind + " key=7 phase=build run=" + run +
		" runkey=" + runkey + " " + more + "\n"}
}

func botMarker(kind, run string) comment { return runMarker(kind, run, failRunkey, botDoc()) }

type failureRun struct {
	exits    string
	comments []comment
	state    string         // "": build
	routes   map[string]int // routes that fail with this status
	env      map[string]string
}

func (g *guardBox) failure(x failureRun) result {
	g.t.Helper()
	if g.fake != nil {
		g.fake.forget()
	}
	if x.state == "" {
		x.state = "build"
	}
	var comments []comment
	for i, c := range x.comments {
		c.minute = i + 1
		comments = append(comments, c)
	}
	fake := g.ticket(ticketDoc{labels: []string{x.state}, comments: comments})
	// The failure job reads comments and the labels, nothing else.
	for route, status := range x.routes {
		fake.serve(route, obj("message", "no"), status)
	}
	env := map[string]string{"FACTORY_KEY": "7", "FACTORY_TRACKER_TOKEN": trackerToken, "FACTORY_EXITS": x.exits,
		"FACTORY_RUNKEY": failRunkey, "FACTORY_PHASE": "build", "FACTORY_RUN": "9-1", "GITHUB_RUN_ID": "9",
		"GITHUB_RUN_ATTEMPT": "1"}
	for k, v := range x.env {
		env[k] = v
	}
	return g.exec(runOpts{env: env}, "--repo", g.repo, "publish", "--failure")
}

// done are the writes of the last run.
func (g *guardBox) done() []string {
	out := []string{}
	if g.fake == nil {
		return out
	}
	for _, r := range g.fake.requests() {
		method, path, _ := strings.Cut(r.route, " ")
		switch {
		case method == "DELETE":
			out = append(out, "-"+lastSegment(g.t, path))
		case method == "POST" && strings.HasSuffix(path, "/labels"):
			out = append(out, "+"+addedLabels(g.t, r.body)[0].(string))
		case method == "POST" && strings.HasSuffix(path, "/comments"):
			out = append(out, "comment")
		}
	}
	return out
}

func stopComment(reason string) string {
	return "[AI] Stopped (" + reason + "). A person must look at this ticket.\n\n" +
		"FACTORY v1 kind=stop key=7 phase=build run=9-1 runkey=" + failRunkey + " reason=" + reason + "\n"
}

func TestFailureExitTable(t *testing.T) {
	g := newGuardBox(t)
	for _, x := range []struct {
		code   int
		reason string
	}{{3, "check_failed"}, {4, "config_invalid"}, {5, "transport_error"}, {1, "crash"}, {9, "crash"}, {6, "crash"}} {
		phase, want := "build", x.reason
		if x.code == 6 { // a test failure outside build is terminal
			phase, want = "spec", "test_failed"
		}
		r := g.exit(g.failure(failureRun{exits: "guard=0,fetch=0,agent=" + itoa(x.code) + ",check=-,test=-,publish=-",
			env: map[string]string{"FACTORY_PHASE": phase}}), 0)
		contains(t, r.err, "posted stop ("+want+"), moved to stopped")
		contains(t, strings.Join(g.done(), " "), "+"+stateLabel(t, "stopped"))
		contains(t, g.posted()[0], " reason="+want+"\n")
	}
}

func TestFailureATerminalStopAddsTheLabelFirst(t *testing.T) {
	g := newGuardBox(t)
	g.failure(failureRun{exits: "guard=0,check=3"})
	equal(t, g.done()[:2], []string{"+" + stateLabel(t, "stopped"), "comment"})
	equal(t, g.posted(), []string{stopComment("check_failed")})
}

func TestFailureItMovesFromAnyState(t *testing.T) { // ADR-0041
	g := newGuardBox(t)
	g.exit(g.failure(failureRun{exits: "guard=0,check=3", state: "intent"}), 0)
	equal(t, g.done()[:2], []string{"+" + stateLabel(t, "stopped"), "comment"})
}

func TestFailureTestsFailedGoToBuildFailed(t *testing.T) {
	g := newGuardBox(t)
	r := g.exit(g.failure(failureRun{exits: "guard=0,fetch=0,agent=0,check=0,test=6,publish=-"}), 0)
	equal(t, g.done(), []string{"comment", "-" + stateLabel(t, "build"), "+" + stateLabel(t, "build_failed")})
	contains(t, r.err, "exit 6: posted stop (test_failed), moved to build_failed")
}

func TestFailureBuildFailedLeavesAStoppedTicketAlone(t *testing.T) {
	g := newGuardBox(t)
	r := g.exit(g.failure(failureRun{exits: "guard=0,test=6", state: "stopped"}), 0)
	equal(t, g.done(), []string{"comment"})
	contains(t, r.err, "stop posted, but the move to build_failed was refused")
}

func TestFailureAnUnfinishedJobIsACrash(t *testing.T) {
	g := newGuardBox(t)
	g.failure(failureRun{exits: "guard=0,fetch=0,agent=,check=-"})
	equal(t, g.posted(), []string{stopComment("crash")})
}

func TestFailureNoFailedCodeWithARunKeyIsACrash(t *testing.T) { // ADR-0047
	g := newGuardBox(t)
	for _, exits := range []string{"guard=0,fetch=0", "", "guard=-"} {
		g.failure(failureRun{exits: exits})
		equal(t, g.posted(), []string{stopComment("crash")})
	}
}

func TestFailureSilentCases(t *testing.T) {
	g := newGuardBox(t)
	noKey := map[string]string{"FACTORY_RUNKEY": ""}
	for _, x := range []struct {
		exits string
		env   map[string]string
	}{{"guard=2", nil}, {"guard=0,publish=2", nil}, {"guard=7", nil}, {"guard=10", nil}, {"guard=0,fetch=10", nil},
		{"guard=3", noKey}, {"", noKey}} {
		r := g.exit(g.failure(failureRun{exits: x.exits, env: x.env}), 0)
		equal(t, g.done(), []string{})
		want := "nothing to post"
		if x.env != nil && x.exits != "" {
			want = "nothing posted"
		}
		contains(t, r.err, want)
	}
}

func TestFailureKillSwitch(t *testing.T) {
	g := newGuardBox(t)
	g.project(set(sliceConfig(t), false, "enabled"))
	r := g.exit(g.failure(failureRun{exits: "guard=0,check=3"}), 0)
	contains(t, r.err, "kill switch")
	equal(t, g.done(), []string{})
}

func TestFailureAResultOfThisRunIsEnough(t *testing.T) { // ADR-0042
	g := newGuardBox(t)
	// The last one comes from a repeated job of the same run.
	for _, result := range [][2]string{{"stop", "9-1"}, {"build", "9-1"}, {"build", "9-2"}} {
		r := g.exit(g.failure(failureRun{exits: "guard=0,check=3",
			comments: []comment{botMarker("start", "9-1"), botMarker(result[0], result[1])}}), 0)
		equal(t, g.done(), []string{})
		contains(t, r.err, "already has a "+result[0]+" marker; nothing posted")
	}
}

func TestFailureOtherMarkersDoNotHideACrash(t *testing.T) { // ADR-0042
	for name, comments := range map[string][]comment{
		"an older stop":   {botMarker("start", "8-1"), botMarker("stop", "8-1"), botMarker("start", "9-1")},
		"no own start":    {botMarker("stop", "9-1")},
		"another run key": {botMarker("start", "9-1"), runMarker("stop", "9-1", otherRunkey, botDoc())},
		"a person":        {botMarker("start", "9-1"), runMarker("stop", "9-1", failRunkey, personDoc(1001))},
		"a second own start": {botMarker("start", "9-1"), botMarker("stop", "9-1"),
			botMarker("start", "9-1")},
		"a broken marker":            {botMarker("start", "9-1"), {user: botDoc(), body: "FACTORY v1 kind=stop nonsense\n"}},
		"an edited start":            {edited(botMarker("start", "9-1")), botMarker("stop", "9-1")},
		"an edited result":           {botMarker("start", "9-1"), edited(botMarker("stop", "9-1"))},
		"a start by a person":        {runMarker("start", "9-1", failRunkey, personDoc(1001)), botMarker("stop", "9-1")},
		"another run's start":        {botMarker("start", "99-1"), botMarker("stop", "9-1")},
		"a start of another run key": {runMarker("start", "9-1", otherRunkey, botDoc()), botMarker("stop", "9-1")},
	} {
		t.Run(name, func(t *testing.T) {
			g := newGuardBox(t)
			g.failure(failureRun{exits: "guard=0,check=3", comments: comments})
			equal(t, g.posted(), []string{stopComment("check_failed")})
		})
	}
}

func edited(c comment) comment { c.edited = true; return c }

// Without a well-formed run value of this attempt, no start is the run's own.
func TestFailureABadRunValueCountsNoResult(t *testing.T) {
	for _, x := range []struct{ start, run string }{{"x", "x"}, {"9-1", ""}, {"9-1", "9-2"}} {
		g := newGuardBox(t)
		g.failure(failureRun{exits: "guard=0,check=3",
			comments: []comment{botMarker("start", x.start), botMarker("stop", "9-1")},
			env:      map[string]string{"FACTORY_RUN": x.run}})
		equal(t, g.posted(), []string{stopComment("check_failed")})
	}
}

func TestFailureAFailedLabelAddStillPostsTheStop(t *testing.T) {
	g := newGuardBox(t)
	g.exit(g.failure(failureRun{exits: "guard=0,check=3",
		routes: map[string]int{"POST " + ghPath + "/issues/7/labels": 403}}), 5)
	contains(t, strings.Join(g.done(), " "), "comment")
	contains(t, strings.Join(g.done(), " "), "-factory:build")
}

func TestFailureBadInputs(t *testing.T) {
	g := newGuardBox(t)
	for _, x := range []struct {
		env  map[string]string
		text string
	}{
		{map[string]string{"FACTORY_EXITS": "guard=x"}, "FACTORY_EXITS: bad entry 'guard=x'"},
		{map[string]string{"FACTORY_EXITS": "guard=0,guard=1"}, "FACTORY_EXITS: bad entry"},
		{map[string]string{"FACTORY_EXITS": "deploy=1"}, "FACTORY_EXITS: bad entry"},
		{map[string]string{"FACTORY_EXITS": "guard=1234"}, "FACTORY_EXITS: bad entry"},
		{map[string]string{"FACTORY_EXITS": "check=3", "FACTORY_RUNKEY": "zz"}, "malformed"},
		{map[string]string{"FACTORY_EXITS": "check=3", "FACTORY_PHASE": "deploy"}, "malformed"},
	} {
		r := g.exit(g.failure(failureRun{env: x.env}), 1)
		contains(t, r.err, x.text)
		equal(t, g.done(), []string{})
	}
	g.exit(g.failure(failureRun{exits: "check=3", env: map[string]string{"FACTORY_KEY": "x"}}), 2)
	r := g.exit(g.failure(failureRun{exits: "check=3", env: map[string]string{"FACTORY_GIT_TOKEN": "x"}}), 1)
	contains(t, r.err, "FACTORY_GIT_TOKEN must not be present in the failure job")
	must(t, os.Remove(filepath.Join(g.repo, ".factory", "assessment.md")))
	g.exit(g.failure(failureRun{exits: "check=3"}), 7)
}
