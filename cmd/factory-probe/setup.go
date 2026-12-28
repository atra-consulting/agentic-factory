package main

// The `init` and `doctor` helpers that no command shows.

import (
	"encoding/hex"
	"errors"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/assess"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/doctor"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/initcmd"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/workflow"
)

func setupOp(q request) (any, bool, error) {
	switch q.str("op") {
	case "workflow_render":
		values := map[string]any{}
		if o, ok := q.Value("values").(*strictjson.Object); ok {
			for _, k := range o.Keys {
				values[k] = o.Value(k)
			}
		}
		text, err := workflow.Render(q.str("name"), values)
		return text, true, err
	case "workflow_lint":
		report := workflow.Lint(q.str("text"), q.Value("factory") == true)
		out := strictjson.NewObject()
		out.Set("failures", append([]string{}, report.Failures...))
		out.Set("warnings", append([]string{}, report.Warnings...))
		return out, true, nil
	case "first_mismatch":
		minutes, _ := q.Value("job_minutes").(string)
		line, err := workflow.FirstMismatch(q.str("name"), q.str("text"), minutes)
		if err != nil || line == 0 {
			return nil, true, err
		}
		return line, true, nil
	case "codeowners_cover":
		out := []any{}
		for _, path := range toStrings(q.Value("paths")) {
			covered, err := doctor.CodeownersCover(q.str("text"), path)
			if err != nil {
				return nil, true, err
			}
			out = append(out, covered)
		}
		return out, true, nil
	case "udiff":
		return initcmd.ShownDiff(q.str("old"), q.str("new"), "x"), true, nil
	case "printable":
		raw, err := hex.DecodeString(q.str("hex"))
		if err != nil {
			return nil, true, errors.New("bad hex")
		}
		return pycompat.Printable(string(raw)), true, nil
	case "escape":
		raw, err := hex.DecodeString(q.str("hex"))
		if err != nil {
			return nil, true, errors.New("bad hex")
		}
		return assess.Escape(string(raw)), true, nil
	}
	return nil, false, nil
}
