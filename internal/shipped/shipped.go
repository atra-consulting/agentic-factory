// Package shipped holds the shipped lists and defaults (factory/shipped.py).
// shipped.json is generated: python3 -I scripts/export_shipped.py.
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
	States               = list("STATES")
	GitHubUnmappedStates = list("GITHUB_UNMAPPED_STATES")
	TrackerTypes         = list("TRACKER_TYPES")
	HostTypes            = list("HOST_TYPES")
	HarnessTypes         = list("HARNESS_TYPES")
	Frameworks           = list("FRAMEWORKS")
	Phases               = list("PHASES")
	QuestionPhases       = list("QUESTION_PHASES")
	Eagerness            = list("EAGERNESS")
	CommentAuthorNames   = list("COMMENT_AUTHOR_NAMES")
	AttachModes          = list("ATTACH_MODES")
	DodFiles             = list("DOD_FILES")
	ProtectedPaths       = list("SHIPPED_PROTECTED_PATHS")
	DefaultAuthors       = list("DEFAULT_COMMENT_AUTHORS")
	PrefixRefused        = list("PREFIX_REFUSED")
	FrameworkPrograms    = list("FRAMEWORK_PROGRAMS")
	PrefixRefusedStems   = list("PREFIX_REFUSED_STEMS")
	PromptPlaceholders   = list("PROMPT_PLACEHOLDERS")
	RunnerVars           = list("GITHUB_RUNNER_VARS") // from factory/envcheck.py
	CoreHarnessPaths     = list("CORE_HARNESS_PATHS")
)

func object(name string) *strictjson.Object { return data.Value(name).(*strictjson.Object) }

// The shipped maps, in their Python order. Copy before you change one.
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
