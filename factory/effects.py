"""Effects on the tracker: marker comments and state moves (6.1, 7.6).

Only guard, publish and the failure job call these. Comment text is fixed
per marker kind, plus agent text that passed the 12.8 checks.
"""

from __future__ import annotations

from typing import Mapping, Sequence

from factory import markers
from factory.exits import Exit, FactoryExit

TEXT = {
    "start": "Run started.",
    "gate1": "Gate 1 passed: the ticket entered the factory.",
    "gate2": "Gate 2 passed: the intent is approved.",
    "gate3": "Gate 3 passed: the spec is approved.",
    "gate4": "Gate 4 passed: the plan is approved.",
    "stop": "Stopped. A person must look at this ticket.",
    "questions": "Questions before the factory can go on.",
    "assumptions": "Assumptions the factory made.",
    "intent": "Intent copied from the ticket, word for word.",
    "assess": ("The intent is not complete yet. Edit the Intent section of the description. Then pass Gate 1 "
               "again: move the ticket to stopped, then back to intent."),
    "spec": "Spec written. Please review it.",
    "plan": "Plan written. Please review it.",
    "build": "Build done. Please review the pull request.",
}


def comment_body(kind: str, fields: Mapping, extra: str = "") -> str:
    """`[AI] <text>`, optional checked agent text, then the marker as the last line (8.8)."""
    text = TEXT.get(kind, kind)
    if kind == "assess" and fields.get("verdict") == "ready":
        text = "Intent check passed: the Intent section is complete."
    if kind == "stop" and fields.get("reason"):
        text = f"Stopped ({fields['reason']}). A person must look at this ticket."
    parts = [f"[AI] {text}"]
    if extra.strip():
        parts.append(extra.strip())
    parts.append(markers.format_marker(kind, dict(fields)))
    return "\n\n".join(parts) + "\n"


def factory_labels(cfg: dict) -> dict[str, str]:
    """label -> state, for every factory state the tracker maps."""
    return {label: state for state, label in cfg["tracker"]["states"].items() if label}


def set_state(tracker, number: int, cfg: dict, target: str, expect_from: Sequence[str] | None = None) -> None:
    """Move to `target`: remove other factory labels first, then add the target.

    Removing first means a concurrent guard sees no factory label (ignored),
    never two (a label mix stops the ticket). With `expect_from`, the move is
    refused unless the current state is one of those (tracker `transition`).
    """
    labels = factory_labels(cfg)
    target_label = cfg["tracker"]["states"].get(target)
    if not target_label:
        raise FactoryExit(Exit.CRASH, f"state {target} has no label on this tracker")
    current = [lb for lb in tracker.get_issue(number).labels if lb in labels]
    if expect_from is not None:
        states = {labels[lb] for lb in current}
        if len(states) != 1 or next(iter(states)) not in expect_from:
            raise FactoryExit(Exit.REFUSED, f"the ticket is in {sorted(states)}, not in {list(expect_from)}")
    for lb in current:
        if lb != target_label:
            tracker.remove_label(number, lb)
    if target_label not in current:
        tracker.add_label(number, target_label)


def apply_actions(tracker, number: int, cfg: dict, actions, extra_text: Mapping[str, str] | None = None) -> None:
    """Run guard or publish actions in order."""
    for a in actions:
        if a.kind == "post_marker":
            tracker.add_comment(number, comment_body(a.marker_kind, a.fields or {},
                                                     (extra_text or {}).get(a.marker_kind, "")))
        elif a.kind == "set_state":
            set_state(tracker, number, cfg, a.state)
        else:
            raise FactoryExit(Exit.CRASH, f"unknown action {a.kind}")
