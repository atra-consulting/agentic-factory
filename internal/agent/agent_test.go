package agent

import (
	"archive/tar"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/claudecode"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/config"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/markers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

func put(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// specRun is a repo whose framework has `prompts` spec prompts, and the input
// of a spec run.
func specRun(t *testing.T, prompts int) (repo, workdir string) {
	t.Helper()
	raw, err := os.ReadFile("../../tests/fixtures/github-slice.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	cfg["frameworks"].(map[string]any)["openspec"].(map[string]any)["spec_prompts"] =
		slices.Repeat([]string{"Write the spec for {change}."}, prompts)
	text, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	repo, workdir = t.TempDir(), t.TempDir()
	put(t, filepath.Join(repo, ".factory", "config.json"), text)
	put(t, filepath.Join(repo, ".factory", "assessment.md"), []byte("# Assessment\n"))
	for _, name := range []string{"build", "intent", "plan", "pr", "spec", "test"} {
		text, ok := shipped.DodDefault(name + ".md")
		if !ok {
			t.Fatal("no default for " + name)
		}
		put(t, filepath.Join(repo, ".factory", "dod", name+".md"), []byte(text))
	}

	hash := markers.TicketHash("Health", "Ops need /health.")
	for name, doc := range map[string]map[string]any{
		"guard.json": {"version": 1, "key": "123", "phase": "spec", "run": "r", "runkey": "0123456789abcdef",
			"ref": "main", "base": "0000000000000000000000000000000000000000",
			"input": "1111111111111111111111111111111111111111", "intent": "1111111111111111111111111111111111111111",
			"spec": nil, "plan": nil, "framework": "openspec", "change": "123", "tickethash": hash, "approver": nil},
		"ticket.json":   {"version": 1, "key": "123", "title": "Health", "body": "Ops need /health.", "tickethash": hash},
		"comments.json": {"version": 1, "key": "123", "phase": "spec", "since": nil, "comments": []any{}},
	} {
		data, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(workdir, "in", name), data)
	}
	file, err := os.Create(filepath.Join(workdir, "in", "base.tar"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	w := tar.NewWriter(file)
	if err := w.WriteHeader(&tar.Header{Name: "top/src/app.py", Typeflag: tar.TypeReg, Mode: 0o644}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return repo, workdir
}

// ADR-0047: all harness calls of the step share one time budget.
func TestHarnessCallsShareOneTimeBudget(t *testing.T) {
	repo, workdir := specRun(t, 3)
	raw, err := os.ReadFile(filepath.Join(repo, ".factory", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := strictjson.Parse(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	effective, _, err := config.Effective(cfg)
	if err != nil {
		t.Fatal(err)
	}
	budget := number(section(effective, "caps"), "step_minutes") * 60

	clock, given, spent := time.Unix(1_000_000, 0), []int{}, 0
	oldNow, oldCall := now, call
	t.Cleanup(func() { now, call = oldNow, oldCall })
	now = func() time.Time { return clock }
	call = func(_ []string, _, _ string, _ map[string]string, seconds int) (claudecode.Run, error) {
		given = append(given, seconds)
		clock = clock.Add(time.Duration(spent) * time.Second)
		structured, err := strictjson.Parse(`{"kind": "spec", "assumptions": []}`)
		return claudecode.Run{Turns: nil, Structured: structured}, err
	}
	// A version at or above the pin of the fixture.
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho 2.1.400\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	job := Job{Repo: repo, Workdir: workdir, Log: func(string) {},
		Env: map[string]string{"FACTORY_MODEL_TOKEN": "placeholder", "PATH": bin + ":" + os.Getenv("PATH")}}

	run := func() error {
		given = []int{}
		return Run(job, cfg)
	}
	spent = 100
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if want := []int{budget, budget - 100, budget - 200}; !slices.Equal(given, want) {
		t.Errorf("got %v, want %v", given, want)
	}
	spent = budget
	err = run()
	if e, ok := err.(*exits.Error); !ok || e.Code != exits.Crash || !slices.Equal(given, []int{budget}) {
		t.Errorf("a spent budget: %v, %v", given, err)
	}
}
