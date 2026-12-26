package runtests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestATimeoutKillsTheGroup(t *testing.T) {
	dir := t.TempDir()
	logPath, survived := filepath.Join(dir, "log"), filepath.Join(dir, "survived")
	var lines []string
	passed, err := tries([]string{"sh", "-c", "(sleep 1; touch survived) & sleep 30"}, dir,
		map[string]string{"PATH": "/bin:/usr/bin"}, 400*time.Millisecond, logPath,
		func(line string) { lines = append(lines, line) })
	if err != nil || passed {
		t.Fatal(passed, err)
	}
	if got := strings.Join(lines, "|"); got != "attempt 1: timed out|attempt 2: timed out" {
		t.Error(got)
	}
	log, err := os.ReadFile(logPath)
	if err != nil || !strings.Contains(string(log), "factory: timed out after 0 seconds") {
		t.Error(string(log), err)
	}
	time.Sleep(1500 * time.Millisecond)
	if _, err := os.Stat(survived); err == nil {
		t.Error("a process of the group survived")
	}
}
