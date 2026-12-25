package intake

import "testing"

func TestExtract(t *testing.T) {
	for _, tc := range [][3]string{
		{"x\r\n## Intent ##\r\nA goal.  \r\n### Sub\r\nmore\r\n## Next\r\n", "A goal.\n### Sub\nmore", ""},
		{"## INTENT\n```\n## Next\n```\nB", "```\n## Next\n```\nB", ""},
		{"## Intent\na < 2 and c > d", "a < 2 and c > d", ""},
		{"## Intent\na < b and c > d", "", "intent_bad_content"},
		{"~~~\n## Intent\n~~~\n", "", "no_intent_section"},
		{"## Intent\nA\n# Intent\nB", "", "two_intent_sections"},
		{"## Intent\n\u3000\n", "", "empty_intent"},
		{"## Intent\n<\u00a0script>", "", "intent_bad_content"},
		{"## Intent\n</\u017fcript>", "", "intent_bad_content"},
		{"## Intent\n![a](\n//x)", "", "intent_bad_content"},
		{"## Intent\na\u00adb", "", "intent_bad_content"},
		{"## Intent\n  [AI] x", "", "intent_bad_content"},
	} {
		if section, reason := Extract(tc[0], "Intent", 100); section != tc[1] || reason != tc[2] {
			t.Errorf("Extract(%q) = %q, %q", tc[0], section, reason)
		}
	}
}
