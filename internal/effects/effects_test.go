package effects

import (
	"errors"
	"slices"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/adapters"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/guard"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/trackers"
)

var errAdd = errors.New("no label today")

type fake struct {
	trackers.Tracker
	labels  []string
	order   []string
	failAdd bool
}

func (f *fake) GetIssue(string) (*adapters.Issue, error) {
	return &adapters.Issue{Labels: slices.Clone(f.labels)}, nil
}

func (f *fake) AddLabel(_, label string) ([]string, error) {
	f.order = append(f.order, "+"+label)
	if f.failAdd {
		return nil, errAdd
	}
	f.labels = append(f.labels, label)
	return f.labels, nil
}

func (f *fake) RemoveLabel(_, label string) ([]string, error) {
	f.order = append(f.order, "-"+label)
	f.labels = slices.DeleteFunc(f.labels, func(l string) bool { return l == label })
	return f.labels, nil
}

func (f *fake) AddComment(string, string) (*adapters.Comment, error) {
	f.order = append(f.order, "comment")
	return &adapters.Comment{}, nil
}

func config(t *testing.T) *strictjson.Object {
	t.Helper()
	v, err := strictjson.Parse(`{"tracker": {"states": {"spec": "f:spec", "stopped": "f:stopped"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	return v.(*strictjson.Object)
}

var stop = []guard.Action{{Kind: "set_state", State: "stopped"}, {Kind: "post_marker", MarkerKind: "stop"}}

func TestStopAddsTheLabelFirst(t *testing.T) {
	f := &fake{labels: []string{"f:spec"}}
	err := StopTicket(f, "1", config(t), "body")
	if want := []string{"+f:stopped", "comment", "-f:spec"}; err != nil || !slices.Equal(f.order, want) {
		t.Fatal(err, f.order)
	}
}

func TestAFailedLabelAddStillPostsTheStop(t *testing.T) {
	f := &fake{labels: []string{"f:spec"}, failAdd: true}
	err := StopTicket(f, "1", config(t), "body")
	if !errors.Is(err, errAdd) || !slices.Contains(f.order, "comment") {
		t.Fatal(err, f.order)
	}
}

func TestNoMoveRemovesAStop(t *testing.T) {
	f := &fake{labels: []string{"f:stopped"}}
	err := SetState(f, "1", config(t), "spec")
	var exit *trackers.ExitError
	if !errors.As(err, &exit) || exit.Code != trackers.ExitRefused || len(f.order) != 0 {
		t.Fatal(err, f.order)
	}
}

// Carried over from tests/test_guard_cmd.py.
func TestSetStateExpectsItsSourceAndKeepsOtherLabels(t *testing.T) {
	v, err := strictjson.Parse(`{"tracker": {"states": {"plan": "f:plan", "spec": "f:spec",
		"plan_review": "f:plan-review", "spec_review": "f:spec-review"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	cfg := v.(*strictjson.Object)
	f := &fake{labels: []string{"bug", "f:spec"}}
	err = SetState(f, "1", cfg, "plan_review", "plan")
	var exit *trackers.ExitError
	if !errors.As(err, &exit) || exit.Code != trackers.ExitRefused || len(f.order) != 0 {
		t.Fatal(err, f.order)
	}
	if err := SetState(f, "1", cfg, "spec_review", "spec"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"bug", "f:spec-review"}; !slices.Equal(f.labels, want) {
		t.Error(f.labels)
	}
}
