// Command factory-probe is test only: it shows what no factory command shows
// yet (markers, run files, path rules), for the shared cases in
// tests/blackbox. The Python twin is tests/blackbox/probe.py. Release builds
// build ./cmd/factory only.
//
// It reads a JSON list of requests on stdin and writes a JSON list of answers:
// {"ok": value} or {"error": message}.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/config"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/dod"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/markers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pattern"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/runfiles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

type request struct{ *strictjson.Object }

func (q request) str(key string) string {
	s, _ := q.Value(key).(string)
	return s
}

func toStrings(v any) []string {
	out := []string{}
	list, _ := v.([]any)
	for _, e := range list {
		s, _ := e.(string)
		out = append(out, s)
	}
	return out
}

func object(pairs ...any) *strictjson.Object {
	o := strictjson.NewObject()
	for i := 0; i < len(pairs); i += 2 {
		o.Set(pairs[i].(string), pairs[i+1])
	}
	return o
}

func marker(m *markers.Marker) any {
	if m == nil {
		return nil
	}
	fields := strictjson.NewObject()
	for name, v := range m.Fields {
		fields.Set(name, v)
	}
	return object("kind", m.Kind, "fields", fields)
}

func dodLines(lines []dod.Line) any {
	out := []any{}
	for _, l := range lines {
		var check any
		if l.Kind == "auto" {
			check = l.Check
		}
		out = append(out, []any{l.Number, l.Kind, check, append([]string{}, l.Args...), l.Text})
	}
	return out
}

func configOp(text string) (any, error) {
	cfg, err := strictjson.Parse(text)
	if err != nil {
		return nil, err
	}
	report, err := config.Validate(cfg, "")
	if err != nil {
		return nil, errors.New("crash: " + err.Error())
	}
	problems := []string{}
	root := false
	for _, p := range report.Problems {
		problems = append(problems, p.String())
		root = root || p.Path == "(root)"
	}
	out := object("problems", problems, "nulls", append([]string{}, report.Nulls...))
	if _, ok := cfg.(*strictjson.Object); ok && !root {
		eff, sources, err := config.Effective(cfg)
		if err != nil {
			out.Set("effective", nil)
		} else {
			out.Set("effective", strictjson.Dumps(eff, strictjson.Style{Indent: true})+"\n")
			src := strictjson.NewObject()
			for k, v := range sources {
				src.Set(k, v)
			}
			out.Set("sources", src)
		}
	}
	return out, nil
}

func answerOp(q request) (any, error) {
	if v, ok, err := guardOp(q); ok {
		return v, err
	}
	if v, ok, err := setupOp(q); ok {
		return v, err
	}
	switch q.str("op") {
	case "marker_format":
		var fields []markers.Field
		o, _ := q.Value("fields").(*strictjson.Object)
		if o != nil {
			for _, name := range o.Keys {
				v := o.Value(name)
				if list, ok := v.([]any); ok {
					v = toStrings(list)
				}
				fields = append(fields, markers.Field{Name: name, Value: v})
			}
		}
		return markers.Format(q.str("kind"), fields)
	case "marker_parse":
		m, err := markers.ParseLine(q.str("line"))
		if err != nil {
			return nil, err
		}
		return marker(&m), nil
	case "marker_extract":
		m, err := markers.Extract(q.str("comment"))
		if err != nil {
			return nil, err
		}
		return marker(m), nil
	case "marker_like":
		return markers.StartsLikeMarker(q.str("line")), nil
	case "run_key":
		return markers.RunKey(q.str("key"), q.str("phase"), q.str("input"), q.str("approved")), nil
	case "ticket_hash":
		return markers.TicketHash(q.str("summary"), q.str("description")), nil
	case "files_hash":
		var files []markers.File
		list, _ := q.Value("files").([]any)
		for _, e := range list {
			f := toStrings(e)
			files = append(files, markers.File{Path: f[0], Mode: f[1], Content: []byte(f[2])})
		}
		return markers.FilesHash(files)
	case "validate":
		doc := q.Value("doc")
		if q.str("schema") == "result" {
			limit := 500
			if n, ok := q.Value("max_question_chars").(fmt.Stringer); ok {
				fmt.Sscan(n.String(), &limit)
			}
			return runfiles.Result(doc, limit, q.Value("require_blocks") == true), nil
		}
		check := map[string]func(any) []string{
			"guard": runfiles.Guard, "verdict": runfiles.Verdict, "qa": runfiles.QA, "ticket": runfiles.Ticket,
			"comments": runfiles.Comments, "authors": runfiles.Authors,
		}[q.str("schema")]
		return check(doc), nil
	case "path_match":
		var patterns []*pattern.Regex
		for _, p := range toStrings(q.Value("patterns")) {
			rx, why := pattern.Compile(p, true)
			if rx == nil {
				return nil, errors.New(why)
			}
			patterns = append(patterns, rx)
		}
		out := []any{}
		for _, path := range toStrings(q.Value("paths")) {
			out = append(out, pattern.MatchesAny(path, patterns))
		}
		return out, nil
	case "safe_relative":
		out := []any{}
		for _, path := range toStrings(q.Value("paths")) {
			out = append(out, pattern.IsSafeRelative(path))
		}
		return out, nil
	case "dod":
		lines, err := dod.Parse(q.str("text"))
		if err != nil {
			return nil, err
		}
		return dodLines(lines), nil
	case "dod_auto":
		lines, err := dod.Parse(q.str("dod"))
		if err != nil {
			return nil, err
		}
		files := toStrings(q.Value("files"))
		slices.Sort(files)
		return dod.EvaluateAuto(lines, q.str("text"), files), nil
	case "config":
		return configOp(q.str("text"))
	case "connect":
		return connect(q)
	case "tracker_key":
		return trackerKey(q)
	case "json":
		v, err := strictjson.Parse(q.str("text"))
		if err != nil {
			return nil, err
		}
		return strictjson.Dumps(v, strictjson.Style{Indent: true}) + "\n", nil
	case "shlex":
		return pycompat.ShlexSplit(q.str("text"))
	case "format_fields":
		fields, err := pycompat.FormatFields(q.str("text"))
		if err != nil {
			return nil, err
		}
		out := []any{}
		for _, f := range fields {
			var conversion any
			if f.Conversion != "" {
				conversion = f.Conversion
			}
			out = append(out, []any{f.Name, f.Spec, conversion})
		}
		return out, nil
	}
	return nil, errors.New("unknown op")
}

func answer(q request) (out *strictjson.Object) {
	defer func() {
		if r := recover(); r != nil {
			out = object("error", fmt.Sprint("crash: ", r))
		}
	}()
	v, err := answerOp(q)
	if err != nil {
		return object("error", err.Error())
	}
	return object("ok", v)
}

// readRequests takes the list apart by hand: a request may nest deeper than
// one config file may.
func readRequests(r io.Reader) ([]any, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	v, err := strictjson.Parse(string(raw))
	if err != nil {
		return nil, err
	}
	list, ok := v.([]any)
	if !ok {
		return nil, errors.New("want a list of requests")
	}
	return list, nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "cli" {
		os.Exit(runCLI(os.Args[2:]))
	}
	list, err := readRequests(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	answers := []any{}
	for _, e := range list {
		o, _ := e.(*strictjson.Object)
		answers = append(answers, answer(request{o}))
	}
	fmt.Println(strictjson.Dumps(answers, strictjson.Style{ASCII: true}))
}
