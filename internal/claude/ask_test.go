package claude

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dakort-app/dakort/internal/agent"
)

// askTurn has Claude ask one AskUserQuestion with two options and answers it
// with reply(input), the updatedInput sent back (nil: the input unchanged).
// It returns the tool result Claude saw and its final reply.
func askTurn(t *testing.T, reply func(input json.RawMessage) json.RawMessage) (string, string) {
	t.Helper()
	p := start(t, Options{Cwd: tempCwd(t)})
	var asked int
	l := turn(t, p, `Use the AskUserQuestion tool to ask me exactly one question, "Which colour?", header "Colour", with two options labelled "Red" and "Blue". Then reply with only the colour I chose, one word, or "none" if no choice came back.`, func(e agent.Event) {
		if e.Kind != agent.KindPermission {
			return
		}
		asked++
		t.Logf("permission: tool=%s input=%s", e.Permission.Tool, e.Permission.Input)
		if e.Permission.Tool != "AskUserQuestion" {
			p.Deny(e.Permission.ID, "Only AskUserQuestion is allowed here.")
			return
		}
		if err := p.Allow(e.Permission.ID, reply(e.Permission.Input)); err != nil {
			t.Error(err)
		}
	})
	if asked == 0 {
		t.Fatal("no AskUserQuestion permission request")
	}
	var result string
	for _, e := range l.events {
		if e.Kind == agent.KindUser && strings.Contains(string(e.Raw), "tool_result") {
			result = string(e.Raw)
			t.Logf("tool result: %s", e.Raw)
		}
	}
	exitOf(t, p)
	return result, oneWord(l.result.Text)
}

// An answer goes back as updatedInput with an answers map from each
// question's text to the chosen label; the tool result carries it.
func TestAskUserQuestionAnswer(t *testing.T) {
	t.Parallel()
	result, said := askTurn(t, func(in json.RawMessage) json.RawMessage {
		var v map[string]any
		if err := json.Unmarshal(in, &v); err != nil {
			t.Fatal(err)
		}
		answers := map[string]string{}
		for _, q := range v["questions"].([]any) {
			answers[q.(map[string]any)["question"].(string)] = "Blue"
		}
		v["answers"] = answers
		b, _ := json.Marshal(v)
		return b
	})
	if said != "blue" || !strings.Contains(result, "Blue") {
		t.Errorf("said %q, tool result %s", said, result)
	}
}

// What Allow alone (today's card) gives Claude: no choice.
func TestAskUserQuestionAllowOnly(t *testing.T) {
	t.Parallel()
	result, said := askTurn(t, func(json.RawMessage) json.RawMessage { return nil })
	t.Logf("allow only: said %q, result %s", said, result)
	if said == "blue" || said == "red" {
		t.Errorf("a choice came back without an answer: %q", said)
	}
}
