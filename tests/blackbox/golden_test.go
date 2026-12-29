package blackbox

// Golden replay: what the Python program answered before it was removed
// (ticket #42). The inputs and answers are in `testdata/golden/`. A change of
// behavior is a change of an answer here, made on purpose and reviewed.

import (
	"compress/gzip"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// golden reads a frozen file.
func golden(t testing.TB, name string) string {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "golden", name+".json.gz"))
	must(t, err)
	defer f.Close()
	z, err := gzip.NewReader(f)
	must(t, err)
	data, err := io.ReadAll(z)
	must(t, err)
	return string(data)
}

// withoutLibraryWords cuts the parts of an answer that quote a library's own error text.
func withoutLibraryWords(request, answer any) string {
	text := canon(answer)
	if !strings.Contains(text, "regex does not compile:") {
		return text
	}
	if dig(request, "op") == "path_match" {
		return "does not compile"
	}
	ok := dig(answer, "ok").(*strictjson.Object)
	var problems []any
	for _, p := range ok.Value("problems").([]any) {
		cut, _, _ := strings.Cut(p.(string), "regex does not compile:")
		problems = append(problems, cut)
	}
	ok.Set("problems", problems)
	return canon(answer)
}

// replay sends the frozen requests to the probe and compares each answer. It
// returns the requests and the frozen answers.
func replay(t *testing.T, name string) (requests, answers []any) {
	t.Helper()
	input := golden(t, name+".requests")
	requests = parseJSON(t, input).([]any)
	answers = parseJSON(t, golden(t, name+".answers")).([]any)
	got := parseJSON(t, probeRaw(t, input)).([]any)
	if len(got) != len(requests) || len(answers) != len(requests) || len(requests) == 0 {
		t.Fatalf("%d requests, %d frozen answers, %d answers", len(requests), len(answers), len(got))
	}
	differences := 0
	for i, request := range requests {
		want, have := withoutLibraryWords(request, answers[i]), withoutLibraryWords(request, got[i])
		if want == have {
			continue
		}
		if differences++; differences <= 3 {
			t.Errorf("request %d: %.3000s\nfrozen: %.900s\ngot:    %.900s", i, canon(request), want, have)
		}
	}
	if differences > 0 {
		t.Errorf("%d of %d answers differ", differences, len(requests))
	}
	return requests, answers
}

func TestGoldenParity(t *testing.T)     { replay(t, "parity") }
func TestGoldenGuardCases(t *testing.T) { replay(t, "guard_recorded") }
func TestGoldenFetchCases(t *testing.T) { replay(t, "fetch_recorded") }
func TestGoldenSmallCases(t *testing.T) { replay(t, "small") }
func TestGoldenSetupProbe(t *testing.T) { replay(t, "setup") }
func TestGoldenMarkers(t *testing.T)    { replay(t, "markers") }

func TestGoldenGuardHistories(t *testing.T) {
	requests, answers := replay(t, "guard_random")
	outcomes, reasons := map[string]bool{}, map[string]bool{}
	for i, request := range requests {
		ok := dig(answers[i], "ok")
		if dig(request, "op") != "decide" || ok == nil {
			continue
		}
		outcomes[dig(ok, "outcome").(string)] = true
		reason, _, _ := strings.Cut(dig(ok, "reason").(string), ":")
		reasons[reason] = true
	}
	// The histories reach every outcome and most reasons.
	if len(outcomes) != 4 || len(reasons) <= 25 {
		t.Error(len(outcomes), "outcomes and", len(reasons), "reasons")
	}
}

// --- whole-program runs of `init` and `doctor` ---------------------------------

// goldenRepo makes a frozen repo again, step by step. The answers were frozen
// on a disk that ignores letter case: there `adr/x` lands in an existing `ADR`
// folder. The same spelling must come out on every disk, or commit hashes differ.
func goldenRepo(t *testing.T, dir string, steps any) {
	t.Helper()
	spelling := map[string]string{} // lower-case path -> the first spelling
	sorted := func(v any) []file {
		o := v.(*strictjson.Object)
		var out []file
		for _, name := range o.Keys {
			path := ""
			for _, part := range strings.Split(name, "/") {
				next := filepath.Join(path, part)
				if first, seen := spelling[strings.ToLower(next)]; seen {
					next = first
				} else {
					spelling[strings.ToLower(next)] = next
				}
				path = next
			}
			out = append(out, file{path, o.Value(name).(string)})
		}
		return out
	}
	for _, step := range steps.([]any) {
		s := step.([]any)
		switch s[0] {
		case "make":
			from, _ := s[2].(string)
			makeRepo(t, dir, sorted(s[1]), from)
		case "commit":
			commitAll(t, dir, sorted(s[1])...)
		case "entry":
			addEntry(t, dir, s[1].(string), s[2].(string), s[3].(string))
		case "write":
			data, err := hex.DecodeString(s[2].(string))
			must(t, err)
			writeFile(t, filepath.Join(dir, s[1].(string)), string(data))
		default:
			t.Fatal("unknown step", s[0])
		}
	}
}

// plain cuts the paths of this run out of a text.
func (b *box) plain(text, repo string) string {
	b.t.Helper()
	for _, p := range [][2]string{{repo, "<REPO>"}, {b.home, "<HOME>"}, {b.tmp, "<TMP>"}} {
		real, err := filepath.EvalSymlinks(p[0])
		must(b.t, err)
		text = strings.ReplaceAll(text, real, p[1])
		text = strings.ReplaceAll(text, p[0], p[1])
	}
	return text
}

// goldenRun runs one frozen command and compares code and output. After a
// crash the words may differ.
func (b *box) goldenRun(repo string, want any, tty []byte, note string) result {
	b.t.Helper()
	args := []string{"--repo", repo}
	for _, a := range dig(want, "args").([]any) {
		args = append(args, a.(string))
	}
	r := b.exec(runOpts{tty: tty}, args...)
	got := obj("args", dig(want, "args"), "code", r.code, "out", b.plain(r.out, repo), "err", "")
	if r.code != 1 {
		got.Set("err", b.plain(r.err, repo))
	}
	if canon(got) != canon(want) {
		b.t.Errorf("%s\nfrozen: %s\ngot:    %s", note, canon(want), canon(got))
	}
	return r
}

func TestGoldenScanAndDoctor(t *testing.T) {
	cases := parseJSON(t, golden(t, "scan_doctor")).([]any)
	same(t, len(cases) > 40, true)
	for i, c := range cases {
		b := newBox(t)
		repo := filepath.Join(b.tmp, "r")
		goldenRepo(t, repo, dig(c, "repo"))
		for _, run := range dig(c, "runs").([]any) {
			b.goldenRun(repo, run, nil, "case "+itoa(i))
		}
		if t.Failed() {
			return
		}
	}
}

func TestGoldenAskAndApply(t *testing.T) {
	cases := parseJSON(t, golden(t, "ask_apply")).([]any)
	applied := 0
	for i, c := range cases {
		note := "case " + itoa(i)
		b := newBox(t)
		repo := filepath.Join(b.tmp, "a")
		goldenRepo(t, repo, dig(c, "repo"))
		typed, err := hex.DecodeString(dig(c, "typed").(string))
		must(t, err)
		asked := b.goldenRun(repo, dig(c, "ask"), typed, note)
		drafts, err := filepath.Glob(filepath.Join(b.home, ".factory", "drafts", "*.json"))
		must(t, err)
		var draft any
		if len(drafts) > 0 {
			draft = b.plain(readFile(t, drafts[0]), repo)
		}
		same(t, canon(draft), canon(dig(c, "draft")))
		if dig(c, "apply") != nil && !t.Failed() {
			_, rest, found := strings.Cut(asked.out, "factory init --apply ")
			same(t, found, true)
			hash := strings.Fields(rest)[0]
			want := dig(c, "apply")
			want.(*strictjson.Object).Set("args", arr("init", "--apply", hash))
			if b.goldenRun(repo, want, nil, note).code == 0 {
				applied++
			}
			equal(t, snapshot(t, repo), frozenFiles(t, dig(c, "files")))
		}
		if t.Failed() {
			return
		}
	}
	same(t, applied > len(cases)/4, true)
}

// frozenFiles is the frozen work tree in the form of `snapshot`. A link has
// the mode -1.
func frozenFiles(t *testing.T, files any) map[string]string {
	t.Helper()
	o := files.(*strictjson.Object)
	out := map[string]string{}
	for _, name := range o.Keys {
		entry := o.Value(name).([]any)
		data, err := hex.DecodeString(entry[1].(string))
		must(t, err)
		mode, err := strconv.Atoi(canon(entry[0]))
		must(t, err)
		if mode < 0 {
			out[name] = "link " + string(data)
		} else {
			out[name] = strconv.FormatInt(int64(mode), 8) + " " + string(data)
		}
	}
	return out
}
