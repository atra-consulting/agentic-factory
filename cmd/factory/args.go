package main

import (
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// The command line behaves like the Python core's argparse where a caller can
// see it: exit codes, usage on stderr, long option prefixes, `--opt=value`.

type option struct {
	name  string // without "--"
	value bool   // takes a value
}

type command struct {
	name     string
	options  []option
	exclude  []string // options that may not come together
	min, max int      // positional arguments
	subs     []*command
}

var workdir = []option{{"workdir", true}}

func phase(name string) *command {
	return &command{name: name, max: 1, options: []option{{"no-ticket", false}, {"text", true}}}
}

var root = &command{name: "factory", options: []option{{"version", false}, {"repo", true}}, subs: []*command{
	{name: "guard", options: workdir}, {name: "fetch", options: workdir}, {name: "agent", options: workdir},
	{name: "check", options: workdir}, {name: "proxy", options: []option{{"listen", true}}},
	{name: "run-tests", options: []option{{"trial", false}, {"workdir", true}}},
	{name: "publish", options: []option{{"local", false}, {"failure", false}, {"workdir", true}},
		exclude: []string{"local", "failure"}},
	phase("refine"), phase("intent"), phase("spec"), phase("plan"), phase("build"), phase("test"),
	{name: "answer", min: 1, max: 1}, {name: "assess", min: 1, max: 1},
	{name: "init", options: []option{{"scan", false}, {"apply", true}, {"review-docs", false}}},
	{name: "doctor"},
	{name: "config", subs: []*command{
		{name: "show", options: []option{{"effective", false}, {"json", false}}},
		{name: "validate", options: []option{{"json", false}}},
		{name: "set", max: 2, options: []option{{"apply", true}, {"accept-loosening", false}}},
		{name: "framework", subs: []*command{
			{name: "add", min: 1, max: 1, options: []option{{"apply", true}, {"accept-outside", false}}},
			{name: "status"},
		}},
	}},
}}

// argparse reads a negative number as a value, not as an option.
var negativeNumber = regexp.MustCompile(`\A-(\d+|\d*\.\d+)\z`)

func looksLikeOption(arg string) bool {
	return len(arg) > 1 && arg[0] == '-' && !negativeNumber.MatchString(arg)
}

type parsed struct {
	path  []string // the command words
	flags map[string]string
}

func (p parsed) has(name string) bool { _, ok := p.flags[name]; return ok }

func (c *command) usage() string {
	line := "usage: " + c.name + " [-h]"
	for _, o := range c.options {
		line += " [--" + o.name + "]"
	}
	if len(c.subs) > 0 {
		var names []string
		for _, s := range c.subs {
			names = append(names, s.name)
		}
		line += " {" + strings.Join(names, ",") + "} ..."
	}
	return line
}

// lookup finds a long option by its name or a unique prefix of it.
func (c *command) lookup(name string) (option, error) {
	var found []option
	for _, o := range append([]option{{"help", false}}, c.options...) {
		if o.name == name {
			return o, nil
		}
		if strings.HasPrefix(o.name, name) {
			found = append(found, o)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return option{}, fmt.Errorf("unrecognized arguments: --%s", name)
	}
	var names []string
	for _, o := range found {
		names = append(names, "--"+o.name)
	}
	sort.Strings(names)
	return option{}, fmt.Errorf("ambiguous option: --%s could match %s", name, strings.Join(names, ", "))
}

// parse returns the command, or an exit code when the run ends here.
func parse(args []string, stdout, stderr io.Writer) (parsed, int, bool) {
	p := parsed{flags: map[string]string{}}
	c, name := root, root.name
	positional, onlyPositional := 0, false
	fail := func(format string, a ...any) (parsed, int, bool) {
		fmt.Fprintf(stderr, "%s\n%s: error: %s\n", c.usage(), name, fmt.Sprintf(format, a...))
		return p, exitCrash, false
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case !onlyPositional && arg == "--":
			onlyPositional = true
		case !onlyPositional && (arg == "-h" || strings.HasPrefix(arg, "--") && len(arg) > 2):
			long, value, hasValue := "help", "", false
			if arg != "-h" {
				long, value, hasValue = strings.Cut(arg[2:], "=")
			}
			o, err := c.lookup(long)
			if err != nil {
				return fail("%s", err)
			}
			if hasValue && !o.value {
				return fail("argument --%s: ignored explicit argument %q", o.name, value)
			}
			if o.value && !hasValue {
				if i+1 >= len(args) || looksLikeOption(args[i+1]) {
					return fail("argument --%s: expected one argument", o.name)
				}
				i++
				value = args[i]
			}
			switch o.name {
			case "help":
				fmt.Fprintln(stdout, c.usage())
				return p, 0, false
			case "version":
				fmt.Fprintf(stdout, "factory %s\n", version)
				return p, 0, false
			}
			for _, other := range c.exclude {
				if other != o.name && p.has(other) && slices.Contains(c.exclude, o.name) {
					return fail("argument --%s: not allowed with argument --%s", o.name, other)
				}
			}
			p.flags[o.name] = value
		case !onlyPositional && looksLikeOption(arg):
			return fail("unrecognized arguments: %s", arg)
		case len(c.subs) > 0:
			at := slices.IndexFunc(c.subs, func(s *command) bool { return s.name == arg })
			if at < 0 {
				return fail("invalid choice: %q", arg)
			}
			sub := *c.subs[at]
			name += " " + sub.name
			p.path = append(p.path, sub.name)
			sub.name = name
			c = &sub
		default:
			if positional++; positional > c.max {
				return fail("unrecognized arguments: %s", arg)
			}
		}
	}
	if len(c.subs) > 0 {
		return fail("the following arguments are required: <command>")
	}
	if positional < c.min {
		return fail("the following arguments are required")
	}
	return p, 0, true
}
