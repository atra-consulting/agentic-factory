package config

import (
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// Where an effective value comes from.
const (
	SourceFile         = "file"
	sourceDefault      = "default"
	sourceShippedBlock = "framework block (shipped)"
	sourceMerged       = "default + file"
)

// keyIn is `key not in node`, negated.
func keyIn(node any, key string) bool { return contains(node, key) }

func setIn(node any, key string, v any) {
	o := object(node)
	if o == nil {
		raise("TypeError")
	}
	o.Set(key, v)
}

// setDefault is node.setdefault(key, {}).
func setDefault(node any, key string) any {
	o := object(node)
	if o == nil {
		raise("AttributeError")
	}
	if !o.Has(key) {
		o.Set(key, strictjson.NewObject())
	}
	return o.Value(key)
}

// get is node.get(key) on out.get(section, {}).
func get(out *strictjson.Object, section, key string) any {
	v, ok := out.Get(section)
	if !ok {
		return nil
	}
	if object(v) == nil {
		raise("AttributeError")
	}
	return object(v).Value(key)
}

// Effective fills the shipped defaults. It returns the config and the source
// per key path. It takes a config that is an object; other broken shapes
// give a PyError. Lists that config adds to become the union.
func Effective(value any) (out *strictjson.Object, src map[string]string, err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(PyError)
			if !ok {
				e = PyError("RuntimeError")
			}
			err = e
		}
	}()
	cfg := object(value)
	if cfg == nil {
		raise("AttributeError")
	}
	out = strictjson.Copy(cfg).(*strictjson.Object)
	src = map[string]string{}

	var markFile func(string, any)
	markFile = func(prefix string, v any) {
		if o := object(v); o.Len() > 0 {
			for _, k := range o.Keys {
				markFile(join(prefix, k), o.Value(k))
			}
		} else {
			src[prefix] = SourceFile
		}
	}
	markFile("", cfg)

	def := func(path string, v any) {
		parts := strings.Split(path, ".")
		var node any = out
		for _, part := range parts[:len(parts)-1] {
			node = setDefault(node, part)
		}
		last := parts[len(parts)-1]
		if keyIn(node, last) {
			return
		}
		setIn(node, last, strictjson.Copy(v))
		if o := object(v); o.Len() > 0 {
			for _, k := range o.Keys {
				src[join(path, k)] = sourceDefault
			}
		} else {
			src[path] = sourceDefault
		}
	}

	def("enabled", false)
	def("tracker.comment_authors", anys(shipped.DefaultAuthors))
	def("tracker.reporters", "gate1_actors")
	def("git_host.default_branch", "main")
	def("git_host.status_context", "factory/check")
	def("harness.project_config_allow", []any{})
	enabled := iterate(get(out, "frameworks", "enabled"))
	if len(enabled) > 0 {
		def("frameworks.default", enabled[0])
	}
	def("frameworks.label_prefix", "sdd-")
	for _, n := range enabled {
		switch n.(type) {
		case []any, *strictjson.Object:
			raise("TypeError")
		}
		name, _ := n.(string)
		block := shipped.Block(name)
		if block == nil {
			continue
		}
		have := setDefault(setDefault(out, "frameworks"), name)
		for _, key := range block.Keys {
			value := block.Value(key)
			merge := slices.Contains(mergedBlockMaps, key)
			if !keyIn(have, key) {
				setIn(have, key, strictjson.Copy(value))
				src["frameworks."+name+"."+key] = sourceShippedBlock
				continue
			}
			if !merge {
				continue
			}
			if object(have) == nil {
				raise("TypeError")
			}
			mine, theirs := object(object(have).Value(key)), object(value)
			if mine != nil && theirs != nil {
				merged := strictjson.Copy(mine).(*strictjson.Object)
				for _, v := range theirs.Keys {
					merged.Set(v, theirs.Value(v))
					src["frameworks."+name+"."+key+"."+v] = sourceShippedBlock
				}
				object(have).Set(key, merged)
			}
		}
	}
	for _, phase := range shipped.QuestionPhases {
		def("phases."+phase+".eagerness", "never")
		def("phases."+phase+".max_rounds", big.NewInt(2))
		def("phases."+phase+".max_questions", big.NewInt(5))
		def("phases."+phase+".topics", []any{})
	}
	def("phases.test.enabled", false)
	def("gates.four_eyes", true)
	gates, hasGates := out.Get("gates")
	if !hasGates || !contains(gates, "intent_approvers") {
		def("gates.intent_approvers", get(out, "tracker", "gate1_actors"))
	}
	def("gates.readiness_check", true)
	def("gates.readiness_file", ".factory/dod/intent.md")
	def("debug.trace", false)
	def("intake.intent_heading", "Intent")
	def("intake.spec_heading", "Spec")
	def("artifacts.tag", false)
	def("artifacts.attach", "none")
	def("artifacts.post_merge_links", false)
	for _, key := range shipped.CapDefaults.Keys {
		def("caps."+key, shipped.CapDefaults.Value(key))
	}

	filePaths := iterate(cfg.Value("protected_paths"))
	out.Set("protected_paths", unique(append(anys(shipped.ProtectedPaths), filePaths...)))
	src["protected_paths"] = sourceDefault
	if len(filePaths) > 0 {
		src["protected_paths"] = sourceMerged
	}

	fileFlags := strictjson.NewObject()
	if v := cfg.Value("forbidden_flags"); truthy(v) {
		if fileFlags = object(v); fileFlags == nil {
			raise("AttributeError")
		}
	}
	flags := strictjson.Copy(shipped.ForbiddenFlags).(*strictjson.Object)
	for _, name := range fileFlags.Keys {
		have, _ := flags.Value(name).([]any)
		entries := fileFlags.Value(name)
		// `*entries` needs something to iterate, also when it is empty.
		switch entries.(type) {
		case []any, string, *strictjson.Object:
		default:
			raise("TypeError")
		}
		flags.Set(name, unique(append(slices.Clone(have), iterate(entries)...)))
	}
	out.Set("forbidden_flags", flags)
	for _, name := range flags.Keys {
		src["forbidden_flags."+name] = sourceDefault
		if fileFlags.Has(name) {
			src["forbidden_flags."+name] = sourceMerged
		}
	}

	fileEnv := strictjson.NewObject()
	if v := cfg.Value("forbidden_env"); truthy(v) {
		if fileEnv = object(v); fileEnv == nil {
			raise("TypeError")
		}
	}
	env := strictjson.Copy(shipped.ForbiddenEnv).(*strictjson.Object)
	for _, name := range fileEnv.Keys {
		env.Set(name, fileEnv.Value(name))
	}
	out.Set("forbidden_env", env)
	for _, name := range env.Keys {
		src["forbidden_env."+name] = sourceDefault
		if fileEnv.Has(name) {
			src["forbidden_env."+name] = SourceFile
		}
	}

	delete(src, "") // container keys that only hold children
	return out, src, nil
}

// Leaf is one value with its key path.
type Leaf struct {
	Path  string
	Value any
}

// Flatten lists the leaf key paths in file order. Lists and empty objects are
// leaves.
func Flatten(value any) []Leaf {
	var out []Leaf
	var walk func(any, string)
	walk = func(v any, prefix string) {
		if o := object(v); o.Len() > 0 {
			for _, k := range o.Keys {
				walk(o.Value(k), join(prefix, k))
			}
			return
		}
		out = append(out, Leaf{prefix, v})
	}
	walk(value, "")
	return out
}

// InitProblems says what stops 13.8 from passing. Empty means `init` is
// complete. It reads the working tree.
func InitProblems(repo string) []string {
	path := filepath.Join(repo, Rel)
	if !isFile(path) {
		return []string{Rel + " is missing"}
	}
	cfg, err := strictjson.LoadFile(path)
	if err != nil {
		return []string{err.Error()}
	}
	report, err := Validate(cfg, "")
	if err != nil {
		return []string{Rel + " could not be checked: " + err.Error()}
	}
	var out []string
	if len(report.Problems) > 0 {
		out = append(out, Rel+" fails the schema ("+strconv.Itoa(len(report.Problems))+
			" problem(s); run `factory config validate`)")
	}
	if len(report.Nulls) > 0 {
		out = append(out, Rel+" still holds null values: "+strings.Join(report.Nulls, ", "))
	}
	if !object(cfg).Has("init") {
		out = append(out, Rel+" has no init block")
	}
	if !isFile(filepath.Join(repo, AssessmentRel)) {
		out = append(out, AssessmentRel+" is missing")
	}
	return out
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
