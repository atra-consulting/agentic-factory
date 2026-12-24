// Package markers is factory/markers.py: the marker grammar, run keys and
// hashes of design 8.8.
//
//	marker = "FACTORY v1" 1*( " " field )
//	field  = name "=" value
//
// The marker is the last non-empty line of a comment and starts at column 1.
// One marker per comment. Any error stops the run.
package markers

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
)

const (
	prefix  = "FACTORY"
	version = "v1"
	empty   = "-"
)

var (
	nameRE  = regexp.MustCompile(`\A[a-z_]+\z`)
	valueRE = regexp.MustCompile(`\A(?:[A-Za-z0-9\-._~,]|%[0-9A-Fa-f]{2})+\z`)
)

func startsLine(line string) bool {
	rest, ok := strings.CutPrefix(line, prefix)
	if !ok {
		return false
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || pycompat.IsSpace(r)
}

// StartsLikeMarker says whether Extract treats this line as a marker line.
func StartsLikeMarker(line string) bool { return startsLine(pycompat.LStrip(line)) }

// Stop reasons (8.8). The refusal reasons are provisional (OQ 61).
var stopReasons = []string{
	"check_failed", "config_invalid", "transport_error", "test_failed", "crash",
	"actor_not_allowed", "label_mix", "ticket_changed", "head_changed", "marker_edited",
	"approval_void", "cap_reached", "kill_switch", "bad_transition", "not_enabled",
}

var (
	commonFields = []string{"kind", "key", "phase"}
	botFields    = []string{"run", "runkey"}
)

type kind struct {
	required, optional []string
	bot                bool
}

var kinds = map[string]kind{
	"start":       {required: []string{"attempt", "expires"}, bot: true},
	"gate1":       {required: []string{"actor", "tickethash"}, bot: true},
	"assess":      {required: []string{"verdict", "reasons"}, bot: true},
	"questions":   {required: []string{"round", "asks", "assumes"}, bot: true},
	"assumptions": {required: []string{"assumes"}, bot: true},
	"intent":      {required: []string{"commit", "base", "framework", "change", "hash", "assumes", "source"}, bot: true},
	"spec":        {required: []string{"commit", "base", "framework", "change", "hash", "assumes", "source"}, bot: true},
	"plan":        {required: []string{"commit", "base", "framework", "change", "hash", "assumes"}, bot: true},
	"gate2":       {required: []string{"commit", "approver", "auto"}, bot: true},
	"gate3":       {required: []string{"commit", "approver"}, bot: true},
	"gate4":       {required: []string{"commit", "approver"}, bot: true},
	"build":       {required: []string{"commit", "plan"}, optional: []string{"pr"}, bot: true},
	"test":        {required: []string{"commit", "build", "pr", "hash"}, bot: true},
	"stop":        {required: []string{"reason"}, bot: true},
	"local-qa":    {required: []string{"asked_run", "answers", "confirms", "localonly"}},
	"local-spec":  {required: []string{"commit"}},
	"local-plan":  {required: []string{"commit"}},
}

var resultKinds = []string{"assess", "questions", "assumptions", "intent", "spec", "plan", "build", "test", "stop"}

var listFields = []string{"reasons", "asks", "assumes", "answers", "confirms", "localonly"}

type fieldCheck struct {
	values []string
	re     *regexp.Regexp
	what   string
}

func (c fieldCheck) ok(v string) bool {
	if c.re != nil {
		return c.re.MatchString(v)
	}
	return slices.Contains(c.values, v)
}

func pat(expr, what string) fieldCheck {
	return fieldCheck{re: regexp.MustCompile(`\A(?:` + expr + `)\z`), what: what}
}

var (
	positive = pat(`[1-9][0-9]*`, "a positive whole number")
	commit   = pat(`[0-9a-f]{40}`, "a 40-digit commit ID")
	hash64   = pat(`[0-9a-f]{64}`, "64 lowercase hex digits")
	account  = pat(`[A-Za-z0-9._:@\[\]-]{1,128}`, "an account ID")
	runID    = pat(`[A-Za-z0-9._-]{1,64}`, "a run ID")

	fieldChecks = map[string]fieldCheck{
		"phase":      {values: shipped.Phases, what: "a phase name"},
		"attempt":    positive,
		"expires":    pat(`[1-9][0-9]*`, "Unix seconds"),
		"round":      positive,
		"runkey":     pat(`[0-9a-f]{16}`, "16 lowercase hex digits"),
		"tickethash": hash64,
		"hash":       hash64,
		"commit":     commit,
		"base":       commit,
		"plan":       commit,
		"build":      commit,
		"verdict":    {values: []string{"ready", "not_ready"}, what: "ready or not_ready"},
		"auto":       {values: []string{"0", "1"}, what: "0 or 1"},
		"source":     {values: []string{"ticket", "drafted"}, what: "ticket or drafted"},
		"framework":  {values: shipped.Frameworks, what: "a framework name"},
		"reason":     {values: stopReasons, what: "a known stop reason"},
		"pr":         pat(`[1-9][0-9]*`, "a pull request number"),
		"key":        pat(`[A-Za-z0-9][A-Za-z0-9._-]{0,63}`, "a ticket key"),
		"change":     pat(`[a-z0-9-]{1,64}`, "a change name ([a-z0-9-]+)"),
		"actor":      account,
		"approver":   account,
		"run":        runID,
		"asked_run":  runID,
	}
)

// Marker is a parsed marker. A field is a string or a []string.
type Marker struct {
	Kind   string
	Fields map[string]any
}

// IsResult says whether the marker ends a run key's "unprocessed" state.
func (m Marker) IsResult() bool { return slices.Contains(resultKinds, m.Kind) }

// IsBotKind says whether only the factory writes this kind.
func (m Marker) IsBotKind() bool { return kinds[m.Kind].bot }

func errf(format string, args ...any) error { return fmt.Errorf(format, args...) }

// Field is one field to format. Value is nil, a string or a []string.
type Field struct {
	Name  string
	Value any
}

func encodeScalar(v string) (string, error) {
	switch v {
	case "":
		return "", errors.New("an empty value is written as `-`; pass None")
	case empty:
		return "", errors.New("the value `-` is reserved")
	}
	// Unreserved characters stay; everything else, and the comma, is encoded.
	return pycompat.Quote(v), nil
}

func encodeValue(value any) (string, error) {
	switch v := value.(type) {
	case nil:
		return empty, nil
	case string:
		return encodeScalar(v)
	case []string:
		if len(v) == 0 {
			return empty, nil
		}
		parts := make([]string, len(v))
		for i, item := range v {
			var err error
			if parts[i], err = encodeScalar(item); err != nil {
				return "", err
			}
		}
		return strings.Join(parts, ","), nil
	}
	return "", errf("cannot encode %T", value)
}

// Format builds a marker line: kind first, then the fields as given. It
// validates the result by parsing it again.
func Format(kindName string, fields []Field) (string, error) {
	encoded, err := encodeValue(kindName)
	if err != nil {
		return "", err
	}
	parts := []string{prefix + " " + version, "kind=" + encoded}
	for _, f := range fields {
		if f.Name == "kind" {
			return "", errors.New("pass kind as its own argument")
		}
	}
	for _, f := range fields {
		if !nameRE.MatchString(f.Name) {
			return "", errf("bad field name %s", pycompat.Repr(f.Name))
		}
		if encoded, err = encodeValue(f.Value); err != nil {
			return "", err
		}
		parts = append(parts, f.Name+"="+encoded)
	}
	line := strings.Join(parts, " ")
	if _, err := ParseLine(line); err != nil {
		return "", err
	}
	return line, nil
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func unquote(raw string) []byte {
	out := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		if raw[i] == '%' && i+2 < len(raw) {
			hi, ok1 := unhex(raw[i+1])
			lo, ok2 := unhex(raw[i+2])
			if ok1 && ok2 {
				out = append(out, hi<<4|lo)
				i += 2
				continue
			}
		}
		out = append(out, raw[i])
	}
	return out
}

// decode takes only the canonical encoding, so each value has exactly one
// spelling (`%73top` is not `stop`).
func decode(raw string) (string, error) {
	b := unquote(raw)
	if !utf8.Valid(b) {
		return "", errors.New("a value is not valid UTF-8 after decoding")
	}
	value := string(b)
	if value == "" || value == empty || pycompat.Quote(value) != raw {
		return "", errf("value %s is not in canonical encoding", pycompat.Repr(pycompat.Truncate(raw, 40)))
	}
	return value, nil
}

// ParseLine reads one marker line.
func ParseLine(line string) (Marker, error) {
	var none Marker
	if line != pycompat.Strip(line) || strings.Contains(line, "\t") {
		return none, errors.New("the marker line has leading or trailing whitespace")
	}
	tokens := strings.Split(line, " ")
	if len(tokens) < 3 || tokens[0] != prefix {
		return none, errors.New("not a marker line")
	}
	if tokens[1] != version {
		return none, errf("unknown marker version %s", pycompat.Repr(tokens[1]))
	}
	raw := map[string]string{}
	var order []string
	for _, tok := range tokens[2:] {
		name, value, ok := strings.Cut(tok, "=")
		if !ok {
			return none, errf("field %s has no `=`", pycompat.Repr(tok))
		}
		if !nameRE.MatchString(name) {
			return none, errf("bad field name %s", pycompat.Repr(name))
		}
		if !valueRE.MatchString(value) {
			return none, errf("bad value for %s", name)
		}
		if _, dup := raw[name]; dup {
			return none, errf("duplicate field %s", name)
		}
		raw[name] = value
		order = append(order, name)
	}

	rawKind, ok := raw["kind"]
	if !ok {
		return none, errors.New("missing field kind")
	}
	kindName, err := decode(rawKind)
	if err != nil {
		return none, err
	}
	k, ok := kinds[kindName]
	if !ok {
		return none, errf("unknown kind %s", pycompat.Repr(kindName))
	}
	expected := slices.Concat(commonFields, k.required)
	if k.bot {
		expected = append(expected, botFields...)
	}
	for _, name := range order {
		if !slices.Contains(expected, name) && !slices.Contains(k.optional, name) {
			return none, errf("unknown field %s for kind %s", name, kindName)
		}
	}
	slices.SortFunc(expected, cmp.Compare[string])
	for _, name := range expected {
		if _, ok := raw[name]; !ok {
			return none, errf("missing field %s for kind %s", name, kindName)
		}
	}

	fields := map[string]any{}
	for _, name := range order {
		value := raw[name]
		if name == "kind" {
			continue
		}
		isList := slices.Contains(listFields, name)
		if value == empty {
			// `-` is an empty list. A scalar field is never empty.
			if !isList {
				return none, errf("field %s may not be `-`", name)
			}
			fields[name] = []string{}
			continue
		}
		if isList {
			var items []string
			for _, v := range strings.Split(value, ",") {
				item, err := decode(v)
				if err != nil {
					return none, err
				}
				items = append(items, item)
			}
			fields[name] = items
			continue
		}
		decoded, err := decode(value)
		if err != nil {
			return none, err
		}
		if check, ok := fieldChecks[name]; ok && !check.ok(decoded) {
			return none, errf("field %s must be %s", name, check.what)
		}
		fields[name] = decoded
	}
	return Marker{kindName, fields}, nil
}

// Extract finds the marker in a comment body. It returns nil when no line
// looks like a marker.
func Extract(comment string) (*Marker, error) {
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(comment, "\r\n", "\n"), "\r", "\n"), "\n")
	var candidates []int
	last := 0
	for i, line := range lines {
		if StartsLikeMarker(line) {
			candidates = append(candidates, i)
		}
		if pycompat.Strip(line) != "" {
			last = i
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	if len(candidates) > 1 {
		return nil, errors.New("more than one marker line")
	}
	at := candidates[0]
	if at != last {
		return nil, errors.New("the marker is not the last non-empty line")
	}
	if !strings.HasPrefix(lines[at], prefix) {
		return nil, errors.New("the marker does not start at column 1")
	}
	m, err := ParseLine(lines[at])
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func sum(text string) string {
	h := sha256.Sum256([]byte(text))
	return hex.EncodeToString(h[:])
}

// RunKey is the first 16 hex digits of sha256 over `key|phase|input|approved`.
// input is the newest authorized human input, or "" (`-`). approved is the
// approved commit, or "" before Gate 2.
func RunKey(key, phase, input, approved string) string {
	return sum(key + "|" + phase + "|" + cmp.Or(input, empty) + "|" + approved)[:16]
}

// NormalizeTicketText: newlines to LF, trailing whitespace off each line.
// No NFKC.
func NormalizeTicketText(text string) string {
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
	for i, line := range lines {
		lines[i] = pycompat.RStrip(line)
	}
	return strings.Join(lines, "\n")
}

// TicketHash is the hash of a ticket's summary and description.
func TicketHash(summary, description string) string {
	return sum(NormalizeTicketText(summary) + "\n\n" + NormalizeTicketText(description))
}

// File is one file of FilesHash. Mode is as Git writes it.
type File struct {
	Path, Mode string
	Content    []byte
}

// FilesHash is sha256 over `path<TAB>mode<TAB>content-sha256<LF>`, sorted by
// path bytes.
func FilesHash(files []File) (string, error) {
	type row struct{ path, line string }
	var rows []row
	for _, f := range files {
		if strings.ContainsAny(f.Path, "\t\n") {
			return "", errf("path %s holds a tab or newline", pycompat.Repr(f.Path))
		}
		if f.Mode != "100644" && f.Mode != "100755" {
			return "", errf("mode %s is not a regular file mode", pycompat.Repr(f.Mode))
		}
		content := sha256.Sum256(f.Content)
		rows = append(rows, row{f.Path, f.Path + "\t" + f.Mode + "\t" + hex.EncodeToString(content[:]) + "\n"})
	}
	slices.SortStableFunc(rows, func(a, b row) int { return cmp.Compare(a.path, b.path) })
	var text strings.Builder
	for i, r := range rows {
		if i > 0 && rows[i-1].path == r.path {
			return "", errors.New("a path appears twice")
		}
		text.WriteString(r.line)
	}
	return sum(text.String()), nil
}
