package blackbox

// `config validate` and `config show` (8.6, 13.9), exit codes 0 and 4.
//
// `cases/config.json`: each case changes the slice config (`set`, `delete`) or
// gives the file text (`raw`), and holds the expected exit code and output.
// `paths_only` cases quote a library error, so only the key paths must match.

import (
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

func (b *box) config(args ...string) result {
	b.t.Helper()
	return b.factory(append([]string{"--repo", b.repo, "config"}, args...)...)
}

func TestConfigValidateOK(t *testing.T) {
	b := newBox(t)
	b.project(sliceConfig(t))
	contains(t, b.exit(b.config("validate"), 0).out, "ok:")
}

func TestConfigValidateNamesTheKeyPath(t *testing.T) {
	b := newBox(t)
	b.project(set(sliceConfig(t), "everyone", "gates", "plan_approvers"))
	contains(t, b.exit(b.config("validate"), 4).out, "gates.plan_approvers:")
}

func TestConfigValidateJSON(t *testing.T) {
	b := newBox(t)
	b.project(set(sliceConfig(t), true, "surprise"))
	data := parseJSON(t, b.exit(b.config("validate", "--json"), 4).out).(*strictjson.Object)
	equal(t, slices.Sorted(slices.Values(data.Keys)), []string{"nulls", "ok", "problems"})
	equal(t, data.Value("ok"), false)
	equal(t, dig(data, "problems", 0, "path"), "surprise")
}

func TestConfigMissing(t *testing.T) {
	b := newBox(t)
	b.project(nil)
	b.exit(b.config("validate"), 4)
}

func TestConfigDuplicateKey(t *testing.T) {
	b := newBox(t)
	b.projectRaw(`{"version": 1, "version": 1}`)
	contains(t, b.exit(b.config("validate"), 4).err, "duplicate key")
}

func TestConfigShowJSON(t *testing.T) {
	b := newBox(t)
	b.project(sliceConfig(t))
	equal(t, parseJSON(t, b.exit(b.config("show", "--json"), 0).out), sliceConfig(t))
}

// showConfig is the slice config plus what tests key order, merging and escapes.
func showConfig(t testing.TB) *strictjson.Object {
	cfg := sliceConfig(t)
	cfg.Set("identities", obj("zed", "2", "amy", "1"))
	cfg.Set("caps", obj("max_turns", big.NewInt(7)))
	cfg.Set("protected_paths", arr("^secret/", `^\.github/`))
	cfg.Set("forbidden_flags", obj("claude-code", arr("--x"), "other", arr("--y")))
	cfg.Set("forbidden_env", obj("COPILOT_ALLOW_ALL", "", "OPENSPEC_X", "1"))
	set(cfg, obj("DO_NOT_TRACK", "1"), "frameworks", "openspec", "env")
	set(cfg, "modél \"x\" \u2028 \x7f 😀 <&>", "harness", "model")
	cfg.Set("debug", obj())
	return cfg
}

func TestConfigShowOutput(t *testing.T) {
	b := newBox(t)
	b.project(showConfig(t))
	for name, flags := range map[string][]string{"show.txt": nil, "show.json": {"--json"},
		"effective.txt": {"--effective"}, "effective.json": {"--effective", "--json"}} {
		t.Run(name, func(t *testing.T) {
			b.t = t
			r := b.exit(b.config(append([]string{"show"}, flags...)...), 0)
			same(t, r.out, readFile(t, filepath.Join("expected", name)))
		})
	}
}

func TestConfigShowEscapesRepoText(t *testing.T) {
	b := newBox(t)
	cfg := set(sliceConfig(t), "a\u2028b\x1b[2J\u202ec\U000e0001", "harness", "model")
	cfg.Set("x\nok: forged", big.NewInt(1))
	b.project(cfg)
	for _, args := range [][]string{{"show"}, {"show", "--effective"}, {"validate"}} {
		r := b.config(args...)
		contains(t, r.out, `x\u000aok: forged`)
		for _, raw := range []string{"\u2028", "\x1b", "\u202e", "\U000e0001", "\nok: forged"} {
			lacks(t, r.out+r.err, raw)
		}
	}
	contains(t, b.config("show", "--json").out, "\u2028") // JSON output is unchanged
}

func TestConfigShowEscapesADuplicateLoneSurrogateKey(t *testing.T) {
	b := newBox(t)
	b.projectRaw(`{"\ud800x\u2028": 1, "\ud800x\u2028": 2}`)
	r := b.exit(b.config("show"), 4)
	same(t, r.err, "factory: .factory/config.json: duplicate key '\\ud800x\\u2028'\n")
}

func TestConfigShowSaysWhereJSONIsBroken(t *testing.T) {
	b := newBox(t)
	b.projectRaw("{\n  \"a\": 1\n} x")
	r := b.exit(b.config("show"), 4)
	same(t, r.err, "factory: .factory/config.json: not valid JSON: Extra data at line 3, column 3\n")
}

func TestConfigShowNumbers(t *testing.T) {
	b := newBox(t)
	b.projectRaw(`{"a": 1.0, "b": -0, "c": 1e16, "d": 1.5e-7, "e": 123456789012345678901234567890,` +
		` "f": -0.0, "g": 100.0, "h": [[], {}]}`)
	r := b.exit(b.config("show"), 0)
	same(t, r.out, "a = 1.0\nb = 0\nc = 1e+16\nd = 1.5e-07\ne = 123456789012345678901234567890\n"+
		"f = -0.0\ng = 100.0\nh = [[], {}]\n")
}

func TestConfigShowEffectiveNeedsAnObject(t *testing.T) {
	b := newBox(t)
	b.projectRaw("[1]")
	r := b.exit(b.config("show", "--effective"), 4)
	same(t, r.out, "")
}

func caseConfig(t testing.TB, c *strictjson.Object) string {
	if raw, ok := c.Value("raw").(string); ok {
		return raw
	}
	cfg := sliceConfig(t)
	steps := func(v any) []string {
		var out []string
		for _, s := range v.([]any) {
			out = append(out, s.(string))
		}
		return out
	}
	if changes, ok := c.Value("set").([]any); ok {
		for _, change := range changes {
			pair := change.([]any)
			set(cfg, pair[1], steps(pair[0])...)
		}
	}
	if deletions, ok := c.Value("delete").([]any); ok {
		for _, d := range deletions {
			path := steps(d)
			node := cfg
			for _, key := range path[:len(path)-1] {
				node = node.Value(key).(*strictjson.Object)
			}
			node.Delete(path[len(path)-1])
		}
	}
	return toJSON(t, cfg)
}

func keyPaths(out string) []string {
	var paths []string
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		path, _, _ := strings.Cut(line, ":")
		paths = append(paths, path)
	}
	return paths
}

func TestConfigRuleCases(t *testing.T) {
	cases := parseJSON(t, readFile(t, filepath.Join("cases", "config.json"))).([]any)
	for _, entry := range cases {
		c := entry.(*strictjson.Object)
		t.Run(c.Value("name").(string), func(t *testing.T) {
			b := newBox(t)
			b.projectRaw(caseConfig(t, c))
			r := b.config("validate")
			b.exit(r, int(c.Value("code").(*big.Int).Int64()))
			if c.Value("paths_only") == true {
				equal(t, keyPaths(r.out), keyPaths(c.Value("out").(string)))
			} else {
				same(t, r.out, c.Value("out").(string))
			}
		})
	}
}

func TestConfigValidateJSONEscapesNonASCII(t *testing.T) {
	b := newBox(t)
	b.project(set(sliceConfig(t), big.NewInt(1), "größe"))
	contains(t, b.exit(b.config("validate", "--json"), 4).out, `"path": "gr\u00f6\u00dfe"`)
}

func TestConfigDefinitionOfDoneFiles(t *testing.T) {
	b := newBox(t)
	b.project(sliceConfig(t))
	dod := filepath.Join(b.repo, ".factory", "dod")
	must(t, os.Remove(filepath.Join(dod, "intent.md")))
	writeFile(t, filepath.Join(dod, "spec.md"), "hello\n")
	writeFile(t, filepath.Join(dod, "plan.md"), "\xff")
	must(t, os.Remove(filepath.Join(dod, "build.md")))
	must(t, os.Symlink(filepath.Join(dod, "pr.md"), filepath.Join(dod, "build.md")))
	r := b.exit(b.config("validate"), 4)
	equal(t, keyPaths(r.out)[:4], []string{".factory/dod/build.md", ".factory/dod/intent.md",
		".factory/dod/plan.md", ".factory/dod/spec.md"})
	contains(t, r.out, ".factory/dod/spec.md: line 1: must start with")
}

// Inputs that once crashed: they give exit 4, or 7 for a cloud command.
func TestConfigCrashInputs(t *testing.T) {
	b := newBox(t)
	cfg := sliceConfig(t)
	cfg.Set("forbidden_env", arr("abc"))
	b.project(cfg)
	b.exit(b.config("show", "--effective"), 4)
	b.exit(b.config("validate"), 4)

	cfg = sliceConfig(t)
	cfg.Set("build_paths", arr("a{4294967296}"))
	b.project(cfg)
	b.exit(b.config("validate"), 4)
	r := b.exit(b.factory("--repo", b.repo, "guard"), 7)
	same(t, strings.Count(r.err, "\n"), 1)

	b.projectRaw(`{"\ud800": 1}`)
	b.exit(b.config("validate"), 4)

	b.project(sliceConfig(t))
	writeFile(t, filepath.Join(b.repo, ".factory", "dod", "pr.md"), "- [auto] max-chars \u00b2\n")
	b.exit(b.config("validate"), 4)
}
