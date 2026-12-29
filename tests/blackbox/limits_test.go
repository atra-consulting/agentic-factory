package blackbox

// A cap has no upper bound in the config, and two broken job files have one
// exit code. The parity review found these before the Python code was removed.

import (
	"math/big"
	"path/filepath"
	"strings"
	"testing"
)

// hugeNumber does not fit in 64 bits.
func hugeNumber() *big.Int { return new(big.Int).Lsh(big.NewInt(1), 64) }

func TestAgentAHugeTextCapIsNoLimit(t *testing.T) {
	a := newAgentBox(t)
	cfg := sliceConfig(t)
	for _, name := range []string{"max_ticket_chars", "max_comment_chars", "max_question_chars"} {
		set(cfg, hugeNumber(), "caps", name)
	}
	a.project(cfg)
	a.inputs(agentInputs{})
	a.says(specAnswer(t))
	a.export(nil)
	a.exit(a.agent(), 0)
}

// The Python program crashed on a step time limit this large. Go caps it, so
// that no duration overflows.
func TestAgentAHugeStepTimeLimit(t *testing.T) {
	a := newAgentBox(t)
	a.project(set(sliceConfig(t), hugeNumber(), "caps", "step_minutes"))
	a.inputs(agentInputs{})
	a.says(specAnswer(t))
	a.export(nil)
	a.exit(a.agent(), 0)
}

func TestAgentAHugeQuestionCapKeepsTheQuestion(t *testing.T) {
	for _, limit := range []*big.Int{new(big.Int).Lsh(big.NewInt(1), 63), hugeNumber()} {
		a := newAgentBox(t)
		cfg := sliceConfig(t)
		set(cfg, limit, "phases", "intent", "max_questions")
		set(cfg, limit, "caps", "max_intent_chars")
		a.project(cfg)
		a.inputs(agentInputs{phase: "intent"})
		a.says(answerJSON(t, obj("verdict", "not_ready", "reasons", arr("r"), "questions",
			arr(obj("id", "Q1", "text", "Why?", "suggested", nil, "blocks", nil)))))
		a.exit(a.agent(), 0)
		doc := parseJSON(t, a.raw("result.json"))
		equal(t, dig(doc, "reason_ids"), arr("model_not_ready"))
		same(t, len(dig(doc, "questions").([]any)), 1)
	}
}

func TestPublishAHugeIntentCapIsNoLimit(t *testing.T) {
	p := newPublishBox(t)
	p.project(set(sliceConfig(t), hugeNumber(), "caps", "max_intent_chars"))
	p.intentRun()
	equal(t, p.writesNow(), []string{"comment assess", "comment intent", "-factory:intent", "+factory:spec"})
}

// The base archive is read for the patch before the harness record.
func TestPublishABadBaseBeforeABadHarnessRecord(t *testing.T) {
	p := newPublishBox(t)
	p.intentRun()
	p.start("78")
	p.agent(obj("version", 1, "kind", "spec", "change", "7"), adds(t, file{change7 + "/proposal.md", "x\n"}))
	writeFile(t, filepath.Join(p.work, "out", "harness.json"), "{")
	writeFile(t, filepath.Join(p.work, "in", "base.tar"), "")
	r := p.exit(p.publish(), 3)
	contains(t, r.err, "in/base.tar: ")
	equal(t, p.writesNow(), []string{})
}

// A label the tracker cannot take is a mistake in the config, not a refusal.
func TestFailureABadBuildFailedLabelIsACrash(t *testing.T) {
	g := newGuardBox(t)
	g.project(set(sliceConfig(t), strings.Repeat("x", 51), "tracker", "states", "build_failed"))
	r := g.exit(g.failure(failureRun{exits: "guard=0,test=6"}), 1)
	contains(t, r.err, "a label name is 1 to 50 printable characters")
	lacks(t, r.err, "moved to build_failed")
}
