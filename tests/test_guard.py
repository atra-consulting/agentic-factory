"""Guard tests: each transition-table row in the slice gets a pass and a fail case."""

import hashlib
import unittest

from dataclasses import replace

from factory import config, guard, markers, runfiles
from factory.exits import Exit
from factory.guard import Comment, Commit, LabelEvent, PullRequest, Snapshot
from tests.helpers import slice_config

BOT = "41898282"
GATE1 = "1001"       # gate1 actor, intent approver, spec approver
SPEC2 = "1003"       # spec approver
PLAN1 = "1002"       # plan approver, also a gate1 actor
PLAN2 = "1004"       # plan approver
STRANGER = "9999"
KEY = "123"
TITLE, BODY = "Health endpoint", "## Intent\n\nOps need a /health endpoint, so load balancers can check the app.\n"
BASE = "0" * 40
INTENT_C, SPEC_C, PLAN_C = "1" * 40, "2" * 40, "3" * 40
CHANGE = "123"
LBL = slice_config()["tracker"]["states"]


def h(sha: str) -> str:
    return hashlib.sha256(sha.encode()).hexdigest()


class Story:
    """Builds a ticket history step by step, one second per event."""

    def __init__(self, cfg=None):
        cfg = cfg or slice_config()
        self.cfg, _ = config.effective(cfg)
        self.t = 1_000_000
        self.events: list[LabelEvent] = []
        self.comments: list[Comment] = []
        self.labels: set[str] = set()
        self.commits: dict[str, Commit] = {}
        self.head = None
        self.n = 0
        self.title, self.body = TITLE, BODY
        self.body_edited_at = None
        self.pr = None
        self.issue_open = True

    def tick(self) -> int:
        self.t += 1
        self.n += 1
        return self.t

    def move(self, state, actor, bot=False, keep=False):
        at = self.tick()
        if not keep:
            for lb in list(self.labels):
                self.labels.discard(lb)
                self.events.append(LabelEvent(f"e{self.n}r{lb}", actor, bot, lb, False, at))
        if state is not None:
            self.labels.add(LBL[state])
            self.events.append(LabelEvent(f"e{self.n}", actor, bot, LBL[state], True, at))
        return self

    def unstop(self, actor):
        at = self.tick()
        self.labels.discard(LBL["stopped"])
        self.events.append(LabelEvent(f"e{self.n}", actor, False, LBL["stopped"], False, at))
        return self

    def bot(self, kind, edited=False, **fields):
        base = {"key": KEY, "phase": fields.pop("phase", "intent"), "run": "r1",
                "runkey": fields.pop("runkey", "0123456789abcdef")}
        line = markers.format_marker(kind, base | fields)
        self.comments.append(Comment(f"c{self.tick()}", BOT, True, f"[AI] text\n\n{line}", self.t, edited))
        return self

    def human(self, author=GATE1, body="[Human] please change X", edited=False):
        self.comments.append(Comment(f"c{self.tick()}", author, False, body, self.t, edited))
        return self

    def gate1(self, actor=GATE1):
        self.move("intent", actor)
        return self.bot("gate1", actor=actor, tickethash=markers.ticket_hash(self.title, self.body))

    def doc(self, kind, commit, parent, added, source=None, phase=None):
        self.commits[commit] = Commit(commit, (parent,), tuple(added))
        self.head = commit
        fields = {"commit": commit, "base": BASE, "framework": "openspec", "change": CHANGE,
                  "hash": h(commit), "assumes": []}
        if source:
            fields["source"] = source
        return self.bot(kind, phase=phase or kind, **fields)

    def intent_doc(self, source="drafted"):
        return self.doc("intent", INTENT_C, BASE, [f"openspec/changes/{CHANGE}/intent.md"], source=source)

    def spec_doc(self):
        return self.doc("spec", SPEC_C, INTENT_C, [f"openspec/changes/{CHANGE}/proposal.md",
                                                   f"openspec/changes/{CHANGE}/specs/health/spec.md"],
                        source="drafted")

    def plan_doc(self):
        return self.doc("plan", PLAN_C, SPEC_C, [f"openspec/changes/{CHANGE}/tasks.md"])

    def snap(self, **over) -> Snapshot:
        kw = dict(key=KEY, run_id="r2", ref="main", now=self.t + 10, config=self.cfg,
                  title=self.title, body=self.body, reporter=GATE1, issue_open=self.issue_open,
                  labels=frozenset(self.labels), body_edited_at=self.body_edited_at,
                  label_events=tuple(self.events), comments=tuple(self.comments),
                  branch_head=self.head, commits=dict(self.commits),
                  on_default_branch=frozenset({BASE}),
                  files_hashes={c: h(c) for c in self.commits}, pr=self.pr, default_head=BASE)
        kw.update(over)
        return Snapshot(**kw)

    def decide(self, **over) -> guard.Decision:
        return guard.decide(self.snap(**over))

    # common histories
    def at_intent_review(self):
        self.gate1().bot("start", attempt="1", expires=str(self.t + 99999))
        self.intent_doc().move("intent_review", BOT, bot=True)
        return self

    def at_spec_review(self):
        self.at_intent_review()
        self.move("spec", GATE1)
        self.bot("gate2", phase="spec", commit=INTENT_C, approver=GATE1, auto="0")
        self.spec_doc().move("spec_review", BOT, bot=True)
        return self

    def at_plan_review(self):
        self.at_spec_review()
        self.move("plan", SPEC2)
        self.bot("gate3", phase="plan", commit=SPEC_C, approver=SPEC2)
        self.plan_doc().move("plan_review", BOT, bot=True)
        return self


def actions(d):
    return [(a.kind, a.marker_kind or a.state) for a in d.actions]


class StopSurvivesCommentChangesTest(unittest.TestCase):
    """ADR-0041: the label history is a second record of a stop."""

    def stopped_then_moved_back(self):
        s = Story().at_spec_review().bot("stop", phase="spec", reason="check_failed")
        s.move("stopped", BOT, bot=True)
        s.move("spec_review", STRANGER).human()
        return s

    def assert_ignored(self, d):
        self.assertEqual((d.outcome, d.exit_code, d.actions), ("ignore", Exit.IGNORED, ()), d.reason)

    def test_intact_edited_and_deleted_stop_comment(self):
        s = self.stopped_then_moved_back()
        self.assert_ignored(s.decide())
        i = next(i for i, c in enumerate(s.comments) if c.author == BOT and (m := markers.extract(c.body)) and m.kind == "stop")
        stop = s.comments[i]
        s.comments[i] = replace(stop, body="[AI] ok", edited=True)
        self.assert_ignored(s.decide())
        del s.comments[i]
        self.assert_ignored(s.decide())

    def test_a_stop_by_hand_holds(self):
        s = Story().at_spec_review().move("stopped", STRANGER)
        s.move("spec_review", STRANGER).human()
        self.assert_ignored(s.decide())

    def test_gate1_reset_ends_it(self):
        s = self.stopped_then_moved_back().move("stopped", GATE1)
        s.unstop(GATE1)
        s.move("intent", GATE1)
        self.assertEqual(s.decide().outcome, "run")

    def test_order_counts_not_the_second(self):
        s = Story().move("stopped", BOT, bot=True)
        s.unstop(GATE1)
        s.move("intent", GATE1)
        same = [replace(e, at=s.t) for e in s.events]
        self.assertEqual(s.decide(label_events=tuple(same)).outcome, "run")
        again = same + [replace(same[0], id="again")]
        self.assert_ignored(s.decide(label_events=tuple(again), labels=frozenset({LBL["intent"]})))

    def test_edited_bot_comment_without_marker(self):
        s = Story().at_spec_review().human()
        s.comments.append(Comment("cx", BOT, True, "[AI] ok", s.tick(), True))
        d = s.decide()
        self.assertEqual(d.outcome, "refuse", d.reason)
        self.assertIn("marker_edited", d.reason)
        s.labels.clear()
        self.assert_ignored(s.decide())

    def test_a_label_in_another_case_is_the_same_label(self):
        s = Story().move("intent", GATE1).move("stopped", BOT, bot=True).move("intent", STRANGER)
        events = [replace(e, label=e.label.upper()) if e.label == LBL["stopped"] else e for e in s.events]
        self.assert_ignored(s.decide(label_events=tuple(events)))

    def test_a_reset_with_a_label_in_another_case(self):
        s = Story().move("intent", GATE1).move("stopped", BOT, bot=True)
        s.unstop(GATE1)
        s.move("intent", GATE1)
        events = [replace(e, label=e.label.upper()) if e.label == LBL["stopped"] else e for e in s.events]
        self.assertEqual(s.decide(label_events=tuple(events)).outcome, "run")

    def test_a_closed_ticket_gets_no_stop_for_an_unknown_label(self):
        s = self.stopped_then_moved_back()
        s.labels.add("factory:zzz")
        s.issue_open = False
        self.assert_ignored(s.decide())

    def test_history_comes_before_an_unknown_label(self):
        s = self.stopped_then_moved_back()
        s.labels.add("factory:zzz")
        self.assert_ignored(s.decide())

    def test_reverify_sees_the_history(self):
        s = Story().gate1()
        doc = s.decide().guard_file
        s.move("stopped", STRANGER).move("intent", BOT, bot=True)
        self.assertTrue(any("stopped label" in p for p in guard.reverify(s.snap(), doc)))


class BasicsTest(unittest.TestCase):
    def test_disabled_is_ignored(self):
        cfg = slice_config()
        cfg["enabled"] = False
        d = Story(cfg).gate1().decide()
        self.assertEqual((d.outcome, d.exit_code), ("ignore", Exit.IGNORED))

    def test_wrong_ref_refused_without_post(self):
        d = Story().gate1().decide(ref="feature")
        self.assertEqual((d.outcome, d.actions), ("refuse", ()))

    def test_bad_key(self):
        d = Story().decide(key="ABC-1")
        self.assertEqual(d.exit_code, Exit.REFUSED)

    def test_closed_and_stopped_and_backlog_ignored(self):
        self.assertEqual(Story().move("intent", GATE1).decide(issue_open=False).outcome, "ignore")
        self.assertEqual(Story().move("stopped", GATE1).decide().outcome, "ignore")
        self.assertEqual(Story().decide().outcome, "ignore")

    def test_unknown_factory_label(self):
        s = Story()
        s.labels.add("factory:deploy")
        d = s.decide()
        self.assertEqual(d.outcome, "refuse")
        self.assertIn(("set_state", "stopped"), actions(d))

    def test_label_mix(self):
        s = Story().move("intent", GATE1).move("plan", GATE1, keep=True)
        d = s.decide()
        self.assertEqual(d.outcome, "refuse")
        self.assertIn("label_mix", d.reason)

    def test_change_name(self):
        self.assertEqual(guard.change_name("ABC-12"), "abc-12")
        self.assertEqual(guard.change_name("123"), "123")


class Gate1Test(unittest.TestCase):
    def test_pass(self):
        d = Story().move("intent", GATE1).decide()
        self.assertEqual((d.outcome, d.phase), ("run", "intent"))
        self.assertEqual(actions(d), [("post_marker", "gate1"), ("post_marker", "start")])
        self.assertEqual(d.actions[0].fields["actor"], GATE1)
        self.assertEqual(runfiles.validate_guard(dict(d.guard_file)), [])
        self.assertEqual(d.guard_file["base"], BASE)
        self.assertEqual(d.guard_file["ref"], "main")  # the workflow's ref, not the factory branch

    def test_markers_render(self):
        d = Story().move("intent", GATE1).decide()
        for a in d.actions:
            markers.parse_line(markers.format_marker(a.marker_kind, dict(a.fields)))

    def test_actor_not_allowed(self):
        d = Story().move("intent", STRANGER).decide()
        self.assertEqual(d.outcome, "refuse")
        self.assertIn("actor_not_allowed", d.reason)
        self.assertEqual(actions(d), [("set_state", "stopped"), ("post_marker", "stop")])

    def test_bot_cannot_pass(self):
        self.assertEqual(Story().move("intent", BOT, bot=True).decide().outcome, "refuse")

    def test_reporter_not_allowed(self):
        self.assertEqual(Story().move("intent", GATE1).decide(reporter=STRANGER).outcome, "refuse")

    def test_group_actor_resolved_from_snapshot(self):
        cfg = slice_config()
        cfg["tracker"]["gate1_actors"] = "group:org/requesters"
        s = Story(cfg).move("intent", STRANGER)
        self.assertEqual(s.decide(group_members={"group:org/requesters": frozenset({STRANGER})},
                                  reporter=STRANGER).outcome, "run")
        self.assertEqual(s.decide(reporter=STRANGER).outcome, "refuse")  # unknown group fails closed

    def test_ticket_changed_after_gate1(self):
        s = Story().gate1()
        s.body = BODY + "more"
        d = s.decide()
        self.assertIn("ticket_changed", d.reason)


class IntentPhaseTest(unittest.TestCase):
    def test_live_lock_ignored(self):
        s = Story().gate1()
        rk = guard._Ctx(s.snap()).run_key("intent", approved="")
        s.bot("start", runkey=rk, attempt="1", expires=str(s.t + 9999))
        self.assertEqual(s.decide().outcome, "ignore")

    def test_expired_start_reruns(self):
        s = Story().gate1()
        rk = guard._Ctx(s.snap()).run_key("intent", approved="")
        s.bot("start", runkey=rk, attempt="1", expires=str(s.t - 1))
        d = s.decide()
        self.assertEqual(d.outcome, "run")
        self.assertEqual(d.actions[-1].fields["attempt"], "2")

    def test_finish_move_after_result(self):
        s = Story().gate1()
        rk = guard._Ctx(s.snap()).run_key("intent", approved="")
        s.bot("questions", runkey=rk, round="1", asks=["Q1"], assumes=[])
        d = s.decide()
        self.assertEqual((d.outcome, actions(d)), ("move", [("set_state", "intent_waiting")]))

    def test_waiting_resumes_on_comment(self):
        s = Story().gate1().bot("questions", round="1", asks=["Q1"], assumes=[]).move("intent_waiting", BOT, bot=True)
        self.assertEqual(s.decide().outcome, "ignore")
        s.human(GATE1, "[Human] all users")
        d = s.decide()
        self.assertEqual(d.outcome, "run")
        self.assertEqual(actions(d)[0], ("set_state", "intent"))

    def test_comment_by_non_author_ignored(self):
        s = Story().gate1().bot("questions", round="1", asks=["Q1"], assumes=[]).move("intent_waiting", BOT, bot=True)
        s.human(STRANGER, "[Human] do it my way")
        self.assertEqual(s.decide().outcome, "ignore")

    def test_review_comment_sends_back(self):
        s = Story().at_intent_review().human(GATE1)
        d = s.decide()
        self.assertEqual((d.outcome, d.phase, actions(d)[0]), ("run", "intent", ("set_state", "intent")))


class Gate2Test(unittest.TestCase):
    def test_manual_pass(self):
        s = Story().at_intent_review().move("spec", GATE1)
        d = s.decide()
        self.assertEqual((d.outcome, d.phase), ("run", "spec"), d.reason)
        g = d.actions[0]
        self.assertEqual((g.marker_kind, g.fields["auto"], g.fields["approver"]), ("gate2", "0", GATE1))
        self.assertEqual(runfiles.validate_guard(dict(d.guard_file)), [])
        self.assertEqual(d.guard_file["intent"], INTENT_C)

    def test_non_approver(self):
        d = Story().at_intent_review().move("spec", SPEC2).decide()
        self.assertIn("actor_not_allowed", d.reason)

    def test_comment_between_marker_and_move_voids(self):
        s = Story().at_intent_review().human(GATE1).move("spec", GATE1)
        d = s.decide()
        self.assertEqual((d.outcome, d.phase, actions(d)[0]), ("run", "intent", ("set_state", "intent")))

    def test_head_moved(self):
        s = Story().at_intent_review().move("spec", GATE1)
        d = s.decide(branch_head="f" * 40)
        self.assertIn("head_changed", d.reason)

    def test_hash_mismatch(self):
        s = Story().at_intent_review().move("spec", GATE1)
        d = s.decide(files_hashes={INTENT_C: "0" * 64})
        self.assertIn("head_changed", d.reason)

    def test_intent_commit_with_extra_file(self):
        s = Story().at_intent_review().move("spec", GATE1)
        s.commits[INTENT_C] = Commit(INTENT_C, (BASE,), (f"openspec/changes/{CHANGE}/intent.md", "src/app.py"))
        self.assertIn("head_changed", s.decide().reason)

    def test_base_not_on_default_branch(self):
        s = Story().at_intent_review().move("spec", GATE1)
        self.assertIn("head_changed", s.decide(on_default_branch=frozenset()).reason)


class AutoGate2Test(unittest.TestCase):
    def story(self, gate1_actor=GATE1, cfg=None):
        s = Story(cfg).gate1(gate1_actor)
        s.bot("assess", verdict="ready", reasons=[])
        s.intent_doc(source="ticket")
        s.move("spec", BOT, bot=True)
        return s

    def test_pass(self):
        d = self.story().decide()
        self.assertEqual((d.outcome, d.phase), ("run", "spec"), d.reason)
        g = d.actions[0]
        self.assertEqual((g.marker_kind, g.fields["auto"], g.fields["approver"]), ("gate2", "1", GATE1))

    def test_gate1_actor_not_intent_approver(self):
        d = self.story(gate1_actor=PLAN1).decide(reporter=PLAN1)
        self.assertIn("approval_void", d.reason)

    def test_comment_after_gate1(self):
        s = Story().gate1()
        s.human(GATE1, "[Human] wait")
        s.bot("assess", verdict="ready", reasons=[])
        s.intent_doc(source="ticket").move("spec", BOT, bot=True)
        self.assertIn("approval_void", s.decide().reason)

    def test_description_edited(self):
        s = self.story()
        s.body_edited_at = s.t
        self.assertIn("approval_void", s.decide().reason)

    def test_not_ready(self):
        s = Story().gate1()
        s.bot("assess", verdict="not_ready", reasons=["vague"])
        s.intent_doc(source="ticket").move("spec", BOT, bot=True)
        self.assertIn("approval_void", s.decide().reason)

    def test_drafted_intent_cannot_auto_pass(self):
        s = Story().gate1()
        s.bot("assess", verdict="ready", reasons=[])
        s.intent_doc(source="drafted").move("spec", BOT, bot=True)
        self.assertIn("approval_void", s.decide().reason)

    def test_publish_result_finishes_move_to_spec(self):
        s = Story().gate1()
        rk = guard._Ctx(s.snap()).run_key("intent", approved="")
        s.bot("assess", verdict="ready", reasons=[], runkey=rk)
        s.doc("intent", INTENT_C, BASE, [f"openspec/changes/{CHANGE}/intent.md"], source="ticket")
        # The intent marker carries the run key of the intent run.
        s.comments[-1] = Comment(s.comments[-1].id, BOT, True, s.comments[-1].body.replace(
            "runkey=0123456789abcdef", f"runkey={rk}"), s.comments[-1].at, False)
        d = s.decide()
        self.assertEqual((d.outcome, actions(d)), ("move", [("set_state", "spec")]))


class Gate3And4Test(unittest.TestCase):
    def test_gate3_pass(self):
        d = Story().at_spec_review().move("plan", SPEC2).decide()
        self.assertEqual((d.outcome, d.phase), ("run", "plan"), d.reason)
        self.assertEqual(d.actions[0].marker_kind, "gate3")
        self.assertEqual(runfiles.validate_guard(dict(d.guard_file)), [])
        self.assertEqual(d.guard_file["spec"], SPEC_C)
        self.assertEqual(d.guard_file["approver"], SPEC2)

    def test_gate3_wrong_actor(self):
        self.assertIn("actor_not_allowed", Story().at_spec_review().move("plan", PLAN2).decide().reason)

    def test_gate3_needs_review_state(self):
        s = Story().at_intent_review().move("spec", GATE1)
        s.bot("gate2", phase="spec", commit=INTENT_C, approver=GATE1, auto="0")
        s.spec_doc().move("plan", SPEC2)  # skipped spec review
        self.assertIn("bad_transition", s.decide().reason)

    def test_spec_commit_adds_plan_file(self):
        s = Story().at_spec_review().move("plan", SPEC2)
        s.commits[SPEC_C] = Commit(SPEC_C, (INTENT_C,), (f"openspec/changes/{CHANGE}/proposal.md",
                                                          f"openspec/changes/{CHANGE}/tasks.md"))
        self.assertIn("head_changed", s.decide().reason)

    def test_gate4_pass(self):
        d = Story().at_plan_review().move("build", PLAN2).decide()
        self.assertEqual((d.outcome, d.phase), ("run", "build"), d.reason)
        self.assertEqual(d.actions[0].marker_kind, "gate4")
        self.assertEqual(runfiles.validate_guard(dict(d.guard_file)), [])
        self.assertEqual(d.guard_file["plan"], PLAN_C)

    def test_gate4_four_eyes(self):
        cfg = slice_config()
        cfg["gates"]["plan_approvers"] = "users:1003,1004"
        d = Story(cfg).at_plan_review().move("build", SPEC2).decide()
        self.assertIn("four eyes", d.reason)

    def test_gate4_four_eyes_off(self):
        cfg = slice_config()
        cfg["gates"]["plan_approvers"] = "users:1003,1004"
        cfg["gates"]["four_eyes"] = False
        cfg["gates"]["risk_acceptance"] = {"who": "lead", "date": "2026-12-18", "reason": "small team"}
        d = Story(cfg).at_plan_review().move("build", SPEC2).decide()
        self.assertEqual(d.outcome, "run", d.reason)

    def test_gate4_gate1_actor_is_not_plan_approver(self):
        cfg = slice_config()
        cfg["gates"]["plan_approvers"] = "users:1001,1004"
        d = Story(cfg).at_plan_review().move("build", GATE1).decide()
        self.assertIn("four eyes", d.reason)

    def test_gate_move_in_progress_two_labels(self):
        s = Story().at_spec_review().move("plan", SPEC2, keep=True)
        d = s.decide()
        self.assertEqual((d.outcome, d.phase), ("run", "plan"), d.reason)


class OtherRowsTest(unittest.TestCase):
    def test_edited_bot_marker(self):
        s = Story().gate1()
        c = s.comments[-1]
        s.comments[-1] = Comment(c.id, c.author, True, c.body, c.at, True)
        self.assertIn("marker_edited", s.decide().reason)

    def test_bot_marker_for_other_key(self):
        s = Story().move("intent", GATE1)
        s.comments.append(Comment("x", BOT, True, markers.format_marker(
            "gate1", {"key": "999", "phase": "intent", "run": "r", "runkey": "0123456789abcdef",
                      "actor": GATE1, "tickethash": "a" * 64}), s.tick(), False))
        self.assertEqual(s.decide().outcome, "refuse")

    def test_fake_bot_marker_from_person_ignored(self):
        s = Story().move("intent", GATE1)
        s.comments.append(Comment("x", GATE1, False, markers.format_marker(
            "gate1", {"key": KEY, "phase": "intent", "run": "r", "runkey": "0123456789abcdef",
                      "actor": GATE1, "tickethash": "a" * 64}), s.tick(), False))
        d = s.decide()
        self.assertEqual((d.outcome, actions(d)[0][1]), ("run", "gate1"))

    def test_cap_reached(self):
        cfg = slice_config()
        cfg["caps"] = {"max_runs_per_ticket_per_day": 2}
        s = Story(cfg).gate1()
        for i in range(2):
            s.bot("start", runkey=f"{i:016x}", attempt="1", expires="1")
        self.assertIn("cap_reached", s.decide().reason)

    def test_stop_marker_then_reset(self):
        s = Story().gate1().bot("stop", reason="check_failed").move("stopped", BOT, bot=True)
        self.assertEqual(s.decide().outcome, "ignore")
        s.unstop(GATE1)
        self.assertEqual(s.decide().outcome, "ignore")  # back in backlog
        d = s.move("intent", GATE1).decide()
        self.assertEqual((d.outcome, actions(d)[0][1]), ("run", "gate1"))

    def test_moves_before_reset_do_not_count(self):
        s = Story().move("intent", GATE1).bot("stop", reason="check_failed").move("stopped", BOT, bot=True)
        s.unstop(GATE1)
        # Back in backlog. The intent label reappears with no new move event
        # (for example, the timeline lost it). The old Gate 1 move must not count.
        s.labels.add(LBL["intent"])
        d = s.decide()
        self.assertEqual(d.outcome, "refuse")
        self.assertIn("no labeled event", d.reason)

    def test_reset_by_non_gate1_actor_does_not_count(self):
        s = Story().gate1().bot("stop", reason="check_failed").move("stopped", BOT, bot=True)
        s.unstop(STRANGER)
        s.move("intent", GATE1)
        self.assertEqual(s.decide().outcome, "ignore")  # the stop marker still holds

    def test_gate1_body_edited_after_move(self):
        s = Story().move("intent", GATE1)
        s.body_edited_at = s.t + 1
        self.assertIn("ticket_changed", s.decide(now=s.t + 20).reason)

    def test_edited_comment_counts_at_edit_time(self):
        s = Story().at_intent_review()
        s.comments.insert(0, Comment("early", GATE1, False, "[Human] fine", 10, True, edited_at=s.t + 1))
        s.tick()
        s.move("spec", GATE1)
        d = s.decide()
        self.assertEqual((d.phase, actions(d)[0]), ("intent", ("set_state", "intent")), d.reason)

    def test_malformed_marker_comment_still_counts(self):
        s = Story().at_intent_review().human(GATE1, "objection\nFACTORY v1 kind=garbage").move("spec", GATE1)
        d = s.decide()
        self.assertEqual(d.phase, "intent", d.reason)

    def test_code_review(self):
        s = Story().at_plan_review().move("code_review", BOT, bot=True)
        self.assertIn("no pull request", s.decide().reason)
        s.pr = PullRequest(7, True, False)
        self.assertEqual(s.decide().outcome, "ignore")
        s.pr = PullRequest(7, False, True)
        self.assertEqual(s.decide().outcome, "ignore")
        s.pr = PullRequest(7, False, False)
        self.assertEqual(s.decide().outcome, "refuse")

    def test_state_without_gate1(self):
        self.assertIn("bad_transition", Story().move("plan", GATE1).decide().reason)

    def test_decide_never_raises_on_odd_comments(self):
        s = Story().gate1()
        s.human(GATE1, "FACTORY v1 kind=nonsense")
        s.human(GATE1, "FACTORY v9")
        s.comments.append(Comment("z", BOT, True, "no marker here", s.tick(), False))
        self.assertIn(s.decide().outcome, ("run", "ignore", "refuse", "move"))



class ReverifyTest(unittest.TestCase):
    """Publish's re-check: a spec run started at Gate 2, then the world moves on."""

    def started(self):
        st = Story().at_intent_review().move("spec", GATE1)
        d = st.decide()
        self.assertEqual(d.outcome, "run", d.reason)
        for a in d.actions:  # the guard posts gate2 and start
            if a.kind == "post_marker":
                st.comments.append(Comment(f"c{st.tick()}", BOT, True,
                                           "[AI] x\n\n" + markers.format_marker(a.marker_kind, dict(a.fields)),
                                           st.t, False))
        return st, dict(d.guard_file)

    def test_clean(self):
        st, doc = self.started()
        self.assertEqual(guard.reverify(st.snap(), doc), [])

    def test_new_comment_is_fine(self):
        st, doc = self.started()
        st.human(GATE1, "[Human] one more thing")
        self.assertEqual(guard.reverify(st.snap(), doc), [])

    def test_ticket_edited(self):
        st, doc = self.started()
        st.body = BODY + "x"
        self.assertTrue(any(p.startswith("tickethash") for p in guard.reverify(st.snap(), doc)))

    def test_moved_away(self):
        st, doc = self.started()
        st.move("intent_review", GATE1)
        self.assertTrue(any("left the spec state" in p for p in guard.reverify(st.snap(), doc)))

    def test_result_already_posted(self):
        st, doc = self.started()
        st.bot("spec", phase="spec", runkey=doc["runkey"], commit=SPEC_C, base=BASE, framework="openspec",
               change=CHANGE, hash=h(SPEC_C), assumes=[], source="drafted")
        self.assertTrue(any("already has a result" in p for p in guard.reverify(st.snap(), doc)))

    def test_other_run(self):
        st, doc = self.started()
        self.assertTrue(guard.reverify(st.snap(), doc | {"run": "someone-else"}))

    def test_field_tampering(self):
        st, doc = self.started()
        for field, value in (("intent", "f" * 40), ("change", "999"), ("base", "e" * 40), ("phase", "plan"),
                             ("ref", "dev"), ("approver", "1003")):
            with self.subTest(field):
                self.assertTrue(guard.reverify(st.snap(), doc | {field: value}))

    def test_branch_moved(self):
        st, doc = self.started()
        self.assertTrue(guard.reverify(st.snap(branch_head="f" * 40), doc))

    def test_kill_switch(self):
        st, doc = self.started()
        cfg = dict(st.cfg)
        cfg["enabled"] = False
        self.assertEqual(guard.reverify(st.snap(config=cfg), doc), ["kill_switch: enabled is false"])



BUILD_C = "b" * 40
STRANGER = "9999"


class ReviewFindingsTest(unittest.TestCase):
    """Findings from the 2026-12-18 code review of the guard."""

    def at_code_review(self):
        st = Story().at_plan_review()
        st.move("build", PLAN1)
        st.bot("gate4", phase="build", commit=PLAN_C, approver=PLAN1)
        st.commits[BUILD_C] = Commit(BUILD_C, (PLAN_C,), ("src/health.py",))
        st.head = BUILD_C
        st.bot("build", phase="build", commit=BUILD_C, plan=PLAN_C, pr="5")
        st.move("code_review", BOT, bot=True)
        return st

    def test_stranger_move_into_working_state_stops(self):
        for target in ("build", "plan"):
            with self.subTest(target):
                st = self.at_code_review()
                st.pr = PullRequest(5, True, False)
                st.human(GATE1, "[Human] please add a test")
                st.move(target, STRANGER)
                d = st.decide()
                self.assertEqual((d.outcome, d.exit_code), ("refuse", Exit.REFUSED), d.reason)
                self.assertIn("moved the ticket", d.reason)

    def test_approver_moving_again_later_stops(self):
        st = Story().at_plan_review()
        st.human(GATE1)
        st.move("plan", SPEC2)  # SPEC2 passed gate3 earlier; this is a new, unverified move
        self.assertEqual(st.decide().outcome, "refuse")

    def test_rerun_from_review_keeps_working(self):
        for builder in ("at_spec_review", "at_plan_review"):
            with self.subTest(builder):
                st = getattr(Story(), builder)()
                st.human(GATE1)
                d = st.decide()
                self.assertEqual(d.outcome, "run", d.reason)
                self.assertEqual(guard.reverify(_posted(st, d).snap(), dict(d.guard_file)), [])

    def test_rerun_from_review_checks_the_chain(self):
        st = Story().at_plan_review()
        st.human(GATE1)
        d = st.decide(branch_head="f" * 40)
        self.assertEqual(d.outcome, "refuse")
        self.assertIn("head", d.reason)

    def test_comment_edited_after_the_move_still_voids_it(self):
        st = Story().at_spec_review()
        st.human(GATE1, "[Human] wait, not yet")
        st.move("plan", SPEC2)
        c = st.comments[-1]
        st.comments[-1] = Comment(c.id, c.author, c.author_is_bot, "[Human] ok", c.at, True, edited_at=st.tick())
        d = st.decide()
        self.assertEqual(d.outcome, "run", d.reason)
        self.assertEqual(d.phase, "spec")
        self.assertIn("void", d.reason)

    def test_void_move_with_live_run_only_moves_back(self):
        st = Story().at_spec_review()
        st.human(GATE1)
        d = st.decide()  # spec run from the comment
        _posted(st, d)
        st.move("spec", BOT, bot=True)
        st.move("plan", SPEC2)
        d = st.decide()
        self.assertEqual(d.outcome, "move", d.reason)
        self.assertEqual(actions(d), [("set_state", "spec")])

    def test_build_failed_resumes(self):
        st = self.at_code_review()
        st.move("build", BOT, bot=True)
        st.bot("stop", phase="build", reason="test_failed")
        st.move("build_failed", BOT, bot=True)
        st.human(GATE1, "[Human] the test needs a database")
        d = st.decide()
        self.assertEqual(d.outcome, "run", d.reason)
        self.assertEqual(d.phase, "build")

    def test_cap_does_not_stop_an_ignored_trigger(self):
        cfg = slice_config()
        cfg["caps"] = {"max_runs_per_ticket_per_day": 1}
        st = Story(cfg).at_spec_review()  # already two starts... none; one start in intent
        d = st.decide()
        self.assertEqual((d.outcome, d.exit_code), ("ignore", Exit.IGNORED), d.reason)

    def test_other_bot_cannot_auto_pass_gate2(self):
        st = Story()
        st.gate1().bot("start", attempt="1", expires=str(st.t + 99999))
        st.intent_doc(source="ticket")
        st.move("spec", "424242", bot=True)
        d = st.decide()
        self.assertEqual(d.outcome, "refuse")
        self.assertIn("bot cannot pass", d.reason)


def _posted(st, d):
    """Record a decision's markers and moves in the story, as the guard command would."""
    for a in d.actions:
        if a.kind == "post_marker":
            st.comments.append(Comment(f"c{st.tick()}", BOT, True,
                                       "[AI] x\n\n" + markers.format_marker(a.marker_kind, dict(a.fields)),
                                       st.t, False))
        else:
            st.move(a.state, BOT, bot=True)
    return st

if __name__ == "__main__":
    unittest.main()
