// Package blackbox runs the built `factory` program as a separate process and
// reads what it did.
//
// `FACTORY_UNDER_TEST` and `FACTORY_PROBE` name the program and the test-only
// probe. Unset, TestMain builds both. Run with `-count=1`: Go's test cache
// does not see a change to the built program.
package blackbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const (
	timeout  = 60 * time.Second
	noGitHub = "http://127.0.0.1:9" // nothing listens: a test without a fake reaches no one
)

var (
	root, fixtures       string
	factoryBin, probeBin string
)

// TestMain also is the fake `claude`: a shell script starts this test binary
// again with these arguments.
func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == fakeClaudeArg {
		os.Exit(fakeClaude(os.Args[2], os.Args[3:]))
	}
	os.Exit(run(m))
}

func run(m *testing.M) int {
	abs, err := filepath.Abs("../..")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	root, fixtures = abs, filepath.Join(abs, "tests", "fixtures")
	dir, err := os.MkdirTemp("", "factory-blackbox-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	for _, p := range []struct {
		variable, pkg, name string
		path                *string
	}{
		{"FACTORY_UNDER_TEST", "./cmd/factory", "factory", &factoryBin},
		{"FACTORY_PROBE", "./cmd/factory-probe", "factory-probe", &probeBin},
	} {
		if chosen := os.Getenv(p.variable); chosen != "" {
			if *p.path, err = filepath.Abs(chosen); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			continue
		}
		*p.path = filepath.Join(dir, p.name)
		build := exec.Command("go", "build", "-o", *p.path, p.pkg)
		build.Dir = root
		build.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := build.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "build %s: %v\n%s", p.pkg, err, out)
			return 1
		}
	}
	return m.Run()
}

// box is one temp folder per test: `repo/` (the project), `work/` (in, out),
// `home/`.
type box struct {
	t                     testing.TB
	tmp, repo, work, home string
	fake                  *fakeGitHub
}

func newBox(t testing.TB) *box {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	b := &box{t: t, tmp: tmp, repo: filepath.Join(tmp, "repo"), work: filepath.Join(tmp, "work"),
		home: filepath.Join(tmp, "home")}
	for _, d := range []string{b.repo, filepath.Join(b.work, "in"), filepath.Join(b.work, "out"), b.home} {
		must(t, os.MkdirAll(d, 0o755))
	}
	return b
}

// project writes `.factory/`: the config (nil: none), the definition-of-done
// files and the assessment.
func (b *box) project(cfg any) {
	b.t.Helper()
	b.projectFiles(true)
	if cfg != nil {
		b.writeConfig(strictjson.Dumps(cfg, strictjson.Style{ASCII: true}))
	}
}

// projectRaw writes `.factory/` with this config text.
func (b *box) projectRaw(raw string) {
	b.t.Helper()
	b.projectFiles(true)
	b.writeConfig(raw)
}

func (b *box) writeConfig(text string) {
	b.t.Helper()
	writeFile(b.t, filepath.Join(b.repo, ".factory", "config.json"), text)
}

func (b *box) projectFiles(assessment bool) {
	b.t.Helper()
	fac := filepath.Join(b.repo, ".factory")
	must(b.t, os.MkdirAll(filepath.Join(fac, "dod"), 0o755))
	shipped := filepath.Join(root, "internal", "shipped", "files", "dod")
	entries, err := os.ReadDir(shipped)
	must(b.t, err)
	for _, e := range entries {
		writeFile(b.t, filepath.Join(fac, "dod", e.Name()), readFile(b.t, filepath.Join(shipped, e.Name())))
	}
	if assessment {
		writeFile(b.t, filepath.Join(fac, "assessment.md"), "# Assessment\n")
	}
}

func (b *box) github() *fakeGitHub {
	b.fake = newFakeGitHub(b.t)
	b.t.Cleanup(func() {
		if unknown := b.fake.unknownRoutes(); len(unknown) > 0 {
			b.t.Errorf("the program asked the fake for something it does not serve: %q", unknown)
		}
	})
	return b.fake
}

// put writes a job file under `work/`. A string is the file's text.
func (b *box) put(name string, doc any) {
	b.t.Helper()
	text, ok := doc.(string)
	if !ok {
		text = toJSON(b.t, doc)
	}
	writeFile(b.t, filepath.Join(b.work, name), text)
}

// get reads a JSON job file under `work/`.
func (b *box) get(name string) any {
	b.t.Helper()
	return parseJSON(b.t, readFile(b.t, filepath.Join(b.work, name)))
}

type runOpts struct {
	env     map[string]string
	program []string // instead of the program or the probe
	tty     []byte   // non-nil: stdin is a terminal and this is typed into it
}

type result struct {
	code     int
	out, err string
}

// command is the command line and a clean environment: the program refuses
// unknown variables. A command that calls out runs inside the probe, which
// sends it to the fake. The release program has no such switch.
func (b *box) command(args []string, o runOpts) ([]string, []string) {
	env := map[string]string{"PATH": os.Getenv("PATH"), "HOME": b.home, "TMPDIR": b.tmp, "LANG": "C.UTF-8"}
	for k, v := range o.env {
		env[k] = v
	}
	callsOut := b.fake != nil || slices.ContainsFunc(args, func(a string) bool {
		return a == "guard" || a == "fetch" || a == "publish" || a == "proxy"
	})
	command := o.program
	if command == nil {
		command = []string{factoryBin}
		if callsOut {
			command = []string{probeBin, "cli"}
		}
	}
	if callsOut {
		env["FACTORY_TEST_GITHUB"] = noGitHub
		if b.fake != nil {
			env["FACTORY_TEST_GITHUB"] = b.fake.url
		}
	}
	var list []string
	for k, v := range env {
		list = append(list, k+"="+v)
	}
	slices.Sort(list)
	return append(slices.Clone(command), args...), list
}

func (b *box) exec(o runOpts, args ...string) result {
	b.t.Helper()
	command, env := b.command(args, o)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = b.tmp, env, 5*time.Second
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if o.tty != nil {
		master, slave, err := openPTY()
		must(b.t, err)
		defer master.Close()
		defer slave.Close()
		_, err = master.Write(o.tty) // the terminal keeps it until the program reads
		must(b.t, err)
		cmd.Stdin = slave
		go io.Copy(io.Discard, master) // the echo must not fill the terminal
	}
	err := cmd.Run()
	if ctx.Err() != nil {
		b.t.Fatalf("timeout; stdout:\n%s\nstderr:\n%s", &out, &errOut)
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		b.t.Fatalf("run %q: %v", command, err)
	}
	return result{code: cmd.ProcessState.ExitCode(), out: out.String(), err: errOut.String()}
}

// factory runs the program.
func (b *box) factory(args ...string) result {
	b.t.Helper()
	return b.exec(runOpts{}, args...)
}

func (b *box) exit(r result, code int) result {
	b.t.Helper()
	if r.code != code {
		b.t.Fatalf("exit %d, want %d\nstdout:\n%s\nstderr:\n%s", r.code, code, r.out, r.err)
	}
	return r
}

// probe runs JSON requests through the test-only probe.
func probe(t testing.TB, requests []any) []any {
	t.Helper()
	return parseJSON(t, probeRaw(t, toJSON(t, requests))).([]any)
}

// probeRaw sends the text of the requests as it is, and returns the answers.
func probeRaw(t testing.TB, requests string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, probeBin)
	cmd.Stdin = strings.NewReader(requests)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("probe: %v: %s", err, &errOut)
	}
	return out.String()
}

// sliceConfig is the config of the first slice, in its file's key order.
func sliceConfig(t testing.TB) *strictjson.Object {
	t.Helper()
	v, err := strictjson.Parse(readFile(t, filepath.Join(fixtures, "github-slice.json")))
	must(t, err)
	return v.(*strictjson.Object)
}
