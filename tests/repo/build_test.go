package repo

// scripts/build.sh: what it refuses, and what the release files hold
// (ADR-0059).

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// buildWithStub runs build.sh with a `go` that only logs and names a version.
func buildWithStub(t *testing.T, goVersion string, args ...string) (string, []string) {
	t.Helper()
	tmp := t.TempDir()
	log := filepath.Join(tmp, "calls")
	// The stub refuses the modules, so that nothing is ever built here.
	stub := "#!/bin/sh\necho \"$*\" >> '" + log + "'\n" +
		"echo \"$GOENV,$GOWORK,$GOTOOLCHAIN,$GOFLAGS,$GOFIPS140,$CGO_ENABLED,$GOAMD64,$GOARM64," +
		"${GOROOT-unset},${GOTOOLDIR-unset},${GOCACHEPROG-unset},${GOEXPERIMENT-unset}\" > '" + log + ".env'\n" +
		"[ \"$1 $2\" = 'env GOVERSION' ] && echo " + goVersion + "\n" +
		"[ \"$1 $2\" = 'mod verify' ] && exit 1\nexit 0\n"
	if err := os.WriteFile(filepath.Join(tmp, "go"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("../../scripts/build.sh")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(script, args...)
	command.Dir = tmp
	command.Env = []string{"PATH=" + tmp + ":/usr/bin:/bin", "HOME=" + tmp}
	for _, name := range []string{"GOENV", "GOWORK", "GOTOOLCHAIN", "GOFLAGS", "GOFIPS140", "CGO_ENABLED", "GOAMD64",
		"GOARM64", "GOROOT", "GOTOOLDIR", "GOCACHEPROG", "GOEXPERIMENT"} {
		command.Env = append(command.Env, name+"=theirs")
	}
	out, err := command.CombinedOutput()
	if err == nil {
		t.Errorf("%q passed: %s", args, out)
	}
	calls, _ := os.ReadFile(log)
	// What the user's shell holds never reaches `go`.
	if env, err := os.ReadFile(log + ".env"); err == nil && strings.TrimSpace(string(env)) !=
		"off,off,local,-mod=readonly,off,0,v1,v8.0,unset,unset,unset,unset" {
		t.Error("go sees:", string(env))
	}
	return string(out), strings.Fields(string(calls))
}

func TestBuildRefusesBadArguments(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	for _, args := range [][]string{{}, {"1.2.3"}, {"1.2.3", out, "x"}, {"", out}, {"1.2", out}, {"v1.2.3", out},
		{"1.2.3-rc1", out}, {"01.2.3", out}, {"1.2.3\n", out}, {"1.2.3 -X main.x=1", out}, {"DEV", out},
		{"1.2.3", t.TempDir()}} {
		if said, calls := buildWithStub(t, "go0", args...); len(calls) != 0 || !strings.HasPrefix(said, "build.sh: ") {
			t.Errorf("%q: %v %s", args, calls, said)
		}
	}
}

func TestBuildRefusesAnotherGoVersion(t *testing.T) {
	said, calls := buildWithStub(t, "go1.0", "dev", filepath.Join(t.TempDir(), "out"))
	if strings.Join(calls, " ") != "env GOVERSION" || !strings.Contains(said, "this is go1.0") {
		t.Error(calls, said)
	}
}

func TestBuildRefusesAChangedModule(t *testing.T) {
	version := "go" + strings.TrimSpace(strings.Split(strings.Split(read(t, "go.mod"), "\ngo ")[1], "\n")[0])
	said, calls := buildWithStub(t, version, "dev", filepath.Join(t.TempDir(), "out"))
	if !slices.Contains(calls, "verify") || slices.Contains(calls, "build") || !strings.Contains(said, "go.sum") {
		t.Error(calls, said)
	}
}

func TestTheReleaseFiles(t *testing.T) {
	// As in the docs: the parent of the folder does not exist yet.
	dir := filepath.Join(t.TempDir(), "dist", "release")
	if out, err := exec.Command("../../scripts/build.sh", "7.8.9", dir).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	sums := ""
	for _, name := range []string{"factory-darwin-amd64", "factory-darwin-arm64", "factory-linux-amd64",
		"factory-linux-arm64"} {
		path := filepath.Join(dir, name)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		sums += hex.EncodeToString(sum[:]) + "  " + name + "\n"
		// No name by which a test could point the program at another host.
		if bytes.Contains(raw, []byte("FACTORY_TEST_")) {
			t.Error(name, "holds a redirect variable name")
		}
		if id, err := exec.Command("go", "tool", "buildid", path).Output(); err != nil || strings.TrimSpace(string(id)) != "" {
			t.Errorf("%s: build ID %q %v", name, id, err)
		}
	}
	if got := read(t, dir+"/SHA256SUMS"); got != sums {
		t.Error(got)
	}
	host := filepath.Join(dir, "factory-"+runtime.GOOS+"-"+runtime.GOARCH)
	if out, err := exec.Command(host, "--version").Output(); err != nil || string(out) != "factory 7.8.9\n" {
		t.Errorf("%q %v", out, err)
	}

	// The search above finds the names where they are: the probe has them.
	probe := filepath.Join(t.TempDir(), "probe")
	command := exec.Command("go", "build", "-o", probe, "./cmd/factory-probe")
	command.Dir = "../.."
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	if raw, err := os.ReadFile(probe); err != nil || !bytes.Contains(raw, []byte("FACTORY_TEST_")) {
		t.Error("the probe holds no redirect variable name", err)
	}
}
