package blackbox

// YouTrack end to end (7.7): the program against a fake YouTrack, a fake GitHub
// as the code host and a local Git remote. Gate 1, the intent copy, then Gate 2
// passing by itself.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const (
	ytToken  = "yt-token-0123456789"
	ytBotID  = "1-9"
	ytPath   = "/api/issues/AH-12"
	ytIntent = "Let ops see the service health, so the load balancer can route around failures."
	ytBody   = "Health check.\n\n## Intent\n\n" + ytIntent
)

var (
	ytUser    = obj("id", "1-2", "login", "alice", "ringId", "r", "$type", "User")
	ytBotUser = obj("id", ytBotID, "login", "factory-bot", "ringId", "b", "$type", "User")
)

// fakeYouTrack holds one issue, AH-12. Writes come from the token's user, the bot.
type fakeYouTrack struct {
	t        *testing.T
	url      string
	mu       sync.Mutex
	stamp    int64
	value    string
	comments []any
	changes  []any
	calls    int
}

func newFakeYouTrack(t *testing.T) *fakeYouTrack {
	y := &fakeYouTrack{t: t}
	server := httptest.NewServer(http.HandlerFunc(y.handle))
	t.Cleanup(server.Close)
	y.url = server.URL
	return y
}

func (y *fakeYouTrack) now() int64 {
	y.stamp = max(y.stamp+1, time.Now().UnixMilli())
	return y.stamp
}

func (y *fakeYouTrack) move(value string, who *strictjson.Object) {
	y.mu.Lock()
	defer y.mu.Unlock()
	y.change(value, who)
}

func (y *fakeYouTrack) change(value string, who *strictjson.Object) {
	removed, added := arr(), arr()
	if y.value != "" {
		removed = arr(obj("name", y.value))
	}
	if value != "" {
		added = arr(obj("name", value))
	}
	y.changes = append(y.changes, obj("id", "a"+strconv.Itoa(len(y.changes)), "timestamp", y.now(),
		"author", who, "field", obj("presentation", "Factory"), "removed", removed, "added", added))
	y.value = value
}

func (y *fakeYouTrack) handle(w http.ResponseWriter, r *http.Request) {
	y.mu.Lock()
	defer y.mu.Unlock()
	y.calls++
	if got := r.Header.Get("Authorization"); got != "Bearer "+ytToken {
		y.t.Errorf("authorization %q", got)
	}
	var sent any
	if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
		sent = parseJSON(y.t, string(raw))
	}
	page := func(all []any) any {
		skip, _ := strconv.Atoi(r.URL.Query().Get("$skip"))
		return append(arr(), all[min(skip, len(all)):min(skip+100, len(all))]...)
	}
	var doc any
	switch r.Method + " " + r.URL.Path {
	case "GET " + ytPath:
		var value any
		if y.value != "" {
			value = obj("name", y.value)
		}
		doc = obj("id", "2-77", "idReadable", "AH-12", "summary", "Health", "description", ytBody, "created", 1,
			"updated", 2, "resolved", nil, "reporter", ytUser, "customFields",
			arr(obj("name", "Factory", "$type", "SingleEnumIssueCustomField", "value", value)))
	case "GET " + ytPath + "/activities":
		all := []any{}
		if r.URL.Query().Get("categories") == "CustomFieldCategory" {
			all = y.changes
		}
		doc = page(all)
	case "GET " + ytPath + "/comments":
		doc = page(y.comments)
	case "POST " + ytPath:
		value, _ := dig(sent, "customFields", 0, "value", "name").(string)
		y.change(value, ytBotUser)
		doc = obj("id", "2-77")
	case "POST " + ytPath + "/comments":
		made := obj("id", "4-"+strconv.Itoa(len(y.comments)+1), "text", dig(sent, "text"), "created", y.now(),
			"updated", nil, "deleted", false, "author", ytBotUser)
		y.comments = append(y.comments, made)
		doc = made
	default:
		y.t.Errorf("unexpected %s %s", r.Method, r.URL)
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, toJSON(y.t, doc))
}

func (y *fakeYouTrack) state() string {
	y.mu.Lock()
	defer y.mu.Unlock()
	return y.value
}

// markers are the last lines of the comments, oldest first.
func (y *fakeYouTrack) markers() []string {
	y.mu.Lock()
	defer y.mu.Unlock()
	var out []string
	for _, c := range y.comments {
		lines := strings.Split(strings.TrimRight(dig(c, "text").(string), "\n"), "\n")
		out = append(out, lines[len(lines)-1])
	}
	return out
}

func (y *fakeYouTrack) kinds() []string {
	var out []string
	for _, line := range y.markers() {
		out = append(out, strings.TrimPrefix(strings.Fields(line)[2], "kind="))
	}
	return out
}

type youTrackBox struct {
	*guardBox
	yt *fakeYouTrack
}

func newYouTrackBox(t *testing.T) *youTrackBox {
	t.Helper()
	b := &youTrackBox{newGuardBox(t), newFakeYouTrack(t)}
	b.git(b.tmp, "--git-dir", b.remote, "update-ref", "-d", "refs/heads/factory/7")
	cfg := sliceConfig(t)
	cfg.Set("tracker", obj("type", "youtrack", "site", "https://yt.example.test", "bot_account_id", ytBotID,
		"states", dig(cfg, "tracker", "states"), "gate1_actors", "users:1-2",
		"comment_authors", arr("gate1_actors", "intent_approvers"), "state_field", "Factory"))
	cfg.Set("key_pattern", "^AH-[0-9]+$")
	for _, gate := range []string{"intent_approvers", "spec_approvers", "plan_approvers"} {
		set(cfg, "users:1-2,1-3", "gates", gate)
	}
	b.project(cfg)
	return b
}

// host serves the code host's side: the default branch and the factory branch.
func (b *youTrackBox) host() {
	fake := b.fake
	if fake == nil {
		fake = b.github()
	}
	fake.serve("GET "+ghPath, obj("default_branch", "main"), 200)
	fake.serve("GET "+ghPath+"/pulls?per_page=100&head=example-org%3Afactory%2FAH-12&state=all&sort=created&direction=asc",
		arr(), 200)
	fake.serve("GET "+ghPath+"/git/ref/heads/main", gitRef("main", b.base), 200)
	head, shas := b.head(), []string{b.base}
	if head == "" {
		fake.serve("GET "+ghPath+"/git/ref/heads/factory/AH-12", obj("message", "Not Found"), 404)
	} else {
		fake.serve("GET "+ghPath+"/git/ref/heads/factory/AH-12", gitRef("factory/AH-12", head), 200)
		shas = append(shas, head)
	}
	for _, sha := range shas {
		archive := b.gitRaw(b.tmp, "--git-dir", b.remote, "archive", "--format=tar", "--prefix=repo-"+sha[:7]+"/", sha)
		fake.serve("GET "+ghPath+"/tarball/"+sha, []byte(gzipped(b.t, []byte(archive))), 200)
	}
}

func (b *youTrackBox) head() string {
	out := b.git(b.tmp, "--git-dir", b.remote, "for-each-ref", "--format=%(objectname)", "refs/heads/factory/AH-12")
	return out
}

func (b *youTrackBox) run(command string, env ...string) result {
	b.t.Helper()
	b.host()
	all := map[string]string{"FACTORY_KEY": "AH-12", "FACTORY_TRACKER_TOKEN": ytToken,
		"FACTORY_TEST_YOUTRACK": b.yt.url, "GITHUB_REF_NAME": "main", "GITHUB_RUN_ID": "77",
		"GITHUB_OUTPUT": filepath.Join(b.tmp, "gh-output"), "PATH": b.bin + ":/usr/bin:/bin"}
	if command != "fetch" {
		all["FACTORY_GIT_TOKEN"] = gitToken
	}
	for i := 0; i < len(env); i += 2 {
		all[env[i]] = env[i+1]
	}
	return b.exec(runOpts{env: all}, "--repo", b.repo, command, "--workdir", b.work)
}

func TestYouTrackFromGate1ToGate2(t *testing.T) {
	b := newYouTrackBox(t)
	b.yt.move("factory:intent", ytUser)
	b.exit(b.run("guard"), 0)
	equal(t, b.yt.kinds(), []string{"gate1", "start"})
	contains(t, b.yt.markers()[0], " key=AH-12 ")
	contains(t, b.yt.markers()[0], " actor=1-2 ")
	doc := b.get("in/guard.json")
	equal(t, arr(dig(doc, "phase"), dig(doc, "change")), arr("intent", "ah-12"))

	// fetch reads the ticket with the tracker token only.
	b.exit(b.run("fetch"), 0)
	ticket := b.get("in/ticket.json")
	equal(t, arr(dig(ticket, "key"), dig(ticket, "body")), arr("AH-12", ytBody))

	must(t, os.MkdirAll(filepath.Join(b.work, "out"), 0o755))
	b.put("out/patch", "")
	b.put("out/result.json", obj("version", 1, "kind", "assess", "verdict", "ready", "reasons", arr(),
		"reason_ids", arr()))
	b.put("out/harness.json", intentHarnessDoc)
	b.exit(b.run("publish"), 0)
	equal(t, b.yt.kinds(), []string{"gate1", "start", "assess", "intent"})
	same(t, b.yt.state(), "factory:spec")
	head := b.head()
	same(t, b.gitRaw(b.tmp, "--git-dir", b.remote, "show", head+":openspec/changes/ah-12/intent.md"), ytIntent+"\n")

	// Started by hand again (YouTrack has no events workflow): Gate 2 passes by itself.
	b.exit(b.run("guard", "GITHUB_RUN_ID", "78"), 0)
	all := b.yt.markers()
	gate2 := all[len(all)-2]
	contains(t, gate2, " kind=gate2 ")
	contains(t, gate2+" ", " approver=1-2 ")
	contains(t, gate2+" ", " auto=1 ")
	kinds := b.yt.kinds()
	same(t, kinds[len(kinds)-1], "start")
}

func TestYouTrackGate1NeedsAPersonOfTheGroup(t *testing.T) {
	for name, who := range map[string]*strictjson.Object{
		"another person": obj("id", "1-7", "login", "mallory", "ringId", "m", "$type", "User"),
		"the bot":        ytBotUser,
	} {
		t.Run(name, func(t *testing.T) {
			b := newYouTrackBox(t)
			b.yt.move("factory:intent", who)
			b.exit(b.run("guard"), 2)
			if name == "another person" {
				contains(t, strings.Join(b.yt.markers(), "\n"), " kind=stop ")
				contains(t, strings.Join(b.yt.markers(), "\n"), " reason=actor_not_allowed")
				same(t, b.yt.state(), "factory:stopped")
			}
		})
	}
}

func TestYouTrackAKeyOfAnotherProjectIsRefusedBeforeAnyCall(t *testing.T) {
	b := newYouTrackBox(t)
	b.exit(b.run("guard", "FACTORY_KEY", "XY-1"), 2)
	same(t, b.yt.calls, 0)
}
