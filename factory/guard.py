"""The guard as a pure function. Design 7.5, 7.6, 7.7, 8.8, 12.9, 12.10.

    decide(snapshot) -> Decision

The snapshot holds everything the guard reads: the effective config, the
ticket, its label history, its comments, the factory branch and the commits
on it. A builder (step 4 and step 9) fills it from the adapters. The guard
makes no call itself. So every row of the transition table has a pass and
a fail test (OQ 61).

Scope: the first slice (design 4.4). GitHub Issues states are labels.
Not in the slice, and refused or ignored here with a named reason: refine,
local mode and `local-*` markers, the test phase, drafted intent (an
incomplete intent waits, cannot be drafted, and needs Gate 1 again after
the description is fixed), revise-build,
`group:` approvers (resolved from snapshot data when given).
"""

from __future__ import annotations

import re
from dataclasses import dataclass, field
from typing import Mapping

from factory import markers, roles
from factory.exits import Exit

# --- snapshot ----------------------------------------------------------------------


@dataclass(frozen=True)
class LabelEvent:
    id: str
    actor: str
    actor_is_bot: bool
    label: str
    added: bool
    at: int  # Unix seconds


@dataclass(frozen=True)
class Comment:
    id: str
    author: str
    author_is_bot: bool
    body: str
    at: int
    edited: bool
    on_pr: bool = False
    edited_at: int | None = None    # last edit time, when the host gives one

    @property
    def effective_at(self) -> int:
        """An edited comment counts as input at its edit time."""
        return max(self.at, self.edited_at or self.at)


@dataclass(frozen=True)
class Commit:
    sha: str
    parents: tuple[str, ...]
    added: tuple[str, ...]          # paths the commit adds
    changed: tuple[str, ...] = ()   # paths it modifies, deletes or renames


@dataclass(frozen=True)
class PullRequest:
    number: int
    open: bool
    merged: bool


@dataclass(frozen=True)
class Snapshot:
    key: str
    run_id: str
    ref: str                          # branch the workflow runs on
    now: int
    config: Mapping                   # effective config (config.effective)
    title: str
    body: str
    reporter: str
    issue_open: bool
    labels: frozenset[str]
    body_edited_at: int | None        # None: never edited
    label_events: tuple[LabelEvent, ...]
    comments: tuple[Comment, ...]
    group_members: Mapping[str, frozenset[str]] = field(default_factory=dict)
    branch_head: str | None = None    # head of factory/<KEY>
    commits: Mapping[str, Commit] = field(default_factory=dict)
    on_default_branch: frozenset[str] = frozenset()
    files_hashes: Mapping[str, str] = field(default_factory=dict)  # commit -> hash of the files it adds
    pr: PullRequest | None = None
    default_head: str | None = None   # default branch head: the base of an intent run
    phase_hint: str | None = None
    framework_hint: str | None = None


# --- decision ----------------------------------------------------------------------


@dataclass(frozen=True)
class Action:
    kind: str                       # "post_marker" or "set_state"
    marker_kind: str | None = None
    fields: Mapping | None = None
    state: str | None = None


@dataclass(frozen=True)
class Decision:
    outcome: str                    # run, move, ignore, refuse
    exit_code: Exit
    reason: str
    phase: str | None = None
    actions: tuple[Action, ...] = ()
    guard_file: Mapping | None = None


def _ignore(reason: str) -> Decision:
    return Decision("ignore", Exit.IGNORED, reason)


def _refuse(reason: str, detail: str, post: bool = True, phase: str = "intent",
            ctx: "_Ctx | None" = None) -> Decision:
    """Refusal: one `stop` marker and the stopped state (7.6), exit 2."""
    if not post or ctx is None:
        return Decision("refuse", Exit.REFUSED, f"{reason}: {detail}")
    fields = ctx.bot_fields(phase, ctx.run_key(phase))
    fields["reason"] = reason
    # The label goes first: its history is a second record of the stop (ADR-0041).
    actions = (Action("set_state", state="stopped"), Action("post_marker", "stop", fields))
    return Decision("refuse", Exit.REFUSED, f"{reason}: {detail}", phase, actions)


# --- context -----------------------------------------------------------------------

PHASE_OF_STATE = {
    "intent": "intent", "intent_waiting": "intent", "intent_review": "intent",
    "spec": "spec", "spec_waiting": "spec", "spec_review": "spec",
    "plan": "plan", "plan_waiting": "plan", "plan_review": "plan",
    "build": "build", "build_waiting": "build", "build_failed": "build",
    "code_review": "build", "test": "test",
}
GATE_OF_PHASE = {"spec": "gate2", "plan": "gate3", "build": "gate4"}
DOC_KIND_BEFORE = {"spec": "intent", "plan": "spec", "build": "plan"}
REVIEW_STATE_BEFORE = {"spec": "intent_review", "plan": "spec_review", "build": "plan_review"}
APPROVERS_OF_GATE = {"gate2": "intent_approvers", "gate3": "spec_approvers", "gate4": "plan_approvers"}


@dataclass(frozen=True)
class _Marker:
    comment: Comment
    marker: markers.Marker

    @property
    def kind(self) -> str:
        return self.marker.kind

    def f(self, name: str):
        return self.marker.get(name)


class _Ctx:
    def __init__(self, s: Snapshot):
        self.s = s
        self.cfg = s.config
        self.bot = str(self.cfg["tracker"]["bot_account_id"])
        self.state_of_label = {v: k for k, v in self.cfg["tracker"]["states"].items()}
        self.reset_at = 0
        self.reset_index = -1
        self.valid: list[_Marker] = []

    # roles
    def in_role(self, user: str, role: str) -> bool:
        return roles.in_role(self.cfg, user, role, self.s.group_members)

    def _in_spec(self, user: str, spec: str) -> bool:
        return roles.in_spec(user, spec, self.s.group_members)

    def is_comment_author(self, user: str) -> bool:
        return roles.is_comment_author(self.cfg, user, self.s.group_members)

    # markers
    def bot_markers(self, since: int = 0) -> list[_Marker]:
        out = []
        for c in self.s.comments:
            if c.at < since or c.author != self.bot or not c.author_is_bot:
                continue
            m = markers.extract(c.body)  # MarkerError propagates: bad marker stops the run
            if m is None:
                continue
            if m.get("key") != self.s.key:
                raise markers.MarkerError(f"marker for key {m.get('key')} on this ticket")
            out.append(_Marker(c, m))
        return out

    def human_comments(self, since: int = 0) -> list[Comment]:
        """Authorized `[Human]` comments: by a comment author, not the bot.
        Only a valid `local-*` marker makes a comment not count (7.5). A
        malformed marker line still counts as a comment. Edited comments
        count at their edit time. Sorted by that time."""
        out = []
        for c in self.s.comments:
            if c.effective_at < since or c.author_is_bot or c.author == self.bot:
                continue
            if not self.is_comment_author(c.author):
                continue
            try:
                m = markers.extract(c.body)
            except markers.MarkerError:
                m = None
            if m is not None and m.kind.startswith("local-"):
                continue
            out.append(c)
        return sorted(out, key=lambda c: (c.effective_at, c.id))

    def run_key(self, phase: str, approved: str | None = None) -> str:
        humans = self.human_comments(self.reset_at)
        input_id = humans[-1].id if humans else None
        if approved is None:
            approved = self.approved_commit()
        return markers.run_key(self.s.key, phase, input_id, approved)

    def bot_fields(self, phase: str, runkey: str) -> dict:
        return {"key": self.s.key, "phase": phase, "run": self.s.run_id, "runkey": runkey}

    def approved_commit(self) -> str | None:
        gates = [m for m in self.valid if m.kind in ("gate2", "gate3", "gate4")]
        return gates[-1].f("commit") if gates else None

    def terminal_stop(self) -> _Marker | None:
        """A stop ends the ticket's factory life, except `test_failed`:
        that one sends the ticket to build_failed, which resumes (7.6)."""
        stops = [m for m in self.valid if m.kind == "stop" and m.f("reason") != "test_failed"]
        return stops[-1] if stops else None

    def reset(self) -> None:
        """A Gate 1 actor removed the stopped label (7.6). Older bot markers
        and label moves no longer count."""
        self.reset_at, self.reset_index = 0, -1
        for i, e in enumerate(self.s.label_events):
            if (not e.added and self.is_stopped_label(e.label) and not e.actor_is_bot and e.actor != self.bot
                    and self.in_role(e.actor, "gate1_actors")):
                self.reset_at, self.reset_index = e.at, i

    def is_stopped_label(self, label: str) -> bool:
        """GitHub label names ignore case. ASCII only, as Go does it."""
        return label.encode().lower() == str(self.cfg["tracker"]["states"]["stopped"]).encode().lower()

    def stopped_in_history(self) -> bool:
        """The stopped label was added after the last reset, by anyone. By
        position in the history, not by time (ADR-0041)."""
        return any(e.added and self.is_stopped_label(e.label) for e in self.s.label_events[self.reset_index + 1:])

    def latest(self, *kinds: str) -> _Marker | None:
        found = [m for m in self.valid if m.kind in kinds]
        return found[-1] if found else None

    def label_moves_into(self, state: str) -> list[LabelEvent]:
        """Moves since the last valid reset only: older moves never count."""
        label = self.cfg["tracker"]["states"].get(state)
        return [e for e in self.s.label_events if e.added and e.label == label and e.at >= self.reset_at]


# --- main ---------------------------------------------------------------------------


def decide(s: Snapshot) -> Decision:
    cfg = s.config
    if cfg.get("enabled") is not True:
        return _ignore("not_enabled: `enabled` is false (kill switch, 12.10)")
    if s.ref != cfg["git_host"]["default_branch"]:
        return Decision("refuse", Exit.REFUSED, f"ref {s.ref} is not the default branch")
    if not re.fullmatch(cfg["key_pattern"], s.key):
        return Decision("refuse", Exit.REFUSED, f"key {s.key!r} does not match key_pattern")

    ctx = _Ctx(s)

    # A removal of the stopped label by anyone else is no reset. The history
    # comes first, so a stopped ticket gets no new `stop` (ADR-0041).
    ctx.reset()
    if s.issue_open and ctx.stopped_in_history():
        return _ignore("the stopped label was added after the last reset")

    # State from labels. Unknown factory labels and mixes stop the ticket.
    prefix = _factory_label_prefix(cfg)
    factory_labels = {lb for lb in s.labels if lb in ctx.state_of_label or (prefix and lb.startswith(prefix))}
    unknown = sorted(lb for lb in factory_labels if lb not in ctx.state_of_label)
    if unknown:
        return _refuse("bad_transition", f"unknown factory label {unknown[0]}", ctx=_safe_ctx(ctx))
    states = {ctx.state_of_label[lb] for lb in factory_labels}

    if not s.issue_open:
        return _ignore("ticket is closed")
    if "stopped" in states:
        return _ignore("ticket is stopped")

    try:
        ctx.valid = [m for m in ctx.bot_markers(ctx.reset_at) if not m.comment.edited]
    except markers.MarkerError as exc:
        return _refuse("marker_edited", f"bad bot marker: {exc}", ctx=_safe_ctx(ctx))
    edited = [c for c in s.comments if c.at >= ctx.reset_at and c.author == ctx.bot and c.edited]
    for c in edited:
        try:
            if markers.extract(c.body) is not None:
                return _refuse("marker_edited", f"bot marker comment {c.id} was edited", ctx=ctx)
        except markers.MarkerError:
            return _refuse("marker_edited", f"bot comment {c.id} was edited", ctx=ctx)
        # A comment with no marker left may have been a stop (ADR-0041).
        if states:
            return _refuse("marker_edited", f"bot comment {c.id} was edited", ctx=ctx)

    # A stop after the reset ends the ticket's factory life until a person resets it.
    if ctx.terminal_stop() is not None:
        return _ignore("a stop marker exists")

    if not states:
        return _ignore("ticket is in backlog; refine is not in the slice")

    state = _current_state(ctx, states)
    if isinstance(state, Decision):
        return state

    if state == "test":
        return _refuse("bad_transition", "the test phase is not in the slice", ctx=ctx, phase="build")
    if state == "code_review":
        return _code_review(ctx)

    # Gate 1 and the ticket hash.
    gate1 = ctx.latest("gate1")
    if gate1 is None:
        if state != "intent":
            return _refuse("bad_transition", f"ticket is in {state} with no gate1 marker", ctx=ctx)
        return _gate1(ctx)
    if gate1.f("tickethash") != markers.ticket_hash(s.title, s.body):
        return _refuse("ticket_changed", "summary or description changed after Gate 1", ctx=ctx,
                       phase=PHASE_OF_STATE[state])

    phase = PHASE_OF_STATE[state]

    if state in ("intent_waiting", "spec_waiting", "plan_waiting", "build_waiting", "build_failed",
                 "intent_review", "spec_review", "plan_review"):
        return _waiting_or_review(ctx, state, phase)

    # Working states: intent, spec, plan, build.
    if phase in GATE_OF_PHASE:
        gate = GATE_OF_PHASE[phase]
        doc = ctx.latest(DOC_KIND_BEFORE[phase])
        gate_marker = ctx.latest(gate)
        if doc is None:
            return _refuse("bad_transition", f"{state} without a {DOC_KIND_BEFORE[phase]} marker", ctx=ctx, phase=phase)
        if gate_marker is None or gate_marker.comment.at < doc.comment.at:
            return _verify_gate(ctx, phase, gate, doc)
    bad = _entry_problem(ctx, state, phase)
    if bad:
        return _refuse("bad_transition", bad, ctx=ctx, phase=phase)
    bad_chain = _chain_for_run(ctx, phase)
    if bad_chain:
        return _refuse(bad_chain[0], bad_chain[1], ctx=ctx, phase=phase)
    return _work(ctx, phase, state)


def _entry_problem(ctx: _Ctx, state: str, phase: str) -> str | None:
    """A working state is entered by our bot (resume, move back, result
    move) or by the person whose gate move the guard verified. Any other
    move is a person-made move outside the table (7.6)."""
    moves = ctx.label_moves_into(state)
    if not moves:
        return f"{state} has no labeled event"
    last = moves[-1]
    if last.actor_is_bot and last.actor == ctx.bot:
        return None
    gate = "gate1" if phase == "intent" else GATE_OF_PHASE.get(phase)
    g = ctx.latest(gate) if gate else None
    who = (g.f("actor") if gate == "gate1" else g.f("approver")) if g else None
    if g is not None and who == last.actor and g.comment.at >= last.at and not last.actor_is_bot:
        return None
    return f"{last.actor} moved the ticket into {state}; only the bot or the verified gate move may"


def _chain_for_run(ctx: _Ctx, phase: str) -> tuple[str, str] | None:
    """7.5 for runs in a gated phase: the gate binds the latest document
    before it, and the chain up to it holds."""
    if phase not in GATE_OF_PHASE:
        return None
    doc = ctx.latest(DOC_KIND_BEFORE[phase])
    gate = ctx.latest(GATE_OF_PHASE[phase])
    if doc is None or gate is None or gate.f("commit") != doc.f("commit") or gate.comment.at < doc.comment.at:
        return "approval_void", f"the {GATE_OF_PHASE[phase]} approval does not bind the latest {doc.kind if doc else 'document'}"
    return _verify_chain(ctx, phase, doc, allow_own_output=True)


def _safe_ctx(ctx: _Ctx) -> _Ctx:
    ctx.valid = []
    return ctx


def _factory_label_prefix(cfg) -> str:
    """Labels that look like factory labels: the shared prefix of the mapped labels."""
    labels = [v for v in cfg["tracker"]["states"].values() if isinstance(v, str)]
    if not labels:
        return ""
    prefix = labels[0]
    for lb in labels[1:]:
        while not lb.startswith(prefix):
            prefix = prefix[:-1]
    return prefix if prefix.endswith(":") else ""


def _current_state(ctx: _Ctx, states: set[str]) -> str | Decision:
    if len(states) == 1:
        return next(iter(states))
    # Two labels: only a gate move in progress, made by one `labeled` event that
    # added the target while the source was the only other factory label (7.3).
    if len(states) == 2:
        last = [e for e in ctx.s.label_events if e.added and e.label in ctx.state_of_label]
        if last:
            target = ctx.state_of_label[last[-1].label]
            source = next(iter(states - {target}), None)
            if target in states and source and REVIEW_STATE_BEFORE.get(PHASE_OF_STATE.get(target, "")) == source:
                return target
    return _refuse("label_mix", f"factory labels {sorted(states)}", ctx=ctx)


# --- gate 1 ------------------------------------------------------------------------


def _gate1(ctx: _Ctx) -> Decision:
    s = ctx.s
    moves = ctx.label_moves_into("intent")
    if not moves:
        return _refuse("bad_transition", "intent label with no labeled event", ctx=ctx)
    move = moves[-1]
    if move.actor_is_bot or move.actor == ctx.bot:
        return _refuse("actor_not_allowed", "the bot cannot pass Gate 1", ctx=ctx)
    if not ctx.in_role(move.actor, "gate1_actors"):
        return _refuse("actor_not_allowed", f"{move.actor} is not in gate1_actors", ctx=ctx)
    if not ctx.in_role(s.reporter, "reporters"):
        return _refuse("actor_not_allowed", f"reporter {s.reporter} is not in reporters", ctx=ctx)
    if s.body_edited_at is not None and s.body_edited_at > move.at:
        return _refuse("ticket_changed", "the description was edited after the Gate 1 move", ctx=ctx)
    runkey = ctx.run_key("intent", approved="")
    g1 = ctx.bot_fields("intent", runkey) | {"actor": move.actor, "tickethash": markers.ticket_hash(s.title, s.body)}
    return _start(ctx, "intent", runkey, pre=(Action("post_marker", "gate1", g1),), reason="Gate 1 passed")


# --- gates 2, 3, 4 -----------------------------------------------------------------


def _verify_gate(ctx: _Ctx, phase: str, gate: str, doc: _Marker) -> Decision:
    s = ctx.s
    target_state = phase
    moves = [e for e in ctx.label_moves_into(target_state) if e.at >= doc.comment.at]
    if not moves:
        return _refuse("bad_transition", f"{phase} entered with no labeled event after the {doc.kind} marker", ctx=ctx, phase=phase)
    move = moves[-1]

    # Gate 2 can pass by itself (7.7): publish moved the ticket, the guard verifies.
    if gate == "gate2" and move.actor_is_bot and move.actor == ctx.bot:
        return _verify_auto_gate2(ctx, doc, move)
    if move.actor_is_bot or move.actor == ctx.bot:
        return _refuse("actor_not_allowed", f"the bot cannot pass {gate}", ctx=ctx, phase=phase)

    # The move must leave the review state, entered after the marker.
    review = REVIEW_STATE_BEFORE[phase]
    review_entries = [e for e in ctx.label_moves_into(review) if e.at >= doc.comment.at]
    if not review_entries:
        return _refuse("bad_transition", f"{review} was not entered after the {doc.kind} marker", ctx=ctx, phase=phase)

    role = APPROVERS_OF_GATE[gate]
    if not ctx.in_role(move.actor, role):
        return _refuse("actor_not_allowed", f"{move.actor} is not in {role}", ctx=ctx, phase=phase)

    # An authorized comment between the marker and the move voids the move (7.5).
    # Posted or edited in the window; a later edit does not take it back out.
    open_comments = [c for c in ctx.human_comments(0)
                     if (doc.comment.at < c.at <= move.at or doc.comment.at < c.effective_at <= move.at)]
    if open_comments:
        back = DOC_KIND_BEFORE[phase]
        runkey = ctx.run_key(back)
        why = f"{gate} move void: comment {open_comments[-1].id} was open"
        if _processed(ctx, runkey) or _lock(ctx, runkey) is not None:
            # A run already answers it, or did: only move back (no second start).
            return Decision("move", Exit.OK, why + "; its run key is taken", back, (Action("set_state", state=back),))
        return _start(ctx, back, runkey, pre=(Action("set_state", state=back),), reason=why)

    if ctx.cfg["gates"]["four_eyes"] and gate == "gate4":
        gate1 = ctx.latest("gate1")
        gate3 = ctx.latest("gate3")
        others = {gate1.f("actor") if gate1 else None, gate3.f("approver") if gate3 else None}
        if move.actor in others:
            return _refuse("actor_not_allowed", "four eyes: the plan approver also passed Gate 1 or Gate 3",
                           ctx=ctx, phase=phase)

    chain = _verify_chain(ctx, phase, doc)
    if chain:
        return _refuse(chain[0], chain[1], ctx=ctx, phase=phase)

    commit = doc.f("commit")
    fields = ctx.bot_fields(phase, ctx.run_key(phase, approved=commit)) | {"commit": commit, "approver": move.actor}
    if gate == "gate2":
        fields["auto"] = "0"
    runkey = fields["runkey"]
    return _start(ctx, phase, runkey, pre=(Action("post_marker", gate, fields),),
                  reason=f"{gate} passed", approved=commit, approver=move.actor)


def _verify_auto_gate2(ctx: _Ctx, intent: _Marker, move: LabelEvent) -> Decision:
    """7.7: auto-pass needs every condition. Any miss stops the ticket."""
    s = ctx.s
    gate1 = ctx.latest("gate1")
    gate1_moves = ctx.label_moves_into("intent")
    gate1_at = gate1_moves[-1].at if gate1_moves else gate1.comment.at
    problems = []
    if intent.f("source") != "ticket":
        problems.append("the intent was drafted, so a person must approve it")
    if not ctx.in_role(gate1.f("actor"), "intent_approvers"):
        problems.append("the Gate 1 actor is not an intent approver")
    assess = [m for m in ctx.valid if m.kind == "assess" and gate1.comment.at <= m.comment.at <= intent.comment.at]
    if not assess or assess[-1].f("verdict") != "ready":
        problems.append("no explicit `ready` from the readiness check")
    if ctx.human_comments(gate1.comment.at):
        problems.append("an authorized comment follows the gate1 marker")
    if s.body_edited_at is not None and s.body_edited_at > gate1_at:
        problems.append("the description was edited after Gate 1")
    if problems:
        return _refuse("approval_void", "; ".join(problems), ctx=ctx, phase="spec")
    chain = _verify_chain(ctx, "spec", intent)
    if chain:
        return _refuse(chain[0], chain[1], ctx=ctx, phase="spec")
    commit = intent.f("commit")
    fields = ctx.bot_fields("spec", ctx.run_key("spec", approved=commit)) | {
        "commit": commit, "approver": gate1.f("actor"), "auto": "1"}
    return _start(ctx, "spec", fields["runkey"], pre=(Action("post_marker", "gate2", fields),),
                  reason="gate2 passed by itself (7.7)", approved=commit)


def _verify_chain(ctx: _Ctx, phase: str, doc: _Marker, allow_own_output: bool = False) -> tuple[str, str] | None:
    """7.5: one commit per document, each on the one before, each adding
    only its own files in one change folder; hashes match; head is the doc.
    With `allow_own_output` (a re-run after the gate), the head may also be
    this phase's latest output, one commit on top of the doc."""
    s = ctx.s
    fw_name = doc.f("framework")
    if fw_name not in ctx.cfg["frameworks"]["enabled"]:
        return "bad_transition", f"framework {fw_name} is not enabled"
    if s.framework_hint and s.framework_hint != fw_name:
        return "bad_transition", f"framework hint {s.framework_hint} differs from the marker's {fw_name}"
    block = ctx.cfg["frameworks"][fw_name]
    change = doc.f("change")
    if s.branch_head != doc.f("commit") and not (allow_own_output and _own_output_head(ctx, phase, doc)):
        return "head_changed", "the branch head is not the commit of the latest marker"

    chain = {"intent": ("intent",), "spec": ("intent",), "plan": ("intent", "spec"),
             "build": ("intent", "spec", "plan")}[phase]
    prev_commit = None
    for kind in chain:
        m = ctx.latest(kind)
        if m is None:
            return "bad_transition", f"no {kind} marker"
        if m.f("change") != change or m.f("framework") != fw_name:
            return "bad_transition", f"the {kind} marker names another change or framework"
        commit = s.commits.get(m.f("commit"))
        if commit is None:
            return "head_changed", f"the {kind} commit is not on the branch"
        if len(commit.parents) != 1:
            return "head_changed", f"the {kind} commit is not exactly one commit"
        parent = commit.parents[0]
        if kind == "intent":
            if parent not in s.on_default_branch or m.f("base") != parent:
                return "head_changed", "the intent commit is not on a default-branch base"
        elif parent != prev_commit:
            return "head_changed", f"the {kind} commit does not sit on the approved commit"
        if commit.changed:
            return "head_changed", f"the {kind} commit changes existing files"
        bad = [p for p in commit.added if not _file_of_kind(block, change, kind, p)]
        if bad or not commit.added:
            return "head_changed", f"the {kind} commit adds files outside its document: {bad[:3]}"
        if s.files_hashes.get(commit.sha) != m.f("hash"):
            return "head_changed", f"the {kind} files do not match the marker hash"
        prev_commit = commit.sha
    return None


def _own_output_head(ctx: _Ctx, phase: str, doc: _Marker) -> bool:
    own = ctx.latest(phase)
    gate = ctx.latest(GATE_OF_PHASE[phase])
    if own is None or gate is None or own.comment.at < gate.comment.at or own.f("commit") != ctx.s.branch_head:
        return False
    commit = ctx.s.commits.get(own.f("commit"))
    return commit is not None and commit.parents == (doc.f("commit"),)


def _file_of_kind(block, change: str, kind: str, path: str) -> bool:
    m = re.match(block["spec_change_re"], path, re.IGNORECASE)
    if not m or m.group(1) != change:
        return False
    rel = path[m.end():]
    if kind == "intent":
        return rel == block["intent_file"]
    patterns = block["spec_files"] if kind == "spec" else block["plan_files"]
    return any(re.search(p, rel, re.IGNORECASE) for p in patterns)


# --- waiting and review states ----------------------------------------------------


def _waiting_or_review(ctx: _Ctx, state: str, phase: str) -> Decision:
    last = ctx.latest("questions", "assumptions", "assess", "intent", "spec", "plan", "build")
    since = last.comment.at if last else ctx.reset_at
    comments = [c for c in ctx.human_comments(since) if c.effective_at > since]
    if not comments:
        return _ignore(f"{state}: no new authorized comment")
    approved = ctx.approved_commit()
    runkey = ctx.run_key(phase, approved)
    if _processed(ctx, runkey):
        return _ignore(f"{state}: run key {runkey} already processed")
    if (busy := _lock(ctx, runkey)) is not None:
        return busy
    bad_chain = _chain_for_run(ctx, phase)
    if bad_chain:
        return _refuse(bad_chain[0], bad_chain[1], ctx=ctx, phase=phase)
    return _start(ctx, phase, runkey, pre=(Action("set_state", state=phase),),
                  reason=f"{state}: new comment {comments[-1].id}", approved=approved)


# --- working states ---------------------------------------------------------------

RESULT_TARGET = {
    ("questions", None): "{phase}_waiting",
    ("assess", "not_ready"): "{phase}_waiting",
    ("intent", "drafted"): "intent_review",
    ("spec", None): "spec_review",
    ("plan", None): "plan_review",
    ("build", None): "code_review",
}


def _work(ctx: _Ctx, phase: str, state: str) -> Decision:
    approved = ctx.approved_commit()
    runkey = ctx.run_key(phase, approved)
    results = [m for m in ctx.valid if m.f("runkey") == runkey and m.marker.is_result]
    if results:
        # Re-trigger after a result: finish the move the result implies (7.6).
        target = _result_target(results[-1], phase)
        if target and target != state:
            return Decision("move", Exit.OK, f"finish the move to {target}", phase,
                            (Action("set_state", state=target),))
        return _ignore(f"run key {runkey} already processed")
    starts = [m for m in ctx.valid if m.kind == "start" and m.f("runkey") == runkey]
    if starts:
        latest = starts[-1]
        if int(latest.f("expires")) > ctx.s.now:
            return _ignore(f"live lock: run {latest.f('run')} holds run key {runkey}")
        return _start(ctx, phase, runkey, reason="re-run after an expired start",
                      attempt=int(latest.f("attempt")) + 1, approved=approved)
    return _start(ctx, phase, runkey, reason=f"{state}: run", approved=approved)


def _result_target(m: _Marker, phase: str) -> str | None:
    if m.kind == "intent" and m.f("source") == "ticket":
        return "spec"  # publish moves it; the next guard run verifies gate2 (7.7)
    for (kind, extra), target in RESULT_TARGET.items():
        if m.kind != kind:
            continue
        if extra is None or m.f("source") == extra or m.f("verdict") == extra:
            return target.format(phase=phase)
    return None


def _lock(ctx: _Ctx, runkey: str) -> Decision | None:
    starts = [m for m in ctx.valid if m.kind == "start" and m.f("runkey") == runkey]
    if starts and int(starts[-1].f("expires")) > ctx.s.now:
        return _ignore(f"live lock: run {starts[-1].f('run')} holds run key {runkey}")
    return None


def _processed(ctx: _Ctx, runkey: str) -> bool:
    return any(m.f("runkey") == runkey and m.marker.is_result for m in ctx.valid)


# --- publish's re-verification (6.7) ------------------------------------------------

COMPARED = ("ref", "base", "intent", "spec", "plan", "framework", "change", "tickethash", "approver", "phase")


def reverify(s: Snapshot, doc: Mapping) -> list[str]:
    """Re-run the guard logic for a run that is about to publish.

    Returns problems; empty means publish may go on. Compares the 6.7 fields
    with `in/guard.json`, re-checks the approval chain (7.5), the run's own
    `start` lock, and that the ticket is still in the run's working state.
    Not compared: the run key, newer comments (6.7).
    """
    cfg = s.config
    if cfg.get("enabled") is not True:
        return ["kill_switch: enabled is false"]
    out: list[str] = []
    if s.ref != cfg["git_host"]["default_branch"] or doc.get("ref") != s.ref:
        out.append(f"ref: the run is on {s.ref}, guard.json says {doc.get('ref')}")
    phase = doc["phase"]
    ctx = _Ctx(s)
    states = {ctx.state_of_label[lb] for lb in s.labels if lb in ctx.state_of_label}
    if not s.issue_open:
        out.append("the ticket was closed")
    if states != {phase}:
        out.append(f"the ticket left the {phase} state: {sorted(states)}")
    ctx.reset()
    if ctx.stopped_in_history():
        out.append("the stopped label was added after the last reset")
    try:
        ctx.valid = [m for m in ctx.bot_markers(ctx.reset_at) if not m.comment.edited]
    except markers.MarkerError as exc:
        return out + [f"marker_edited: {exc}"]
    if any(c.at >= ctx.reset_at and c.author == ctx.bot and c.author_is_bot and c.edited for c in s.comments):
        out.append("marker_edited: a bot comment was edited")
    if ctx.terminal_stop() is not None:
        out.append("a stop marker exists")
    if states == {phase} and (entry := _entry_problem(ctx, phase, phase)) is not None:
        out.append(entry)

    runkey = doc["runkey"]
    starts = [m for m in ctx.valid if m.kind == "start" and m.f("runkey") == runkey]
    if not starts or starts[-1].f("run") != doc["run"]:
        out.append("no start marker of this run for its run key")
    if _processed(ctx, runkey):
        out.append("the run key already has a result marker")

    want = _guard_file(ctx, phase, runkey, None)
    for name in COMPARED:
        if want.get(name) != doc.get(name):
            out.append(f"{name}: guard.json says {doc.get(name)!r}, the ticket now says {want.get(name)!r}")
    if doc.get("input") is not None and doc["input"] not in {c.id for c in ctx.human_comments(ctx.reset_at)}:
        out.append("input: the comment the run answers is gone or no longer counts")

    if phase in DOC_KIND_BEFORE:
        prior = ctx.latest(DOC_KIND_BEFORE[phase])
        gate = ctx.latest(GATE_OF_PHASE[phase])
        if prior is None or gate is None or gate.f("commit") != prior.f("commit"):
            out.append(f"the {GATE_OF_PHASE[phase]} approval does not bind the latest {DOC_KIND_BEFORE[phase]}")
        else:
            bad = _verify_chain(ctx, phase, prior, allow_own_output=True)
            if bad is not None:
                out.append(f"{bad[0]}: {bad[1]}")
    return out


# --- code review --------------------------------------------------------------------


def _code_review(ctx: _Ctx) -> Decision:
    pr = ctx.s.pr
    if pr is None:
        return _refuse("bad_transition", "code review with no pull request", ctx=ctx, phase="build")
    if pr.merged:
        return _ignore("the pull request is merged; a person sets done")
    if not pr.open:
        return _refuse("bad_transition", "the pull request was closed unmerged", ctx=ctx, phase="build")
    return _ignore("code review: revise-build is not in the slice")


# --- caps and start ---------------------------------------------------------------


def _check_caps(ctx: _Ctx, phase: str) -> Decision | None:
    cap = int(ctx.cfg["caps"]["max_runs_per_ticket_per_day"])
    day_ago = ctx.s.now - 86400
    runs = [m for m in ctx.valid if m.kind == "start" and m.comment.at >= day_ago]
    if len(runs) >= cap:
        return _refuse("cap_reached", f"{len(runs)} runs in 24 hours (cap {cap})", ctx=ctx, phase=phase)
    return None


def _start(ctx: _Ctx, phase: str, runkey: str, pre: tuple[Action, ...] = (), reason: str = "",
           attempt: int = 1, approved: str | None = None, approver: str | None = None) -> Decision:
    caps = _check_caps(ctx, phase)  # 12.9: only runs count; ignored triggers cost nothing
    if caps:
        return caps
    s = ctx.s
    cfg = ctx.cfg
    expires = s.now + 2 * _job_minutes(cfg) * 60
    start = ctx.bot_fields(phase, runkey) | {"attempt": str(attempt), "expires": str(expires)}
    guard_file = _guard_file(ctx, phase, runkey, approved, approver)
    return Decision("run", Exit.OK, reason, phase, pre + (Action("post_marker", "start", start),), guard_file)


def _job_minutes(cfg) -> int:
    # Seven jobs in the workflow outline (11.4), each capped by step_minutes.
    return 7 * int(cfg["caps"]["step_minutes"])


def _guard_file(ctx: _Ctx, phase: str, runkey: str, approved: str | None,
                new_approver: str | None = None) -> dict:
    s = ctx.s
    commits = {}
    for kind in ("intent", "spec", "plan"):
        gate = {"intent": "gate2", "spec": "gate3", "plan": "gate4"}[kind]
        g = ctx.latest(gate)
        commits[kind] = g.f("commit") if g else None
    if approved and phase in GATE_OF_PHASE:
        commits[DOC_KIND_BEFORE[phase]] = approved
    doc = ctx.latest("plan", "spec", "intent")
    framework = doc.f("framework") if doc else (s.framework_hint or ctx.cfg["frameworks"]["default"])
    change = doc.f("change") if doc else change_name(s.key)
    humans = ctx.human_comments(ctx.reset_at)
    approver = None
    if phase in ("plan", "build"):
        g = ctx.latest({"plan": "gate3", "build": "gate4"}[phase])
        approver = g.f("approver") if g else None
        if new_approver is not None:
            approver = new_approver
    intent = ctx.latest("intent")
    base = intent.f("base") if intent is not None else s.default_head
    return {
        "version": 1, "key": s.key, "phase": phase, "run": s.run_id, "runkey": runkey,
        "ref": s.ref, "base": base, "input": humans[-1].id if humans else None,
        "intent": commits["intent"], "spec": commits["spec"], "plan": commits["plan"],
        "framework": framework, "change": change,
        "tickethash": markers.ticket_hash(s.title, s.body), "approver": approver,
    }


def change_name(key: str) -> str:
    """10.3: the change name is `<key-lower>`. Spike S1: OpenSpec 2.0.0
    accepts a digit-only name such as `123`, so no prefix is needed."""
    return re.sub(r"[^a-z0-9-]", "-", key.lower())
