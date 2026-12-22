import hashlib
import unittest

from factory import markers
from factory.markers import MarkerError

C40 = "a" * 40
H64 = "b" * 64


def spec_fields(**over):
    f = {"key": "123", "phase": "spec", "run": "999", "runkey": "0123456789abcdef",
         "commit": C40, "base": C40, "framework": "openspec", "change": "t-123",
         "hash": H64, "assumes": ["A1", "A2"], "source": "drafted"}
    f.update(over)
    return f


class FormatParseTest(unittest.TestCase):
    def test_round_trip(self):
        line = markers.format_marker("spec", spec_fields())
        m = markers.parse_line(line)
        self.assertEqual(m.kind, "spec")
        self.assertEqual(m.get("assumes"), ["A1", "A2"])
        self.assertTrue(line.startswith("FACTORY v1 kind=spec "))

    def test_empty_list_is_dash(self):
        line = markers.format_marker("spec", spec_fields(assumes=[]))
        self.assertIn(" assumes=- ", line + " ")
        self.assertEqual(markers.parse_line(line).get("assumes"), [])

    def test_percent_encoding(self):
        line = markers.format_marker("assess", {"key": "ABC-1", "phase": "intent", "run": "1",
                                                "runkey": "0123456789abcdef", "verdict": "not_ready",
                                                "reasons": ["a b,c/é"]})
        self.assertEqual(line.split("reasons=")[1], "a%20b%2Cc%2F%C3%A9")
        self.assertEqual(markers.parse_line(line).get("reasons"), ["a b,c/é"])

    def test_canonical_encoding_only(self):
        good = markers.format_marker("stop", {"key": "A-1", "phase": "spec", "run": "1",
                                              "runkey": "0123456789abcdef", "reason": "crash"})
        for bad in (good.replace("kind=stop", "kind=%73top"),
                    good.replace("reason=crash", "reason=cr%61sh")):
            with self.assertRaises(MarkerError, msg=bad):
                markers.parse_line(bad)
        reasons = markers.format_marker("assess", {"key": "A-1", "phase": "intent", "run": "1",
                                                   "runkey": "0123456789abcdef", "verdict": "ready",
                                                   "reasons": ["a b"]})
        with self.assertRaises(MarkerError):
            markers.parse_line(reasons.replace("a%20b", "a%2fb"))

    def test_scalar_dash_refused(self):
        stop = "FACTORY v1 kind=stop key=A-1 phase=spec run=1 runkey=0123456789abcdef reason=-"
        with self.assertRaises(MarkerError):
            markers.parse_line(stop)
        gate2 = (f"FACTORY v1 kind=gate2 key=A-1 phase=spec run=1 runkey=0123456789abcdef "
                 f"commit={C40} approver=- auto=-")
        with self.assertRaises(MarkerError):
            markers.parse_line(gate2)

    def test_key_change_actor_checked(self):
        for field, value in (("change", "..%2F..%2Fetc"), ("key", "A%0A1"), ("change", "T-1")):
            line = markers.format_marker("spec", spec_fields()).replace(
                f"{field}={spec_fields()[field]}", f"{field}={value}")
            with self.assertRaises(MarkerError, msg=value):
                markers.parse_line(line)

    def test_list_items_with_commas(self):
        line = markers.format_marker("assess", {"key": "1", "phase": "intent", "run": "1",
                                                "runkey": "0123456789abcdef", "verdict": "not_ready",
                                                "reasons": ["no goal, no why", "too long"]})
        self.assertEqual(markers.parse_line(line).get("reasons"), ["no goal, no why", "too long"])

    def test_reserved_dash_refused(self):
        with self.assertRaises(MarkerError):
            markers.format_marker("spec", spec_fields(change="-"))

    def test_build_pr_optional(self):
        base = {"key": "1", "phase": "build", "run": "1", "runkey": "0123456789abcdef",
                "commit": C40, "plan": C40}
        markers.parse_line(markers.format_marker("build", base))
        markers.parse_line(markers.format_marker("build", {**base, "pr": "17"}))

    def test_person_kind_has_no_run(self):
        line = markers.format_marker("local-spec", {"key": "1", "phase": "spec", "commit": C40})
        self.assertFalse(markers.parse_line(line).is_bot_kind)
        with self.assertRaises(MarkerError):
            markers.format_marker("local-spec", {"key": "1", "phase": "spec", "commit": C40, "run": "1"})


class StrictParseTest(unittest.TestCase):
    def good(self):
        return markers.format_marker("spec", spec_fields())

    def test_unknown_version(self):
        with self.assertRaises(MarkerError):
            markers.parse_line(self.good().replace("v1", "v2", 1))

    def test_unknown_kind(self):
        with self.assertRaises(MarkerError):
            markers.parse_line(self.good().replace("kind=spec", "kind=approve"))

    def test_missing_field(self):
        with self.assertRaises(MarkerError):
            markers.parse_line(self.good().replace(" source=drafted", ""))

    def test_unknown_field(self):
        with self.assertRaises(MarkerError):
            markers.parse_line(self.good() + " extra=1")

    def test_duplicate_field(self):
        with self.assertRaises(MarkerError):
            markers.parse_line(self.good() + " source=ticket")

    def test_bad_characters(self):
        for bad in ("t+123", "t/123", "t%zz", "", "t%ff"):
            with self.assertRaises(MarkerError, msg=bad):
                markers.parse_line(self.good().replace("change=t-123", f"change={bad}"))

    def test_field_formats(self):
        for field, value in (("commit", "abc"), ("runkey", "XYZ"), ("source", "copied"),
                             ("framework", "kiro"), ("phase", "deploy")):
            with self.assertRaises(MarkerError, msg=field):
                markers.format_marker("spec", spec_fields(**{field: value}))

    def test_stop_reason_from_fixed_list(self):
        base = {"key": "1", "phase": "build", "run": "1", "runkey": "0123456789abcdef"}
        markers.format_marker("stop", {**base, "reason": "check_failed"})
        with self.assertRaises(MarkerError):
            markers.format_marker("stop", {**base, "reason": "because%20I%20said%20so"})

    def test_required_scalar_cannot_be_dash(self):
        with self.assertRaises(MarkerError):
            markers.parse_line(self.good().replace("commit=" + C40, "commit=-"))

    def test_whitespace(self):
        with self.assertRaises(MarkerError):
            markers.parse_line(" " + self.good())
        with self.assertRaises(MarkerError):
            markers.parse_line(self.good().replace(" ", "  ", 1))


class ExtractTest(unittest.TestCase):
    def line(self):
        return markers.format_marker("spec", spec_fields())

    def test_last_line(self):
        m = markers.extract(f"[AI] Spec ready.\n\nLinks...\n{self.line()}\n\n")
        self.assertEqual(m.kind, "spec")

    def test_no_marker(self):
        self.assertIsNone(markers.extract("[Human] looks good"))

    def test_not_last(self):
        with self.assertRaises(MarkerError):
            markers.extract(f"{self.line()}\nmore text")

    def test_two_markers(self):
        with self.assertRaises(MarkerError):
            markers.extract(f"{self.line()}\n{self.line()}")

    def test_indented(self):
        with self.assertRaises(MarkerError):
            markers.extract(f"text\n  {self.line()}")

    def test_crlf(self):
        self.assertEqual(markers.extract(f"text\r\n{self.line()}\r\n").kind, "spec")


class HashTest(unittest.TestCase):
    def test_run_key(self):
        expect = hashlib.sha256(b"123|spec|-|" + C40.encode()).hexdigest()[:16]
        self.assertEqual(markers.run_key("123", "spec", None, C40), expect)
        expect = hashlib.sha256(b"123|intent|IC_9|").hexdigest()[:16]
        self.assertEqual(markers.run_key("123", "intent", "IC_9", None), expect)

    def test_ticket_hash_normalizes(self):
        a = markers.ticket_hash("Title  ", "line one \r\nline two\t\r\n")
        b = markers.ticket_hash("Title", "line one\nline two\n")
        self.assertEqual(a, b)
        expect = hashlib.sha256(b"Title\n\nline one\nline two\n").hexdigest()
        self.assertEqual(a, expect)

    def test_ticket_hash_no_unicode_normalization(self):
        self.assertNotEqual(markers.ticket_hash("e\u0301", ""), markers.ticket_hash("\u00e9", ""))

    def test_files_hash_order_independent(self):
        files = [("b.md", "100644", b"two"), ("a.md", "100644", b"one")]
        self.assertEqual(markers.files_hash(files), markers.files_hash(list(reversed(files))))
        rows = "".join(f"{p}\t{m}\t{hashlib.sha256(c).hexdigest()}\n" for p, m, c in sorted(files))
        self.assertEqual(markers.files_hash(files), hashlib.sha256(rows.encode()).hexdigest())

    def test_files_hash_mode_matters(self):
        self.assertNotEqual(markers.files_hash([("a", "100644", b"x")]),
                            markers.files_hash([("a", "100755", b"x")]))

    def test_files_hash_refuses_bad_input(self):
        for files in ([("a\tb", "100644", b"")], [("a", "120000", b"")],
                      [("a", "100644", b""), ("a", "100644", b"")]):
            with self.assertRaises(ValueError):
                markers.files_hash(files)


if __name__ == "__main__":
    unittest.main()
