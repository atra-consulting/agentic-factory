// Package guard is the guard as a pure function, as factory/guard.py. Design
// 7.5, 7.6, 7.7, 8.8, 12.9, 12.10.
//
//	Decide(snapshot) -> Decision
//
// The snapshot holds everything the guard reads. The guard makes no call.
// The reason texts, marker fields and guard.json match the Python program.
package guard

import (
	"cmp"
	"errors"
	"math/big"
	"slices"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/markers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pattern"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/roles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// --- snapshot ------------------------------------------------------------------

// LabelEvent is one label added or removed.
type LabelEvent struct {
	ID, Actor  string
	ActorIsBot bool
	Label      string
	Added      bool
	At         int64 // Unix seconds
}

// Comment is one ticket comment.
type Comment struct {
	ID, Author  string
	AuthorIsBot bool
	Body        string
	At          int64
	Edited      bool
	EditedAt    *int64 // last edit time, when the host gives one
}

// EffectiveAt is the time an edited comment counts as input.
func (c Comment) EffectiveAt() int64 {
	if c.EditedAt == nil || *c.EditedAt == 0 {
		return c.At
	}
	return max(c.At, *c.EditedAt)
}

// Commit is one commit on the factory branch.
type Commit struct {
	SHA     string
	Parents []string
	Added   []string // paths the commit adds
	Changed []string // paths it modifies, deletes or renames
}

// PullRequest is the pull request of the factory branch.
type PullRequest struct {
	Number       int64
	Open, Merged bool
}

// Snapshot is what the guard reads. Empty strings mean none for BranchHead,
// DefaultHead, PhaseHint and FrameworkHint.
type Snapshot struct {
	Key, RunID, Ref string // Ref: the branch the workflow runs on
	Now             int64
	Config          *strictjson.Object // effective config
	Title, Body     string
	Reporter        string
	IssueOpen       bool
	Labels          []string
	BodyEditedAt    *int64
	LabelEvents     []LabelEvent
	Comments        []Comment
	GroupMembers    roles.Members
	BranchHead      string
	Commits         map[string]Commit
	OnDefaultBranch map[string]bool
	FilesHashes     map[string]string // commit -> hash of the files it adds
	PR              *PullRequest
	DefaultHead     string
	PhaseHint       string
	FrameworkHint   string
}

// --- decision ------------------------------------------------------------------

// The exit codes of a decision.
const (
	ExitOK      = 0
	ExitRefused = 2
	ExitIgnored = 10
)

// Action is "post_marker" or "set_state".
type Action struct {
	Kind       string
	MarkerKind string
	Fields     []markers.Field
	State      string
}

// Decision is run, move, ignore or refuse.
type Decision struct {
	Outcome   string
	ExitCode  int
	Reason    string
	Phase     string // "" for none
	Actions   []Action
	GuardFile *strictjson.Object
}

func ignore(reason string) Decision {
	return Decision{Outcome: "ignore", ExitCode: ExitIgnored, Reason: reason}
}

func refused(reason string) Decision {
	return Decision{Outcome: "refuse", ExitCode: ExitRefused, Reason: reason}
}

func setState(state string) Action { return Action{Kind: "set_state", State: state} }

func post(kind string, fields []markers.Field) Action {
	return Action{Kind: "post_marker", MarkerKind: kind, Fields: fields}
}

// refuse is a refusal: one `stop` marker and the stopped state (7.6), exit 2.
func (x *context) refuse(reason, detail, phase string) Decision {
	fields := append(x.botFields(phase, x.runKey(phase, nil)), markers.Field{Name: "reason", Value: reason})
	d := refused(reason + ": " + detail)
	// The label goes first: its history is a second record of the stop (ADR-0041).
	d.Phase, d.Actions = phase, []Action{setState("stopped"), post("stop", fields)}
	return d
}

// --- context -------------------------------------------------------------------

var phaseOfState = map[string]string{
	"intent": "intent", "intent_waiting": "intent", "intent_review": "intent",
	"spec": "spec", "spec_waiting": "spec", "spec_review": "spec",
	"plan": "plan", "plan_waiting": "plan", "plan_review": "plan",
	"build": "build", "build_waiting": "build", "build_failed": "build",
	"code_review": "build", "test": "test",
}

var (
	gateOfPhase       = map[string]string{"spec": "gate2", "plan": "gate3", "build": "gate4"}
	docKindBefore     = map[string]string{"spec": "intent", "plan": "spec", "build": "plan"}
	reviewStateBefore = map[string]string{"spec": "intent_review", "plan": "spec_review", "build": "plan_review"}
	approversOfGate   = map[string]string{"gate2": "intent_approvers", "gate3": "spec_approvers", "gate4": "plan_approvers"}
	resultTargets     = []struct{ kind, extra, target string }{
		{"questions", "", "{phase}_waiting"},
		{"assess", "not_ready", "{phase}_waiting"},
		{"intent", "drafted", "intent_review"},
		{"spec", "", "spec_review"},
		{"plan", "", "plan_review"},
		{"build", "", "code_review"},
	}
)

type found struct {
	comment Comment
	marker  *markers.Marker
}

func (m *found) kind() string { return m.marker.Kind }

// f is a field of the marker, or "".
func (m *found) f(name string) string {
	s, _ := m.marker.Fields[name].(string)
	return s
}

func (m *found) number(name string) *big.Int {
	n, ok := new(big.Int).SetString(m.f(name), 10)
	if !ok {
		return new(big.Int)
	}
	return n
}

type context struct {
	s            *Snapshot
	cfg          *strictjson.Object
	bot          string
	stateOfLabel map[string]string
	resetAt      int64
	resetIndex   int
	valid        []*found
}

func newContext(s *Snapshot) *context {
	x := &context{s: s, cfg: s.Config, bot: roles.Text(roles.Section(s.Config, "tracker"), "bot_account_id"),
		stateOfLabel: map[string]string{}, resetIndex: -1}
	if states := roles.Section(s.Config, "tracker", "states"); states != nil {
		for _, state := range states.Keys {
			if label, ok := states.Value(state).(string); ok {
				x.stateOfLabel[label] = state
			}
		}
	}
	return x
}

func (x *context) label(state string) string {
	return roles.Text(roles.Section(x.cfg, "tracker", "states"), state)
}

func (x *context) inRole(user, role string) bool {
	return roles.InRole(x.cfg, user, role, x.s.GroupMembers)
}

// botMarkers reads the markers in the bot's comments. A bad marker stops the run.
func (x *context) botMarkers(since int64) ([]*found, error) {
	var out []*found
	for _, c := range x.s.Comments {
		if c.At < since || c.Author != x.bot || !c.AuthorIsBot {
			continue
		}
		m, err := markers.Extract(c.Body)
		if err != nil {
			return nil, err
		}
		if m == nil {
			continue
		}
		f := &found{c, m}
		if f.f("key") != x.s.Key {
			return nil, errors.New("marker for key " + f.f("key") + " on this ticket")
		}
		out = append(out, f)
	}
	return out, nil
}

// validMarkers sets valid to the unedited bot markers since the reset.
func (x *context) validMarkers() error {
	all, err := x.botMarkers(x.resetAt)
	if err != nil {
		return err
	}
	x.valid = nil
	for _, m := range all {
		if !m.comment.Edited {
			x.valid = append(x.valid, m)
		}
	}
	return nil
}

// humanComments are the authorized `[Human]` comments, sorted by the time
// they count. Only a valid `local-*` marker makes a comment not count (7.5).
func (x *context) humanComments(since int64) []Comment {
	var out []Comment
	for _, c := range x.s.Comments {
		if c.EffectiveAt() < since || c.AuthorIsBot || c.Author == x.bot {
			continue
		}
		if !roles.IsCommentAuthor(x.cfg, c.Author, x.s.GroupMembers) {
			continue
		}
		if m, err := markers.Extract(c.Body); err == nil && m != nil && strings.HasPrefix(m.Kind, "local-") {
			continue
		}
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(a, b Comment) int {
		return cmp.Or(cmp.Compare(a.EffectiveAt(), b.EffectiveAt()), strings.Compare(a.ID, b.ID))
	})
	return out
}

// runKey uses the latest approved commit when approved is nil.
func (x *context) runKey(phase string, approved *string) string {
	input := ""
	if humans := x.humanComments(x.resetAt); len(humans) > 0 {
		input = humans[len(humans)-1].ID
	}
	if approved == nil {
		commit := x.approvedCommit()
		approved = &commit
	}
	return markers.RunKey(x.s.Key, phase, input, *approved)
}

func (x *context) botFields(phase, runkey string) []markers.Field {
	return []markers.Field{{Name: "key", Value: x.s.Key}, {Name: "phase", Value: phase},
		{Name: "run", Value: x.s.RunID}, {Name: "runkey", Value: runkey}}
}

func (x *context) approvedCommit() string {
	if gate := x.latest("gate2", "gate3", "gate4"); gate != nil {
		return gate.f("commit")
	}
	return ""
}

// terminalStop ends the ticket's factory life. `test_failed` does not: that
// one sends the ticket to build_failed, which resumes (7.6).
func (x *context) terminalStop() bool {
	return slices.ContainsFunc(x.valid, func(m *found) bool { return m.kind() == "stop" && m.f("reason") != "test_failed" })
}

func (x *context) latest(kinds ...string) *found {
	for i := len(x.valid) - 1; i >= 0; i-- {
		if slices.Contains(kinds, x.valid[i].kind()) {
			return x.valid[i]
		}
	}
	return nil
}

// labelMovesInto are the moves since the last valid reset: older never count.
func (x *context) labelMovesInto(state string) []LabelEvent {
	label := x.label(state)
	var out []LabelEvent
	for _, e := range x.s.LabelEvents {
		if e.Added && e.Label == label && e.At >= x.resetAt {
			out = append(out, e)
		}
	}
	return out
}

// reset sets resetAt: a Gate 1 actor moved the ticket out of stopped (7.6).
func (x *context) reset() {
	x.resetAt, x.resetIndex = 0, -1
	for i, e := range x.s.LabelEvents {
		if !e.Added && x.isStoppedLabel(e.Label) && !e.ActorIsBot && e.Actor != x.bot && x.inRole(e.Actor, "gate1_actors") {
			x.resetAt, x.resetIndex = e.At, i
		}
	}
}

// isStoppedLabel: GitHub label names ignore case. ASCII only, as Python does it.
func (x *context) isStoppedLabel(label string) bool {
	lower := func(s string) string {
		return strings.Map(func(r rune) rune {
			if 'A' <= r && r <= 'Z' {
				return r + 'a' - 'A'
			}
			return r
		}, s)
	}
	return lower(label) == lower(x.label("stopped"))
}

// stoppedInHistory: the stopped label was added after the last reset, by
// anyone. By position in the history, not by time (ADR-0041).
func (x *context) stoppedInHistory() bool {
	return slices.ContainsFunc(x.s.LabelEvents[x.resetIndex+1:], func(e LabelEvent) bool {
		return e.Added && x.isStoppedLabel(e.Label)
	})
}

// --- main ----------------------------------------------------------------------

func listRepr(items []string) string {
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = pycompat.Repr(s)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func sorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

// Decide is the guard.
func Decide(s *Snapshot) (Decision, error) {
	cfg := s.Config
	if cfg.Value("enabled") != true {
		return ignore("not_enabled: `enabled` is false (kill switch, 12.10)"), nil
	}
	if s.Ref != roles.Text(roles.Section(cfg, "git_host"), "default_branch") {
		return refused("ref " + s.Ref + " is not the default branch"), nil
	}
	keyPattern, problem := pattern.Compile(roles.Text(cfg, "key_pattern"), false)
	if problem != "" {
		return Decision{}, errors.New("key_pattern: " + problem)
	}
	if !keyPattern.FullMatch(s.Key) {
		return refused("key " + pycompat.Repr(s.Key) + " does not match key_pattern"), nil
	}
	x := newContext(s)

	// After a reset, older bot markers and label moves no longer count. The
	// history comes first, so a stopped ticket gets no new `stop` (ADR-0041).
	x.reset()
	if s.IssueOpen && x.stoppedInHistory() {
		return ignore("the stopped label was added after the last reset"), nil
	}

	// State from labels. Unknown factory labels and mixes stop the ticket.
	prefix := factoryLabelPrefix(cfg)
	states, unknown := map[string]bool{}, map[string]bool{}
	for _, label := range s.Labels {
		if state, ok := x.stateOfLabel[label]; ok {
			states[state] = true
		} else if prefix != "" && strings.HasPrefix(label, prefix) {
			unknown[label] = true
		}
	}
	if len(unknown) > 0 {
		return x.refuse("bad_transition", "unknown factory label "+sorted(unknown)[0], "intent"), nil
	}

	if !s.IssueOpen {
		return ignore("ticket is closed"), nil
	}
	if states["stopped"] {
		return ignore("ticket is stopped"), nil
	}

	if err := x.validMarkers(); err != nil {
		x.valid = nil
		return x.refuse("marker_edited", "bad bot marker: "+err.Error(), "intent"), nil
	}
	for _, c := range s.Comments {
		if c.At < x.resetAt || c.Author != x.bot || !c.Edited {
			continue
		}
		m, err := markers.Extract(c.Body)
		if err != nil {
			return x.refuse("marker_edited", "bot comment "+c.ID+" was edited", "intent"), nil
		}
		if m != nil {
			return x.refuse("marker_edited", "bot marker comment "+c.ID+" was edited", "intent"), nil
		}
		// A comment with no marker left may have been a stop (ADR-0041).
		if len(states) > 0 {
			return x.refuse("marker_edited", "bot comment "+c.ID+" was edited", "intent"), nil
		}
	}

	// A stop after the reset ends the ticket's factory life until a person resets it.
	if x.terminalStop() {
		return ignore("a stop marker exists"), nil
	}
	if len(states) == 0 {
		return ignore("ticket is in backlog; refine is not in the slice"), nil
	}

	state, stop := x.currentState(states)
	if stop != nil {
		return *stop, nil
	}
	if state == "test" {
		return x.refuse("bad_transition", "the test phase is not in the slice", "build"), nil
	}
	if state == "code_review" {
		return x.codeReview(), nil
	}

	// Gate 1 and the ticket hash.
	gate1 := x.latest("gate1")
	if gate1 == nil {
		if state != "intent" {
			return x.refuse("bad_transition", "ticket is in "+state+" with no gate1 marker", "intent"), nil
		}
		return x.gate1(), nil
	}
	phase := phaseOfState[state]
	if gate1.f("tickethash") != markers.TicketHash(s.Title, s.Body) {
		return x.refuse("ticket_changed", "summary or description changed after Gate 1", phase), nil
	}

	switch state {
	case "intent_waiting", "spec_waiting", "plan_waiting", "build_waiting", "build_failed",
		"intent_review", "spec_review", "plan_review":
		return x.waitingOrReview(state, phase)
	}

	// Working states: intent, spec, plan, build.
	if gate, gated := gateOfPhase[phase]; gated {
		doc, gateMarker := x.latest(docKindBefore[phase]), x.latest(gate)
		if doc == nil {
			return x.refuse("bad_transition", state+" without a "+docKindBefore[phase]+" marker", phase), nil
		}
		if gateMarker == nil || gateMarker.comment.At < doc.comment.At {
			return x.verifyGate(phase, gate, doc)
		}
	}
	if bad := x.entryProblem(state, phase); bad != "" {
		return x.refuse("bad_transition", bad, phase), nil
	}
	bad, err := x.chainForRun(phase)
	if err != nil {
		return Decision{}, err
	}
	if bad != nil {
		return x.refuse(bad.reason, bad.detail, phase), nil
	}
	return x.work(phase, state), nil
}

// entryProblem: a working state is entered by our bot (resume, move back,
// result move) or by the person whose gate move the guard verified (7.6).
func (x *context) entryProblem(state, phase string) string {
	moves := x.labelMovesInto(state)
	if len(moves) == 0 {
		return state + " has no labeled event"
	}
	last := moves[len(moves)-1]
	if last.ActorIsBot && last.Actor == x.bot {
		return ""
	}
	gate := gateOfPhase[phase]
	if phase == "intent" {
		gate = "gate1"
	}
	var g *found
	if gate != "" {
		g = x.latest(gate)
	}
	if g != nil {
		who := g.f("approver")
		if gate == "gate1" {
			who = g.f("actor")
		}
		if who == last.Actor && g.comment.At >= last.At && !last.ActorIsBot {
			return ""
		}
	}
	return last.Actor + " moved the ticket into " + state + "; only the bot or the verified gate move may"
}

type problem struct{ reason, detail string }

// chainForRun is 7.5 for runs in a gated phase: the gate binds the latest
// document before it, and the chain up to it holds.
func (x *context) chainForRun(phase string) (*problem, error) {
	gateKind, gated := gateOfPhase[phase]
	if !gated {
		return nil, nil
	}
	doc, gate := x.latest(docKindBefore[phase]), x.latest(gateKind)
	if doc == nil || gate == nil || gate.f("commit") != doc.f("commit") || gate.comment.At < doc.comment.At {
		name := "document"
		if doc != nil {
			name = doc.kind()
		}
		return &problem{"approval_void", "the " + gateKind + " approval does not bind the latest " + name}, nil
	}
	return x.verifyChain(phase, doc, true)
}

// factoryLabelPrefix is the shared prefix of the mapped labels, or "".
func factoryLabelPrefix(cfg *strictjson.Object) string {
	states := roles.Section(cfg, "tracker", "states")
	if states == nil {
		return ""
	}
	var prefix []rune
	first := true
	for _, state := range states.Keys {
		label, ok := states.Value(state).(string)
		if !ok {
			continue
		}
		if first {
			prefix, first = []rune(label), false
			continue
		}
		for !strings.HasPrefix(label, string(prefix)) {
			prefix = prefix[:len(prefix)-1]
		}
	}
	if s := string(prefix); strings.HasSuffix(s, ":") {
		return s
	}
	return ""
}

func (x *context) currentState(states map[string]bool) (string, *Decision) {
	names := sorted(states)
	if len(names) == 1 {
		return names[0], nil
	}
	// Two labels: only a gate move in progress, made by one `labeled` event that
	// added the target while the source was the only other factory label (7.3).
	if len(names) == 2 {
		for i := len(x.s.LabelEvents) - 1; i >= 0; i-- {
			e := x.s.LabelEvents[i]
			target, ok := x.stateOfLabel[e.Label]
			if !e.Added || !ok {
				continue
			}
			source := names[0]
			if source == target {
				source = names[1]
			}
			if states[target] && reviewStateBefore[phaseOfState[target]] == source {
				return target, nil
			}
			break
		}
	}
	d := x.refuse("label_mix", "factory labels "+listRepr(names), "intent")
	return "", &d
}

// --- gate 1 --------------------------------------------------------------------

func (x *context) gate1() Decision {
	s := x.s
	moves := x.labelMovesInto("intent")
	if len(moves) == 0 {
		return x.refuse("bad_transition", "intent label with no labeled event", "intent")
	}
	move := moves[len(moves)-1]
	switch {
	case move.ActorIsBot || move.Actor == x.bot:
		return x.refuse("actor_not_allowed", "the bot cannot pass Gate 1", "intent")
	case !x.inRole(move.Actor, "gate1_actors"):
		return x.refuse("actor_not_allowed", move.Actor+" is not in gate1_actors", "intent")
	case !x.inRole(s.Reporter, "reporters"):
		return x.refuse("actor_not_allowed", "reporter "+s.Reporter+" is not in reporters", "intent")
	case s.BodyEditedAt != nil && *s.BodyEditedAt > move.At:
		return x.refuse("ticket_changed", "the description was edited after the Gate 1 move", "intent")
	}
	none := ""
	runkey := x.runKey("intent", &none)
	fields := append(x.botFields("intent", runkey), markers.Field{Name: "actor", Value: move.Actor},
		markers.Field{Name: "tickethash", Value: markers.TicketHash(s.Title, s.Body)})
	return x.start(startArgs{phase: "intent", runkey: runkey, pre: []Action{post("gate1", fields)}, reason: "Gate 1 passed"})
}

// --- gates 2, 3, 4 -------------------------------------------------------------

func since(events []LabelEvent, at int64) []LabelEvent {
	var out []LabelEvent
	for _, e := range events {
		if e.At >= at {
			out = append(out, e)
		}
	}
	return out
}

func (x *context) verifyGate(phase, gate string, doc *found) (Decision, error) {
	moves := since(x.labelMovesInto(phase), doc.comment.At)
	if len(moves) == 0 {
		return x.refuse("bad_transition", phase+" entered with no labeled event after the "+doc.kind()+" marker", phase), nil
	}
	move := moves[len(moves)-1]

	// Gate 2 can pass by itself (7.7): publish moved the ticket, the guard verifies.
	if gate == "gate2" && move.ActorIsBot && move.Actor == x.bot {
		return x.verifyAutoGate2(doc)
	}
	if move.ActorIsBot || move.Actor == x.bot {
		return x.refuse("actor_not_allowed", "the bot cannot pass "+gate, phase), nil
	}

	// The move must leave the review state, entered after the marker.
	review := reviewStateBefore[phase]
	if len(since(x.labelMovesInto(review), doc.comment.At)) == 0 {
		return x.refuse("bad_transition", review+" was not entered after the "+doc.kind()+" marker", phase), nil
	}
	role := approversOfGate[gate]
	if !x.inRole(move.Actor, role) {
		return x.refuse("actor_not_allowed", move.Actor+" is not in "+role, phase), nil
	}

	// An authorized comment between the marker and the move voids the move (7.5).
	var open []Comment
	for _, c := range x.humanComments(0) {
		if (doc.comment.At < c.At && c.At <= move.At) || (doc.comment.At < c.EffectiveAt() && c.EffectiveAt() <= move.At) {
			open = append(open, c)
		}
	}
	if len(open) > 0 {
		back := docKindBefore[phase]
		runkey := x.runKey(back, nil)
		why := gate + " move void: comment " + open[len(open)-1].ID + " was open"
		if x.processed(runkey) || x.lock(runkey) != nil {
			// A run already answers it, or did: only move back (no second start).
			return Decision{Outcome: "move", ExitCode: ExitOK, Reason: why + "; its run key is taken", Phase: back,
				Actions: []Action{setState(back)}}, nil
		}
		return x.start(startArgs{phase: back, runkey: runkey, pre: []Action{setState(back)}, reason: why}), nil
	}

	if roles.Section(x.cfg, "gates").Value("four_eyes") == true && gate == "gate4" {
		g1, g3 := x.latest("gate1"), x.latest("gate3")
		if (g1 != nil && g1.f("actor") == move.Actor) || (g3 != nil && g3.f("approver") == move.Actor) {
			return x.refuse("actor_not_allowed", "four eyes: the plan approver also passed Gate 1 or Gate 3", phase), nil
		}
	}

	chain, err := x.verifyChain(phase, doc, false)
	if err != nil {
		return Decision{}, err
	}
	if chain != nil {
		return x.refuse(chain.reason, chain.detail, phase), nil
	}

	commit := doc.f("commit")
	runkey := x.runKey(phase, &commit)
	fields := append(x.botFields(phase, runkey), markers.Field{Name: "commit", Value: commit},
		markers.Field{Name: "approver", Value: move.Actor})
	if gate == "gate2" {
		fields = append(fields, markers.Field{Name: "auto", Value: "0"})
	}
	return x.start(startArgs{phase: phase, runkey: runkey, pre: []Action{post(gate, fields)}, reason: gate + " passed",
		approved: commit, approver: move.Actor}), nil
}

// verifyAutoGate2 is 7.7: auto-pass needs every condition. Any miss stops the ticket.
func (x *context) verifyAutoGate2(intent *found) (Decision, error) {
	s := x.s
	gate1 := x.latest("gate1")
	gate1At := gate1.comment.At
	if moves := x.labelMovesInto("intent"); len(moves) > 0 {
		gate1At = moves[len(moves)-1].At
	}
	var problems []string
	if intent.f("source") != "ticket" {
		problems = append(problems, "the intent was drafted, so a person must approve it")
	}
	if !x.inRole(gate1.f("actor"), "intent_approvers") {
		problems = append(problems, "the Gate 1 actor is not an intent approver")
	}
	var assess *found
	for _, m := range x.valid {
		if m.kind() == "assess" && gate1.comment.At <= m.comment.At && m.comment.At <= intent.comment.At {
			assess = m
		}
	}
	if assess == nil || assess.f("verdict") != "ready" {
		problems = append(problems, "no explicit `ready` from the readiness check")
	}
	if len(x.humanComments(gate1.comment.At)) > 0 {
		problems = append(problems, "an authorized comment follows the gate1 marker")
	}
	if s.BodyEditedAt != nil && *s.BodyEditedAt > gate1At {
		problems = append(problems, "the description was edited after Gate 1")
	}
	if len(problems) > 0 {
		return x.refuse("approval_void", strings.Join(problems, "; "), "spec"), nil
	}
	chain, err := x.verifyChain("spec", intent, false)
	if err != nil {
		return Decision{}, err
	}
	if chain != nil {
		return x.refuse(chain.reason, chain.detail, "spec"), nil
	}
	commit := intent.f("commit")
	runkey := x.runKey("spec", &commit)
	fields := append(x.botFields("spec", runkey), markers.Field{Name: "commit", Value: commit},
		markers.Field{Name: "approver", Value: gate1.f("actor")}, markers.Field{Name: "auto", Value: "1"})
	return x.start(startArgs{phase: "spec", runkey: runkey, pre: []Action{post("gate2", fields)},
		reason: "gate2 passed by itself (7.7)", approved: commit}), nil
}

var chainOfPhase = map[string][]string{"intent": {"intent"}, "spec": {"intent"}, "plan": {"intent", "spec"},
	"build": {"intent", "spec", "plan"}}

// verifyChain is 7.5: one commit per document, each on the one before, each
// adding only its own files in one change folder; hashes match; head is the
// document. With allowOwnOutput (a re-run after the gate), the head may also
// be this phase's latest output, one commit on top of the document.
func (x *context) verifyChain(phase string, doc *found, allowOwnOutput bool) (*problem, error) {
	s := x.s
	framework := doc.f("framework")
	if !slices.Contains(roles.Strings(roles.Section(x.cfg, "frameworks"), "enabled"), framework) {
		return &problem{"bad_transition", "framework " + framework + " is not enabled"}, nil
	}
	if s.FrameworkHint != "" && s.FrameworkHint != framework {
		return &problem{"bad_transition", "framework hint " + s.FrameworkHint + " differs from the marker's " + framework}, nil
	}
	block := roles.Section(x.cfg, "frameworks", framework)
	change := doc.f("change")
	if s.BranchHead != doc.f("commit") && !(allowOwnOutput && x.ownOutputHead(phase, doc)) {
		return &problem{"head_changed", "the branch head is not the commit of the latest marker"}, nil
	}

	previous := ""
	for _, kind := range chainOfPhase[phase] {
		m := x.latest(kind)
		if m == nil {
			return &problem{"bad_transition", "no " + kind + " marker"}, nil
		}
		if m.f("change") != change || m.f("framework") != framework {
			return &problem{"bad_transition", "the " + kind + " marker names another change or framework"}, nil
		}
		commit, ok := s.Commits[m.f("commit")]
		if !ok {
			return &problem{"head_changed", "the " + kind + " commit is not on the branch"}, nil
		}
		if len(commit.Parents) != 1 {
			return &problem{"head_changed", "the " + kind + " commit is not exactly one commit"}, nil
		}
		parent := commit.Parents[0]
		if kind == "intent" {
			if !s.OnDefaultBranch[parent] || m.f("base") != parent {
				return &problem{"head_changed", "the intent commit is not on a default-branch base"}, nil
			}
		} else if parent != previous {
			return &problem{"head_changed", "the " + kind + " commit does not sit on the approved commit"}, nil
		}
		if len(commit.Changed) > 0 {
			return &problem{"head_changed", "the " + kind + " commit changes existing files"}, nil
		}
		var bad []string
		for _, p := range commit.Added {
			own, err := fileOfKind(block, change, kind, p)
			if err != nil {
				return nil, err
			}
			if !own {
				bad = append(bad, p)
			}
		}
		if len(bad) > 0 || len(commit.Added) == 0 {
			return &problem{"head_changed", "the " + kind + " commit adds files outside its document: " +
				listRepr(bad[:min(3, len(bad))])}, nil
		}
		hash, hashed := s.FilesHashes[commit.SHA]
		if !hashed || hash != m.f("hash") {
			return &problem{"head_changed", "the " + kind + " files do not match the marker hash"}, nil
		}
		previous = commit.SHA
	}
	return nil, nil
}

func (x *context) ownOutputHead(phase string, doc *found) bool {
	own, gate := x.latest(phase), x.latest(gateOfPhase[phase])
	if own == nil || gate == nil || own.comment.At < gate.comment.At || own.f("commit") != x.s.BranchHead {
		return false
	}
	commit, ok := x.s.Commits[own.f("commit")]
	return ok && slices.Equal(commit.Parents, []string{doc.f("commit")})
}

func fileOfKind(block *strictjson.Object, change, kind, path string) (bool, error) {
	re, bad := pattern.Compile(roles.Text(block, "spec_change_re"), true)
	if bad != "" {
		return false, errors.New("spec_change_re: " + bad)
	}
	group, rel, ok := re.MatchPrefix(path)
	if !ok || group != change {
		return false, nil
	}
	if kind == "intent" {
		return rel == roles.Text(block, "intent_file"), nil
	}
	key := "plan_files"
	if kind == "spec" {
		key = "spec_files"
	}
	for _, p := range roles.Strings(block, key) {
		file, bad := pattern.Compile(p, true)
		if bad != "" {
			return false, errors.New(key + ": " + bad)
		}
		if file.Search(rel) {
			return true, nil
		}
	}
	return false, nil
}

// --- waiting and review states -------------------------------------------------

func (x *context) waitingOrReview(state, phase string) (Decision, error) {
	after := x.resetAt
	if last := x.latest("questions", "assumptions", "assess", "intent", "spec", "plan", "build"); last != nil {
		after = last.comment.At
	}
	var comments []Comment
	for _, c := range x.humanComments(after) {
		if c.EffectiveAt() > after {
			comments = append(comments, c)
		}
	}
	if len(comments) == 0 {
		return ignore(state + ": no new authorized comment"), nil
	}
	approved := x.approvedCommit()
	runkey := x.runKey(phase, &approved)
	if x.processed(runkey) {
		return ignore(state + ": run key " + runkey + " already processed"), nil
	}
	if busy := x.lock(runkey); busy != nil {
		return *busy, nil
	}
	bad, err := x.chainForRun(phase)
	if err != nil {
		return Decision{}, err
	}
	if bad != nil {
		return x.refuse(bad.reason, bad.detail, phase), nil
	}
	return x.start(startArgs{phase: phase, runkey: runkey, pre: []Action{setState(phase)},
		reason: state + ": new comment " + comments[len(comments)-1].ID, approved: approved}), nil
}

// --- working states ------------------------------------------------------------

func (x *context) starts(runkey string) *found {
	var last *found
	for _, m := range x.valid {
		if m.kind() == "start" && m.f("runkey") == runkey {
			last = m
		}
	}
	return last
}

func (x *context) live(start *found) bool {
	return start.number("expires").Cmp(big.NewInt(x.s.Now)) > 0
}

func (x *context) work(phase, state string) Decision {
	approved := x.approvedCommit()
	runkey := x.runKey(phase, &approved)
	var result *found
	for _, m := range x.valid {
		if m.f("runkey") == runkey && m.marker.IsResult() {
			result = m
		}
	}
	if result != nil {
		// Re-trigger after a result: finish the move the result implies (7.6).
		if target := resultTarget(result, phase); target != "" && target != state {
			return Decision{Outcome: "move", ExitCode: ExitOK, Reason: "finish the move to " + target, Phase: phase,
				Actions: []Action{setState(target)}}
		}
		return ignore("run key " + runkey + " already processed")
	}
	if latest := x.starts(runkey); latest != nil {
		if x.live(latest) {
			return ignore("live lock: run " + latest.f("run") + " holds run key " + runkey)
		}
		return x.start(startArgs{phase: phase, runkey: runkey, reason: "re-run after an expired start",
			attempt: new(big.Int).Add(latest.number("attempt"), big.NewInt(1)), approved: approved})
	}
	return x.start(startArgs{phase: phase, runkey: runkey, reason: state + ": run", approved: approved})
}

func resultTarget(m *found, phase string) string {
	if m.kind() == "intent" && m.f("source") == "ticket" {
		return "spec" // publish moves it; the next guard run verifies gate2 (7.7)
	}
	for _, t := range resultTargets {
		if m.kind() == t.kind && (t.extra == "" || m.f("source") == t.extra || m.f("verdict") == t.extra) {
			return strings.ReplaceAll(t.target, "{phase}", phase)
		}
	}
	return ""
}

func (x *context) lock(runkey string) *Decision {
	if start := x.starts(runkey); start != nil && x.live(start) {
		d := ignore("live lock: run " + start.f("run") + " holds run key " + runkey)
		return &d
	}
	return nil
}

func (x *context) processed(runkey string) bool {
	return slices.ContainsFunc(x.valid, func(m *found) bool { return m.f("runkey") == runkey && m.marker.IsResult() })
}

// --- publish's re-verification (6.7) -------------------------------------------

var compared = []string{"ref", "base", "intent", "spec", "plan", "framework", "change", "tickethash", "approver", "phase"}

// repr is Python's repr of a guard.json value.
func repr(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case string:
		return pycompat.Repr(t)
	case bool:
		if t {
			return "True"
		}
		return "False"
	case *big.Int:
		return t.String()
	}
	return strictjson.Dumps(v, strictjson.Style{})
}

func same(a, b any) bool {
	switch t := a.(type) {
	case nil:
		return b == nil
	case string:
		s, ok := b.(string)
		return ok && s == t
	}
	return false
}

// Reverify re-runs the guard logic for a run that is about to publish. It
// returns problems; none means publish may go on. doc is a validated
// in/guard.json. Not compared: the run key, newer comments (6.7).
func Reverify(s *Snapshot, doc *strictjson.Object) ([]string, error) {
	cfg := s.Config
	if cfg.Value("enabled") != true {
		return []string{"kill_switch: enabled is false"}, nil
	}
	var out []string
	if s.Ref != roles.Text(roles.Section(cfg, "git_host"), "default_branch") || !same(doc.Value("ref"), any(s.Ref)) {
		out = append(out, "ref: the run is on "+s.Ref+", guard.json says "+roles.Text(doc, "ref"))
	}
	phase := roles.Text(doc, "phase")
	x := newContext(s)
	states := map[string]bool{}
	for _, label := range s.Labels {
		if state, ok := x.stateOfLabel[label]; ok {
			states[state] = true
		}
	}
	inPhase := len(states) == 1 && states[phase]
	if !s.IssueOpen {
		out = append(out, "the ticket was closed")
	}
	if !inPhase {
		out = append(out, "the ticket left the "+phase+" state: "+listRepr(sorted(states)))
	}
	x.reset()
	if x.stoppedInHistory() {
		out = append(out, "the stopped label was added after the last reset")
	}
	if err := x.validMarkers(); err != nil {
		return append(out, "marker_edited: "+err.Error()), nil
	}
	if slices.ContainsFunc(s.Comments, func(c Comment) bool {
		return c.At >= x.resetAt && c.Author == x.bot && c.AuthorIsBot && c.Edited
	}) {
		out = append(out, "marker_edited: a bot comment was edited")
	}
	if x.terminalStop() {
		out = append(out, "a stop marker exists")
	}
	if inPhase {
		if entry := x.entryProblem(phase, phase); entry != "" {
			out = append(out, entry)
		}
	}

	runkey := roles.Text(doc, "runkey")
	if start := x.starts(runkey); start == nil || start.f("run") != roles.Text(doc, "run") {
		out = append(out, "no start marker of this run for its run key")
	}
	if x.processed(runkey) {
		out = append(out, "the run key already has a result marker")
	}

	want := x.guardFile(phase, runkey, "", "")
	for _, name := range compared {
		if !same(want.Value(name), doc.Value(name)) {
			out = append(out, name+": guard.json says "+repr(doc.Value(name))+", the ticket now says "+repr(want.Value(name)))
		}
	}
	if input := doc.Value("input"); input != nil && !slices.ContainsFunc(x.humanComments(x.resetAt), func(c Comment) bool {
		return same(input, any(c.ID))
	}) {
		out = append(out, "input: the comment the run answers is gone or no longer counts")
	}

	if kind, gated := docKindBefore[phase]; gated {
		prior, gate := x.latest(kind), x.latest(gateOfPhase[phase])
		if prior == nil || gate == nil || gate.f("commit") != prior.f("commit") {
			out = append(out, "the "+gateOfPhase[phase]+" approval does not bind the latest "+kind)
		} else {
			bad, err := x.verifyChain(phase, prior, true)
			if err != nil {
				return nil, err
			}
			if bad != nil {
				out = append(out, bad.reason+": "+bad.detail)
			}
		}
	}
	return out, nil
}

// --- code review ---------------------------------------------------------------

func (x *context) codeReview() Decision {
	switch pr := x.s.PR; {
	case pr == nil:
		return x.refuse("bad_transition", "code review with no pull request", "build")
	case pr.Merged:
		return ignore("the pull request is merged; a person sets done")
	case !pr.Open:
		return x.refuse("bad_transition", "the pull request was closed unmerged", "build")
	}
	return ignore("code review: revise-build is not in the slice")
}

// --- caps and start ------------------------------------------------------------

func (x *context) caps(key string) *big.Int {
	if n, ok := roles.Section(x.cfg, "caps").Value(key).(*big.Int); ok {
		return n
	}
	return new(big.Int)
}

type startArgs struct {
	phase, runkey, reason string
	pre                   []Action
	attempt               *big.Int
	approved, approver    string
}

func (x *context) start(a startArgs) Decision {
	// 12.9: only runs count; ignored triggers cost nothing.
	limit := x.caps("max_runs_per_ticket_per_day")
	dayAgo := x.s.Now - 86400
	runs := 0
	for _, m := range x.valid {
		if m.kind() == "start" && m.comment.At >= dayAgo {
			runs++
		}
	}
	if big.NewInt(int64(runs)).Cmp(limit) >= 0 {
		return x.refuse("cap_reached", big.NewInt(int64(runs)).String()+" runs in 24 hours (cap "+limit.String()+")", a.phase)
	}
	if a.attempt == nil {
		a.attempt = big.NewInt(1)
	}
	// Seven jobs in the workflow outline (11.4), each capped by step_minutes.
	expires := new(big.Int).Mul(x.caps("step_minutes"), big.NewInt(2*7*60))
	expires.Add(expires, big.NewInt(x.s.Now))
	fields := append(x.botFields(a.phase, a.runkey), markers.Field{Name: "attempt", Value: a.attempt.String()},
		markers.Field{Name: "expires", Value: expires.String()})
	return Decision{Outcome: "run", ExitCode: ExitOK, Reason: a.reason, Phase: a.phase,
		Actions: append(slices.Clone(a.pre), post("start", fields)), GuardFile: x.guardFile(a.phase, a.runkey, a.approved, a.approver)}
}

func orNull(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (x *context) guardFile(phase, runkey, approved, newApprover string) *strictjson.Object {
	s := x.s
	commits := map[string]string{}
	for kind, gate := range map[string]string{"intent": "gate2", "spec": "gate3", "plan": "gate4"} {
		if g := x.latest(gate); g != nil {
			commits[kind] = g.f("commit")
		}
	}
	if before, gated := docKindBefore[phase]; gated && approved != "" {
		commits[before] = approved
	}
	framework, change := s.FrameworkHint, ChangeName(s.Key)
	if framework == "" {
		framework = roles.Text(roles.Section(x.cfg, "frameworks"), "default")
	}
	if doc := x.latest("plan", "spec", "intent"); doc != nil {
		framework, change = doc.f("framework"), doc.f("change")
	}
	input := ""
	if humans := x.humanComments(x.resetAt); len(humans) > 0 {
		input = humans[len(humans)-1].ID
	}
	approver := ""
	if phase == "plan" || phase == "build" {
		if g := x.latest(map[string]string{"plan": "gate3", "build": "gate4"}[phase]); g != nil {
			approver = g.f("approver")
		}
		if newApprover != "" {
			approver = newApprover
		}
	}
	base := s.DefaultHead
	if intent := x.latest("intent"); intent != nil {
		base = intent.f("base")
	}
	out := strictjson.NewObject()
	out.Set("version", big.NewInt(1))
	out.Set("key", s.Key)
	out.Set("phase", phase)
	out.Set("run", s.RunID)
	out.Set("runkey", runkey)
	out.Set("ref", s.Ref)
	out.Set("base", orNull(base))
	out.Set("input", orNull(input))
	out.Set("intent", orNull(commits["intent"]))
	out.Set("spec", orNull(commits["spec"]))
	out.Set("plan", orNull(commits["plan"]))
	out.Set("framework", orNull(framework))
	out.Set("change", orNull(change))
	out.Set("tickethash", markers.TicketHash(s.Title, s.Body))
	out.Set("approver", orNull(approver))
	return out
}

// ChangeName is 10.3: the change name is the key in lower case.
func ChangeName(key string) string {
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			return r
		}
		return '-'
	}, pycompat.Lower(key))
}
