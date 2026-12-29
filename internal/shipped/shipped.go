// Package shipped holds the shipped lists and defaults. Design 8.6, 7.1, 7.9,
// 10.3. Config adds to these lists. It never removes from them.
//
// shipped.json is the source. shipped_test.go pins each value.
package shipped

import (
	_ "embed"
	"slices"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

//go:embed shipped.json
var raw string

var data = func() *strictjson.Object {
	v, err := strictjson.Parse(raw)
	if err != nil {
		panic("shipped.json: " + err.Error())
	}
	return v.(*strictjson.Object)
}()

func list(name string) []string {
	var out []string
	for _, v := range data.Value(name).([]any) {
		out = append(out, v.(string))
	}
	return out
}

// The shipped lists. Treat them as read-only.
var (
	// The states of 7.1. `test` only when phases.test.enabled is true.
	States = list("STATES")
	// On GitHub Issues these two are not label-mapped (8.6).
	GitHubUnmappedStates = list("GITHUB_UNMAPPED_STATES")

	TrackerTypes       = list("TRACKER_TYPES")
	HostTypes          = list("HOST_TYPES")
	HarnessTypes       = list("HARNESS_TYPES")
	Frameworks         = list("FRAMEWORKS")
	Phases             = list("PHASES")
	QuestionPhases     = list("QUESTION_PHASES")
	Eagerness          = list("EAGERNESS")
	CommentAuthorNames = list("COMMENT_AUTHOR_NAMES")
	AttachModes        = list("ATTACH_MODES")
	DodFiles           = list("DOD_FILES")

	// Harness config names. A core list that config cannot shorten, and that
	// stays protected even inside a framework's doc_paths (8.6).
	CoreHarnessPaths = list("CORE_HARNESS_PATHS")
	// Paths that no agent patch may touch. It holds CoreHarnessPaths too.
	ProtectedPaths = list("SHIPPED_PROTECTED_PATHS")

	DefaultAuthors = list("DEFAULT_COMMENT_AUTHORS")

	// Interpreters, runners, shells and wrappers: no `shell(prefix:...)` entry
	// may name them (9.1). The design lists examples; this list is wider on
	// purpose. Names compare case-insensitively, without `.exe`. Any name that
	// starts with one of PrefixRefusedStems is refused too.
	PrefixRefused      = list("PREFIX_REFUSED")
	PrefixRefusedStems = list("PREFIX_REFUSED_STEMS")
	// Shell entries are an allowlist (9.1: "Shell only for exact framework
	// commands"): every shell entry names one of these framework CLIs. A prefix
	// entry also needs at least one fixed subcommand. PrefixRefused stays as a
	// second layer.
	FrameworkPrograms = list("FRAMEWORK_PROGRAMS")

	PromptPlaceholders = list("PROMPT_PLACEHOLDERS")

	// The GitHub runner's own variables. Provisional: names only, no wildcards,
	// so an unknown variable aborts the job (fail closed). Spike S4 records a
	// real runner's environment, and the host adapter (step 2) owns the list.
	RunnerVars = list("GITHUB_RUNNER_VARS")
)

func object(name string) *strictjson.Object { return data.Value(name).(*strictjson.Object) }

// The shipped maps, in file order. Copy before you change one.
//
// The framework blocks are design 10.3. Only OpenSpec has a filled block. Its
// prompts and tool lists come from spike S1 (docs/spikes/s1-openspec-prompts.md),
// tested with OpenSpec 2.0.0. A different version needs a new test first.
var (
	ForbiddenFlags  = object("SHIPPED_FORBIDDEN_FLAGS")
	ForbiddenEnv    = object("SHIPPED_FORBIDDEN_ENV")
	CapDefaults     = object("CAP_DEFAULTS")
	FrameworkBlocks = object("SHIPPED_FRAMEWORK_BLOCKS")
)

// Block returns the shipped block of a framework, or nil.
func Block(name string) *strictjson.Object {
	b, _ := FrameworkBlocks.Value(name).(*strictjson.Object)
	return b
}

// Has says whether v is a string in list.
func Has(list []string, v any) bool {
	s, ok := v.(string)
	return ok && slices.Contains(list, s)
}
