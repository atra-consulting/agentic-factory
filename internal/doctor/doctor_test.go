package doctor_test

import (
	"os"
	"strings"
	"testing"

	"github.com/atra-consulting/agentic-factory/internal/doctor"
	"github.com/atra-consulting/agentic-factory/internal/repotest"
	"github.com/atra-consulting/agentic-factory/internal/shipped"
	"github.com/atra-consulting/agentic-factory/internal/workflow"
)

const checkout = "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1"

func render(t *testing.T, name string) string {
	t.Helper()
	digest := "@sha256:" + strings.Repeat("a", 64)
	text, err := workflow.Render(name, map[string]any{
		"core_url":       "https://github.com/example-org/factory/releases/download/v0.1.0/factory-linux-amd64",
		"core_sha256":    strings.Repeat("b", 64),
		"harness_image":  "ghcr.io/example-org/factory-harness:1" + digest,
		"factory_commit": strings.Repeat("c", 40),
		"test_image":     "ghcr.io/example-org/app-test" + digest, "default_branch": "main", "label_prefix": "factory:",
		"step_minutes": "20"})
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func ready(t *testing.T) *repotest.Repo {
	r := repotest.New(t)
	cfg, err := os.ReadFile("../../tests/fixtures/github-slice.json")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{".factory/config.json": string(cfg), ".factory/assessment.md": "# A\n",
		".github/workflows/factory.yml":        render(t, "factory.yml"),
		".github/workflows/factory-events.yml": render(t, "factory-events.yml")}
	for _, name := range shipped.DodFiles {
		files[".factory/dod/"+name], _ = shipped.DodDefault(name)
	}
	r.Write(files)
	r.Commit()
	return r
}

func results(t *testing.T, r *repotest.Repo) map[string]doctor.Result {
	t.Helper()
	list, err := doctor.Checks(r.Dir, r.Env)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]doctor.Result{}
	for _, result := range list {
		out[result.Check] = result
	}
	return out
}

func TestLocalChecksPassAndHostChecksFail(t *testing.T) {
	r := ready(t)
	host := 0
	for _, result := range results(t, r) {
		switch {
		case strings.Contains(result.Detail, "cannot verify"):
			host++
		case !result.OK:
			t.Errorf("failed: %v", result)
		}
	}
	if host != 7 {
		t.Errorf("%d host checks", host)
	}
	var out strings.Builder
	if code, err := doctor.Run(r.Dir, r.Env, &out); code != 3 || err != nil {
		t.Errorf("code %d %v", code, err)
	}
}

type closed struct{}

func (closed) Write([]byte) (int, error) { return 0, os.ErrClosed }

func TestLostOutputIsACrash(t *testing.T) {
	r := ready(t)
	if code, err := doctor.Run(r.Dir, r.Env, closed{}); code != 1 || err == nil {
		t.Errorf("code %d %v", code, err)
	}
}

func TestFindsProblems(t *testing.T) {
	r := ready(t)
	r.Write(map[string]string{".github/CODEOWNERS": "/src/ @owner\n",
		".github/workflows/factory.yml": strings.Replace(render(t, "factory.yml"), checkout, "actions/checkout@v7", 1),
		".factory/dod/spec.md":          "nonsense line\n"})
	if err := os.Remove(r.Path(".factory/assessment.md")); err != nil {
		t.Fatal(err)
	}
	r.Commit()
	found := results(t, r)
	for _, name := range []string{"CODEOWNERS covers code, .factory/, CI files and itself",
		"workflow .github/workflows/factory.yml", "definition-of-done files", "init completed (13.8)"} {
		if found[name].OK || found[name].Check == "" {
			t.Errorf("%s: %v", name, found[name])
		}
	}
}

func TestReadsTheCommitNotTheWorkTree(t *testing.T) {
	r := ready(t)
	r.Write(map[string]string{".factory/config.json": "{broken"})
	if !results(t, r)["config schema"].OK {
		t.Error("read the work tree")
	}
}

func TestCodeownersMatching(t *testing.T) {
	text := "* @all\n/docs/ @docs\n.factory/ @ops\n"
	for _, c := range []struct {
		text, path string
		want       bool
	}{{text, ".factory/config.json", true}, {text, "src/x.py", true}, {"/src/ @a\n", ".github/CODEOWNERS", false},
		{"* @a\n.factory/\n", ".factory/config.json", false}} { // no owner: uncovered
		if got, err := doctor.CodeownersCover(c.text, c.path); got != c.want || err != nil {
			t.Errorf("%q %s: %v %v", c.text, c.path, got, err)
		}
	}
}

// ADR-0060: the image workflow is optional, and must equal the template.
func TestTheImageWorkflowMustEqualTheTemplate(t *testing.T) {
	const path = ".github/workflows/factory-images.yml"
	const row = "workflow " + path
	r := ready(t)
	if _, found := results(t, r)[row]; found {
		t.Error("a row without the file")
	}
	good := render(t, "factory-images.yml")
	r.Write(map[string]string{path: good})
	r.Commit()
	if got := results(t, r)[row]; !got.OK {
		t.Error(got)
	}
	r.Write(map[string]string{path: strings.Replace(good, "packages: write", "packages: write, contents: write", 1)})
	r.Commit()
	if got := results(t, r)[row]; got.OK || !strings.Contains(got.Detail, "differs from the shipped template") {
		t.Error(got)
	}
}

// ADR-0060: a merged recipe change starts the image workflow, so it needs a
// code owner.
func TestTheTestImageRecipeNeedsACodeOwner(t *testing.T) {
	const check = "CODEOWNERS covers code, .factory/, CI files and itself"
	const recipe = ".github/images/test/Dockerfile"
	r := ready(t)
	// With the image workflow, the recipe needs an owner before it exists: the
	// pull request that adds it must not merge unreviewed.
	r.Write(map[string]string{".github/CODEOWNERS": "* @owner\n/.github/images/\n",
		".github/workflows/factory-images.yml": render(t, "factory-images.yml")})
	r.Commit()
	if got := results(t, r)[check]; got.OK || got.Detail != recipe {
		t.Error(got)
	}
	r.Write(map[string]string{".github/CODEOWNERS": "* @owner\n", recipe: "FROM scratch\n"})
	r.Commit()
	if got := results(t, r)[check]; !got.OK {
		t.Error(got)
	}
	r.Write(map[string]string{".github/CODEOWNERS": "* @owner\n/.github/images/\n"})
	r.Commit()
	if got := results(t, r)[check]; got.OK || got.Detail != recipe {
		t.Error(got)
	}
}
