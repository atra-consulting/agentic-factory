package shipped

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"slices"
	"testing"

	"github.com/atra-consulting/agentic-factory/internal/strictjson"
)

// pinned is the first 16 hex digits of the sha256 of each shipped value. These
// lists hold the trust rules: protected paths, forbidden flags and variables,
// refused programs. A change here is a change of the rules. Read the diff of
// shipped.json, then update the digest.
var pinned = map[string]string{
	"STATES":                   "26e86827eedb181b",
	"GITHUB_UNMAPPED_STATES":   "0060f7d4ed9c68a4",
	"TRACKER_TYPES":            "3a8ce0810a0cd792",
	"HOST_TYPES":               "668a26727a30c467",
	"HARNESS_TYPES":            "379c7e07c59fde9e",
	"FRAMEWORKS":               "8f9b80b906964ca3",
	"PHASES":                   "3dfa58daee583d8c",
	"QUESTION_PHASES":          "8e6d6800bb757006",
	"EAGERNESS":                "0542d42fdcfc8b3e",
	"COMMENT_AUTHOR_NAMES":     "9bea434d8aeb1787",
	"ATTACH_MODES":             "0ac8ee1a51b26173",
	"DOD_FILES":                "984115bb0cfd9382",
	"SHIPPED_PROTECTED_PATHS":  "a42aa83528adbb81",
	"SHIPPED_FORBIDDEN_FLAGS":  "c7be053950563387",
	"SHIPPED_FORBIDDEN_ENV":    "1a9847158b4d515c",
	"CAP_DEFAULTS":             "12a46739b7f3f54b",
	"DEFAULT_COMMENT_AUTHORS":  "ce24297828f6fdac",
	"PREFIX_REFUSED":           "9d6bbb9ac4e65d64",
	"FRAMEWORK_PROGRAMS":       "e8bf33c2d4450a9f",
	"PREFIX_REFUSED_STEMS":     "5b38c213828cf0b1",
	"PROMPT_PLACEHOLDERS":      "4f77c5b5a89cfbd4",
	"SHIPPED_FRAMEWORK_BLOCKS": "5714844cf1ba8c72",
	"FRAMEWORK_MARKER_DIRS":    "5b8c538cd87187a9",
	"CORE_HARNESS_PATHS":       "090b61cb50320484",
	"GITHUB_RUNNER_VARS":       "caf18f3816c31994",
}

func digest(value any) string {
	sum := sha256.Sum256([]byte(strictjson.Dumps(value, strictjson.Style{ASCII: true})))
	return hex.EncodeToString(sum[:8])
}

func TestTheShippedListsArePinned(t *testing.T) {
	if got, want := slices.Sorted(slices.Values(data.Keys)), slices.Sorted(maps.Keys(pinned)); !slices.Equal(got, want) {
		t.Errorf("shipped.json holds %v, pinned are %v", got, want)
	}
	for _, name := range data.Keys {
		if got := digest(data.Value(name)); got != pinned[name] {
			t.Errorf("%s changed: its digest is %q", name, got)
		}
	}
}

// Every name the code reads is in the file.
func TestNoShippedListIsEmpty(t *testing.T) {
	for _, list := range [][]string{States, GitHubUnmappedStates, TrackerTypes, HostTypes, HarnessTypes, Frameworks,
		Phases, QuestionPhases, Eagerness, CommentAuthorNames, AttachModes, DodFiles, ProtectedPaths, DefaultAuthors,
		PrefixRefused, FrameworkPrograms, PrefixRefusedStems, PromptPlaceholders, RunnerVars, CoreHarnessPaths} {
		if len(list) == 0 {
			t.Error("an empty list")
		}
	}
	// Each always-refused harness path is a protected path too.
	for _, path := range CoreHarnessPaths {
		if !slices.Contains(ProtectedPaths, path) {
			t.Error(path, "is not a protected path")
		}
	}
}

// The workflow templates hold the job boundaries: tokens, containers, mounts
// and permissions. No second copy judges them. Read the diff of a template,
// then update its digest.
var pinnedTemplates = map[string]string{
	"factory-events.yml": "4e037701e563267d",
	"factory-images.yml": "7c04d3f1347633b6",
	"factory.yml":        "4cbe7825c61a3933",
}

func TestTheWorkflowTemplatesArePinned(t *testing.T) {
	entries, err := files.ReadDir("files/workflows")
	if err != nil || len(entries) != len(pinnedTemplates) {
		t.Fatal("other templates than the pinned ones:", entries, err)
	}
	for name, want := range pinnedTemplates {
		text, _ := Template(name)
		sum := sha256.Sum256([]byte(text))
		if got := hex.EncodeToString(sum[:8]); got != want {
			t.Errorf("%s changed: its digest is %q", name, got)
		}
	}
}
