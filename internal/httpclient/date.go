package httpclient

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
)

var monthNames = []string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec",
	"january", "february", "march", "april", "may", "june", "july", "august", "september", "october",
	"november", "december"}

var dayNames = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

// zones are the names Python knows, as hhmm. Any other name counts as UTC.
var zones = map[string]int{"UT": 0, "UTC": 0, "GMT": 0, "Z": 0, "AST": -400, "ADT": -300, "EST": -500,
	"EDT": -400, "CST": -600, "CDT": -500, "MST": -700, "MDT": -600, "PST": -800, "PDT": -700}

var pyInt = regexp.MustCompile(`^[+-]?[0-9]+(?:_[0-9]+)*$`)

// number is Python's int(). A value that does not fit is no date either way.
func number(s string) (int, bool) {
	if !pyInt.MatchString(s) {
		return 0, false
	}
	n, err := strconv.Atoi(strings.ReplaceAll(s, "_", ""))
	return n, err == nil
}

// httpDate is Python's email.utils.parsedate_to_datetime as Unix time, step for
// step. It reads no time zone of this machine.
func httpDate(text string) (int64, bool) {
	data := pycompat.Fields(text)
	if len(data) == 0 {
		return 0, false
	}
	if strings.HasSuffix(data[0], ",") || slices.Contains(dayNames, strings.ToLower(data[0])) {
		data = data[1:]
	} else if i := strings.LastIndex(data[0], ","); i >= 0 {
		data[0] = data[0][i+1:]
	}
	if len(data) == 3 { // RFC 850
		if parts := strings.Split(data[0], "-"); len(parts) == 3 {
			data = append(parts, data[1:]...)
		}
	}
	if len(data) == 4 {
		s := data[3]
		i := strings.Index(s, "+")
		if i == -1 {
			i = strings.Index(s, "-")
		}
		if i > 0 {
			data = append(data[:3], s[:i], s[i:])
		} else {
			data = append(data, "")
		}
	}
	if len(data) < 5 {
		return 0, false
	}
	dd, mm, yy, tm, tz := data[0], strings.ToLower(data[1]), data[2], data[3], data[4]
	if dd == "" || mm == "" || yy == "" {
		return 0, false
	}
	if !slices.Contains(monthNames, mm) {
		dd, mm = mm, strings.ToLower(dd)
		if !slices.Contains(monthNames, mm) {
			return 0, false
		}
	}
	month := slices.Index(monthNames, mm) + 1
	if month > 12 {
		month -= 12
	}
	dd = strings.TrimSuffix(dd, ",")
	if strings.Index(yy, ":") > 0 {
		yy, tm = tm, yy
	}
	if strings.HasSuffix(yy, ",") {
		yy = strings.TrimSuffix(yy, ",")
	}
	if yy == "" {
		return 0, false
	}
	if first := []rune(yy)[0]; !unicode.IsDigit(first) && !strings.ContainsRune("\u00b2\u00b3\u00b9", first) {
		yy, tz = tz, yy
	}
	clock := strings.Split(strings.TrimSuffix(tm, ","), ":")
	if len(clock) == 1 && strings.Contains(clock[0], ".") {
		clock = strings.Split(clock[0], ".")
	}
	if len(clock) == 2 {
		clock = append(clock, "0")
	}
	if len(clock) != 3 {
		return 0, false
	}
	var v [5]int
	for i, part := range []string{yy, dd, clock[0], clock[1], clock[2]} {
		n, ok := number(part)
		if !ok {
			return 0, false
		}
		v[i] = n
	}
	year, day, hour, minute, second := v[0], v[1], v[2], v[3], v[4]
	if year < 100 {
		if year > 68 {
			year += 1900
		} else {
			year += 2000
		}
	}
	offset, known := zones[strings.ToUpper(tz)]
	if !known && pyInt.MatchString(tz) {
		n, ok := number(tz)
		if !ok {
			return 0, false
		}
		offset = n
	}
	sign := 1
	if offset < 0 {
		sign, offset = -1, -offset
	}
	// Python's datetime takes an offset under one day.
	if offset < 0 || offset/100 >= 24 {
		return 0, false
	}
	seconds := sign * (offset/100*3600 + offset%100*60)
	if year < 1 || year > 9999 || day < 1 || day > 31 || hour < 0 || hour > 23 || minute < 0 || minute > 59 ||
		second < 0 || second > 59 || seconds <= -86400 || seconds >= 86400 {
		return 0, false
	}
	when := time.Date(year, time.Month(month), day, hour, minute, second, 0, time.UTC)
	if when.Day() != day || when.Month() != time.Month(month) { // no such day
		return 0, false
	}
	return when.Unix() - int64(seconds), true
}
