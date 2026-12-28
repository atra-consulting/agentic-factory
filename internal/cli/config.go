package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/config"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// exit ends a command with a code and one message.
type exit struct {
	code    int
	message string
}

func (e exit) Error() string { return e.message }

func invalid(message string) error { return exit{exitConfigInvalid, message} }

func loadConfig(repo string) (any, error) {
	path := filepath.Join(repo, config.Rel)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return nil, invalid(config.Rel + " is missing; run `factory init`")
	}
	cfg, err := strictjson.LoadFile(path)
	if err != nil {
		return nil, invalid(config.Rel + ": " + err.Error())
	}
	return cfg, nil
}

func check(cfg any, repo string) (config.Report, error) {
	report, err := config.Validate(cfg, repo)
	if err != nil {
		return report, invalid("the config could not be checked (" + err.Error() + ")")
	}
	return report, nil
}

func configValidate(repo string, asJSON bool, stdout io.Writer) (int, error) {
	cfg, err := loadConfig(repo)
	if err != nil {
		return 0, err
	}
	report, err := check(cfg, repo)
	if err != nil {
		return 0, err
	}
	if asJSON {
		problems := []any{}
		for _, p := range report.Problems {
			o := strictjson.NewObject()
			o.Set("path", p.Path)
			o.Set("message", p.Message)
			problems = append(problems, o)
		}
		out := strictjson.NewObject()
		out.Set("ok", report.OK())
		out.Set("problems", problems)
		out.Set("nulls", append([]string{}, report.Nulls...))
		fmt.Fprintln(stdout, strictjson.Dumps(out, strictjson.Style{Indent: true, ASCII: true}))
	} else {
		for _, p := range report.Problems {
			fmt.Fprintln(stdout, pycompat.Printable(fmt.Sprint(p)))
		}
		if report.OK() {
			fmt.Fprintf(stdout, "ok: %s passes all checks\n", config.Rel)
			if len(report.Nulls) > 0 && !report.Enabled {
				fmt.Fprintf(stdout, "note: %d required value(s) still null; allowed while `enabled` is false\n",
					len(report.Nulls))
			}
		} else {
			fmt.Fprintf(stdout, "%d problem(s)\n", len(report.Problems))
		}
	}
	if report.OK() {
		return 0, nil
	}
	return exitConfigInvalid, nil
}

func sourceFor(path string, sources map[string]string) string {
	for path != "" {
		if s, ok := sources[path]; ok {
			return s
		}
		path = path[:max(strings.LastIndex(path, "."), 0)]
	}
	return config.SourceFile
}

func configShow(repo string, effective, asJSON bool, stdout, stderr io.Writer) (int, error) {
	cfg, err := loadConfig(repo)
	if err != nil {
		return 0, err
	}
	compact := strictjson.Style{}
	if !effective {
		if asJSON {
			fmt.Fprintln(stdout, strictjson.Dumps(cfg, strictjson.Style{Indent: true}))
		} else {
			for _, leaf := range config.Flatten(cfg) {
				fmt.Fprintln(stdout, pycompat.Printable(leaf.Path+" = "+strictjson.Dumps(leaf.Value, compact)))
			}
		}
		return 0, nil
	}
	report, err := check(cfg, "")
	if err != nil {
		return 0, err
	}
	_, isObject := cfg.(*strictjson.Object)
	for _, p := range report.Problems {
		isObject = isObject && p.Path != "(root)"
	}
	if !isObject {
		return 0, invalid("the config is not an object; run `factory config validate`")
	}
	eff, sources, err := config.Effective(cfg)
	if err != nil {
		return 0, invalid("the config is too broken to fill defaults; run `factory config validate`")
	}
	if asJSON {
		rows := []any{}
		for _, leaf := range config.Flatten(eff) {
			row := strictjson.NewObject()
			row.Set("key", leaf.Path)
			row.Set("value", leaf.Value)
			row.Set("source", sourceFor(leaf.Path, sources))
			rows = append(rows, row)
		}
		fmt.Fprintln(stdout, strictjson.Dumps(rows, strictjson.Style{Indent: true}))
	} else {
		for _, leaf := range config.Flatten(eff) {
			fmt.Fprintln(stdout, pycompat.Printable(fmt.Sprintf("%s = %s  (%s)", leaf.Path,
				strictjson.Dumps(leaf.Value, compact), sourceFor(leaf.Path, sources))))
		}
	}
	if !report.OK() {
		fmt.Fprintf(stderr, "warning: the config has %d problem(s); run `factory config validate`\n",
			len(report.Problems))
	}
	return 0, nil
}
