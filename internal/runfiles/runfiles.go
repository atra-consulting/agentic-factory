// Package runfiles is factory/runfiles.py: the schemas of the `in/` and `out/`
// files and the Q&A summary (design 8.9). JSON, `"version": 1`, strict.
// Each validator returns the problems; none means valid. Documents come from
// strictjson.
package runfiles

import (
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

type check func(path string, v any, out *[]string)

type field struct {
	name     string
	required bool
	check    check
}

func req(name string, c check) field { return field{name, true, c} }
func opt(name string, c check) field { return field{name, false, c} }

func add(out *[]string, path, message string) { *out = append(*out, path+": "+message) }

func full(expr string) *regexp.Regexp {
	if expr == "" {
		return nil
	}
	return regexp.MustCompile(`\A(?:` + expr + `)\z`)
}

// str checks a non-empty string.
func str(expr string, nullable bool, what string) check {
	re := full(expr)
	if what == "" {
		what = "well-formed"
	}
	return func(path string, v any, out *[]string) {
		if v == nil && nullable {
			return
		}
		if s, ok := v.(string); !ok || s == "" {
			message := "must be a non-empty string"
			if nullable {
				message += " or null"
			}
			add(out, path, message)
		} else if re != nil && !re.MatchString(s) {
			add(out, path, "must be "+what)
		}
	}
}

func enum(values []string, nullable bool) check {
	return func(path string, v any, out *[]string) {
		if v == nil && nullable {
			return
		}
		if !shipped.Has(values, v) {
			add(out, path, "must be one of "+strings.Join(values, ", "))
		}
	}
}

func boolean(path string, v any, out *[]string) {
	if _, ok := v.(bool); !ok {
		add(out, path, "must be true or false")
	}
}

func list(item check) check {
	return func(path string, v any, out *[]string) {
		entries, ok := v.([]any)
		if !ok {
			add(out, path, "must be a list")
			return
		}
		for i, e := range entries {
			item(path+"["+strconv.Itoa(i)+"]", e, out)
		}
	}
}

func object(fields ...field) check {
	return func(path string, v any, out *[]string) { checkObject(path, v, fields, out) }
}

func checkObject(path string, v any, fields []field, out *[]string) {
	o, ok := v.(*strictjson.Object)
	if !ok {
		where := path
		if where == "" {
			where = "(root)"
		}
		add(out, where, "must be an object")
		return
	}
	dot := path
	if dot != "" {
		dot += "."
	}
	for _, key := range o.Keys {
		if !slices.ContainsFunc(fields, func(f field) bool { return f.name == key }) {
			add(out, dot+key, "unknown field")
		}
	}
	for _, f := range fields {
		value, ok := o.Get(f.name)
		if !ok {
			if f.required {
				add(out, dot+f.name, "required field is missing")
			}
			continue
		}
		f.check(dot+f.name, value, out)
	}
}

func run(doc any, fields []field) []string {
	out := []string{}
	checkObject("", doc, fields, &out)
	return out
}

func version(path string, v any, out *[]string) {
	if n, ok := v.(*big.Int); !ok || n.Cmp(big.NewInt(1)) != 0 {
		add(out, path, "must be 1")
	}
}

const (
	hex40  = `[0-9a-f]{40}`
	hex64  = `[0-9a-f]{64}`
	hex16  = `[0-9a-f]{16}`
	change = `[a-z0-9-]+`
	ts     = `[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z`

	commitWhat = "a 40-digit commit ID"
	changeWhat = "a change name ([a-z0-9-]+)"
	hashWhat   = "64 lowercase hex digits"
)

var (
	nonEmpty = str("", false, "")
	nullable = str("", true, "")

	guardFields = []field{
		req("version", version),
		req("key", nonEmpty),
		req("phase", enum(shipped.Phases, false)),
		req("run", nonEmpty),
		req("runkey", str(hex16, false, "16 lowercase hex digits")),
		req("ref", str(`[A-Za-z0-9._/-]+`, false, "a branch name")),
		req("base", str(hex40, false, commitWhat)),
		req("input", nullable),
		req("intent", str(hex40, true, commitWhat)),
		req("spec", str(hex40, true, commitWhat)),
		req("plan", str(hex40, true, commitWhat)),
		req("framework", enum(shipped.Frameworks, true)),
		req("change", str(change, true, changeWhat)),
		req("tickethash", str(hex64, false, hashWhat)),
		req("approver", nullable),
	}
)

func obj(doc any) *strictjson.Object {
	o, _ := doc.(*strictjson.Object)
	return o
}

// Guard checks in/guard.json.
func Guard(doc any) []string {
	out := run(doc, guardFields)
	if len(out) > 0 {
		return out
	}
	d := obj(doc)
	phase := d.Value("phase").(string)
	approves := phase == "plan" || phase == "build"
	if approves && d.Value("approver") == nil {
		add(&out, "approver", "required for the "+phase+" phase")
	}
	if !approves && d.Value("approver") != nil {
		add(&out, "approver", "only set for the plan and build phases")
	}
	needs := map[string][]string{"spec": {"intent"}, "plan": {"intent", "spec"},
		"build": {"intent", "spec", "plan"}, "test": {"intent", "spec", "plan"}}
	for _, name := range needs[phase] {
		if d.Value(name) == nil {
			add(&out, name, "the "+phase+" phase needs the approved "+name+" commit")
		}
	}
	if phase != "refine" && (d.Value("framework") == nil || d.Value("change") == nil) {
		add(&out, "framework, change", "required for the "+phase+" phase")
	}
	return out
}

var (
	resultKinds = []string{"assess", "questions", "assumptions", "intent", "spec", "plan", "build", "test"}
	shortID     = str(`[A-Za-z0-9_-]{1,32}`, false, "a short ID")

	question   = object(req("id", shortID), req("text", nonEmpty), req("suggested", nullable), req("blocks", nullable))
	assumption = object(req("id", shortID), req("text", nonEmpty))

	resultFields = []field{
		req("version", version),
		req("kind", enum(resultKinds, false)),
		opt("questions", list(question)),
		opt("assumptions", list(assumption)),
		opt("verdict", enum([]string{"ready", "not_ready"}, false)),
		opt("reasons", list(nonEmpty)),
		opt("change", str(change, false, changeWhat)),
		opt("reason_ids", list(str(`[a-z_]{1,32}`, false, "a reason ID"))),
	}

	// Provisional: which fields each kind needs and allows.
	resultKindFields = map[string][2][]string{
		"assess":      {{"verdict", "reasons"}, {"questions", "reason_ids"}},
		"questions":   {{"questions"}, {"assumptions"}},
		"assumptions": {{"assumptions"}, {}},
		"intent":      {{"change"}, {"assumptions"}},
		"spec":        {{"change"}, {"assumptions"}},
		"plan":        {{"change"}, {"assumptions"}},
		"build":       {{}, {"assumptions"}},
		"test":        {{}, {"assumptions"}},
	}
)

func items(d *strictjson.Object, key string) []*strictjson.Object {
	var out []*strictjson.Object
	list, _ := d.Value(key).([]any)
	for _, e := range list {
		out = append(out, obj(e))
	}
	return out
}

func filled(v any) bool {
	list, _ := v.([]any)
	return len(list) > 0
}

// Result checks out/result.json. requireBlocks: the phase eagerness is
// `blockers`.
func Result(doc any, maxQuestionChars int, requireBlocks bool) []string {
	out := run(doc, resultFields)
	if len(out) > 0 {
		return out
	}
	d := obj(doc)
	kind := d.Value("kind").(string)
	required, optional := resultKindFields[kind][0], resultKindFields[kind][1]
	for _, name := range required {
		if !d.Has(name) {
			add(&out, name, "required for kind "+kind)
		}
	}
	for _, name := range d.Keys {
		if name != "version" && name != "kind" && !slices.Contains(required, name) && !slices.Contains(optional, name) {
			add(&out, name, "not allowed for kind "+kind)
		}
	}
	ids := map[string]bool{}
	for i, q := range items(d, "questions") {
		at := "questions[" + strconv.Itoa(i) + "]."
		id := q.Value("id").(string)
		if ids[id] {
			add(&out, at+"id", "duplicate ID")
		}
		ids[id] = true
		if utf8.RuneCountInString(q.Value("text").(string)) > maxQuestionChars {
			add(&out, at+"text", "longer than "+strconv.Itoa(maxQuestionChars)+" characters")
		}
		if requireBlocks && q.Value("blocks") == nil {
			add(&out, at+"blocks", "required when eagerness is `blockers`")
		}
	}
	if kind == "questions" && !filled(d.Value("questions")) {
		add(&out, "questions", "must not be empty for kind questions")
	}
	if kind == "assess" && d.Value("verdict") == "ready" &&
		(filled(d.Value("questions")) || filled(d.Value("reasons"))) {
		out = append(out, "a ready verdict carries no questions and no reasons")
	}
	for i, a := range items(d, "assumptions") {
		id := a.Value("id").(string)
		if ids[id] {
			add(&out, "assumptions["+strconv.Itoa(i)+"].id", "duplicate ID")
		}
		ids[id] = true
	}
	return out
}

var verdictFields = []field{
	req("version", version),
	req("ok", boolean),
	req("failures", list(object(req("check", str(`[a-z0-9_.-]+`, false, "a check name")), req("detail", nonEmpty)))),
}

// Verdict checks out/verdict.json.
func Verdict(doc any) []string {
	out := run(doc, verdictFields)
	if len(out) > 0 {
		return out
	}
	d := obj(doc)
	if d.Value("ok").(bool) == filled(d.Value("failures")) {
		add(&out, "ok", "must be true exactly when failures is empty")
	}
	return out
}

var qaFields = []field{
	req("version", version),
	req("key", nonEmpty),
	req("phase", enum(shipped.Phases, false)),
	req("asked_run", nonEmpty),
	req("answers", list(object(req("id", nonEmpty), req("text", nonEmpty)))),
	req("confirms", list(nonEmpty)),
	req("localonly", list(object(req("question", nonEmpty), req("answer", nonEmpty)))),
}

// QA checks the Q&A summary outside the repo.
func QA(doc any) []string { return run(doc, qaFields) }

// text is any string, empty allowed: ticket text is data.
func text(path string, v any, out *[]string) {
	if _, ok := v.(string); !ok {
		add(out, path, "must be a string")
	}
}

var numericID = full(`[0-9]{1,20}`)

func ids(path string, v any, out *[]string) {
	list, ok := v.([]any)
	seen := map[string]bool{}
	for _, x := range list {
		s, isStr := x.(string)
		ok = ok && isStr && numericID.MatchString(s)
		seen[s] = true
	}
	if !ok {
		add(out, path, "must be a list of numeric account IDs")
	} else if len(seen) != len(list) {
		add(out, path, "has duplicates")
	}
}

var (
	ticketFields = []field{
		req("version", version),
		req("key", nonEmpty),
		req("title", text),
		req("body", text),
		req("tickethash", str(hex64, false, hashWhat)),
	}

	comment = object(
		req("id", str(`[0-9]{1,20}(-[0-9]{1,20})?`, false, "a comment ID (GitHub 123, YouTrack 4-56)")),
		req("from", enum([]string{"person", "factory"}, false)),
		req("author", str(`[0-9]{1,20}(-[0-9]{1,20})?`, false, "an account ID (GitHub 123, YouTrack 1-5)")),
		req("at", str(ts, false, "a UTC time like 2026-12-18T10:00:00Z")),
		req("edited", boolean),
		req("text", text),
	)

	commentsFields = []field{
		req("version", version),
		req("key", nonEmpty),
		req("phase", enum(shipped.Phases, false)),
		req("since", str(ts, true, "a UTC time")),
		req("comments", list(comment)),
	}

	memberName    = full(`codeowners|write|group:[A-Za-z0-9._/-]{1,100}`)
	authorsFields = []field{req("version", version), req("members", members)}
)

func members(path string, v any, out *[]string) {
	o, ok := v.(*strictjson.Object)
	if !ok {
		add(out, path, "must be an object")
		return
	}
	for _, name := range o.Keys {
		if memberName.MatchString(name) {
			ids(path+"."+name, o.Value(name), out)
		} else {
			add(out, path+"."+name, "must be codeowners, write or group:<name>")
		}
	}
}

// Ticket checks in/ticket.json.
func Ticket(doc any) []string { return run(doc, ticketFields) }

// Comments checks in/comments.json.
func Comments(doc any) []string { return run(doc, commentsFields) }

// Authors checks in/authors.json.
func Authors(doc any) []string { return run(doc, authorsFields) }
