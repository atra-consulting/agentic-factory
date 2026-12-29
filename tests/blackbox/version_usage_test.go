package blackbox

import (
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	b := newBox(t)
	r := b.exit(b.factory("--version"), 0)
	// Literal on purpose: the release script changes it at link time only.
	same(t, r.out, "factory 0.1.0.dev0\n")
}

func TestUsageErrorsExit1Not2(t *testing.T) {
	for _, args := range [][]string{{}, {"no-such-command"}, {"config"}, {"publish", "--local", "--failure"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			b := newBox(t)
			r := b.exit(b.factory(args...), 1)
			contains(t, r.err, "usage:")
		})
	}
}

func TestNotBuiltCommandExits1(t *testing.T) {
	b := newBox(t)
	b.project(sliceConfig(t))
	r := b.exit(b.factory("--repo", b.repo, "publish", "--local"), 1)
	contains(t, r.err, "not built yet")
}

func TestOptionForms(t *testing.T) {
	b := newBox(t)
	b.project(sliceConfig(t))
	for _, args := range [][]string{{"--repo=" + b.repo, "config", "validate"}, {"--re", b.repo, "config", "validate"},
		{"--repo", b.repo, "config", "show", "--eff", "--js"}} {
		b.exit(b.factory(args...), 0)
	}
}

func TestHelpExits0(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"config", "show", "-h"}} {
		b := newBox(t)
		r := b.exit(b.factory(args...), 0)
		contains(t, r.out, "usage:")
	}
}

func TestNotBuiltNeedsInit(t *testing.T) {
	b := newBox(t)
	b.project(nil)
	r := b.exit(b.factory("--repo", b.repo, "publish", "--local"), 7)
	same(t, strings.Count(r.err, "\n"), 1)
	contains(t, r.err, ".factory/config.json is missing")
}

func TestInitDoctorAndConfigSkipTheInitCheck(t *testing.T) {
	b := newBox(t)
	for _, args := range [][]string{{"init", "--scan"}, {"doctor"}, {"config", "framework", "status"}} {
		r := b.factory(append([]string{"--repo", b.repo}, args...)...)
		if r.code == 7 {
			t.Errorf("%q: exit 7: %s", args, r.err)
		}
		lacks(t, r.err, "init is not complete")
	}
}
