// Package effects changes the tracker: marker comments and state moves (6.1,
// 7.6), as factory/effects.py. Only guard, publish and the failure job call it.
package effects

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/guard"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/markers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/roles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/trackers"
)

var texts = map[string]string{
	"start":       "Run started.",
	"gate1":       "Gate 1 passed: the ticket entered the factory.",
	"gate2":       "Gate 2 passed: the intent is approved.",
	"gate3":       "Gate 3 passed: the spec is approved.",
	"gate4":       "Gate 4 passed: the plan is approved.",
	"stop":        "Stopped. A person must look at this ticket.",
	"questions":   "Questions before the factory can go on.",
	"assumptions": "Assumptions the factory made.",
	"intent":      "Intent copied from the ticket, word for word.",
	"assess": "The intent is not complete yet. Edit the Intent section of the description. Then pass Gate 1 " +
		"again: move the ticket to stopped, then back to intent.",
	"spec":  "Spec written. Please review it.",
	"plan":  "Plan written. Please review it.",
	"build": "Build done. Please review the pull request.",
}

// CommentBody is `[AI] <text>`, optional checked agent text, then the marker
// as the last line (8.8).
func CommentBody(kind string, fields []markers.Field, extra string) (string, error) {
	field := func(name string) string {
		for _, f := range fields {
			if s, ok := f.Value.(string); ok && f.Name == name {
				return s
			}
		}
		return ""
	}
	text, known := texts[kind]
	if !known {
		text = kind
	}
	if kind == "assess" && field("verdict") == "ready" {
		text = "Intent check passed: the Intent section is complete."
	}
	if kind == "stop" && field("reason") != "" {
		text = "Stopped (" + field("reason") + "). A person must look at this ticket."
	}
	parts := []string{"[AI] " + text}
	if stripped := pycompat.Strip(extra); stripped != "" {
		parts = append(parts, stripped)
	}
	line, err := markers.Format(kind, fields)
	if err != nil {
		return "", err
	}
	return strings.Join(append(parts, line), "\n\n") + "\n", nil
}

// SetState moves to target: other factory labels are removed first, then the
// target is added. So a concurrent guard sees no factory label, never two.
// No move removes a stop (ADR-0041); only a person does. With expectFrom, the
// move is refused unless the current state is one of those.
func SetState(tracker trackers.Tracker, key string, cfg *strictjson.Object, target string, expectFrom ...string) error {
	states := roles.Section(cfg, "tracker", "states")
	labels := factoryLabels(cfg)
	targetLabel := roles.Text(states, target)
	if targetLabel == "" {
		return &trackers.ExitError{Code: trackers.ExitCrash, Message: "state " + target + " has no label on this tracker"}
	}
	issue, err := tracker.GetIssue(key)
	if err != nil {
		return err
	}
	var current []string
	for _, label := range issue.Labels {
		if slices.Contains(labels, label) {
			current = append(current, label)
		}
	}
	if target != "stopped" && slices.Contains(current, roles.Text(states, "stopped")) {
		return &trackers.ExitError{Code: trackers.ExitRefused, Message: "the ticket is stopped; no move to " + target}
	}
	if len(expectFrom) > 0 {
		var found []string
		for _, label := range current {
			found = append(found, stateOf(states, label))
		}
		slices.Sort(found)
		found = slices.Compact(found)
		if len(found) != 1 || !slices.Contains(expectFrom, found[0]) {
			return &trackers.ExitError{Code: trackers.ExitRefused,
				Message: "the ticket is in " + list(found) + ", not in " + list(expectFrom)}
		}
	}
	for _, label := range current {
		if label != targetLabel {
			if _, err := tracker.RemoveLabel(key, label); err != nil {
				return err
			}
		}
	}
	if !slices.Contains(current, targetLabel) {
		if _, err := tracker.AddLabel(key, targetLabel); err != nil {
			return err
		}
	}
	return nil
}

// stateOf is the state a label stands for. The last one wins, as in Python.
func stateOf(states *strictjson.Object, label string) string {
	found := ""
	for _, state := range states.Keys {
		if states.Value(state) == label {
			found = state
		}
	}
	return found
}

// list is Python's text of a list of strings.
func list(items []string) string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = pycompat.Repr(item)
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func factoryLabels(cfg *strictjson.Object) []string {
	var labels []string
	if states := roles.Section(cfg, "tracker", "states"); states != nil {
		for _, state := range states.Keys {
			if label, ok := states.Value(state).(string); ok && label != "" {
				labels = append(labels, label)
			}
		}
	}
	return labels
}

// StopTicket does the writes of a terminal stop (ADR-0041): add the stopped
// label, post the comment also if that failed, then remove the other factory
// labels. The first error is returned last.
func StopTicket(tracker trackers.Tracker, key string, cfg *strictjson.Object, body string) error {
	labels, stopped := factoryLabels(cfg), roles.Text(roles.Section(cfg, "tracker", "states"), "stopped")
	_, addLabel := tracker.AddLabel(key, stopped)
	_, comment := tracker.AddComment(key, body)
	remove := func() error {
		// Read again: a YouTrack field holds one value, so the add replaced it.
		issue, err := tracker.GetIssue(key)
		if err != nil {
			return err
		}
		for _, label := range issue.Labels {
			if label != stopped && slices.Contains(labels, label) {
				if _, err := tracker.RemoveLabel(key, label); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return cmp.Or(addLabel, comment, remove())
}

// Apply runs guard actions in order. A move to stopped with its `stop` marker
// is one terminal stop.
func Apply(tracker trackers.Tracker, key string, cfg *strictjson.Object, actions []guard.Action) error {
	if len(actions) == 2 && actions[0].Kind == "set_state" && actions[0].State == "stopped" &&
		actions[1].Kind == "post_marker" && actions[1].MarkerKind == "stop" {
		body, err := CommentBody("stop", actions[1].Fields, "")
		if err != nil {
			return err
		}
		return StopTicket(tracker, key, cfg, body)
	}
	for _, a := range actions {
		switch a.Kind {
		case "post_marker":
			body, err := CommentBody(a.MarkerKind, a.Fields, "")
			if err != nil {
				return err
			}
			if _, err := tracker.AddComment(key, body); err != nil {
				return err
			}
		case "set_state":
			if err := SetState(tracker, key, cfg, a.State); err != nil {
				return err
			}
		default:
			return errors.New("unknown action " + a.Kind)
		}
	}
	return nil
}
