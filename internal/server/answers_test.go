package server

import (
	"encoding/json"
	"testing"
)

func TestWithAnswers(t *testing.T) {
	in := json.RawMessage(`{"questions":[{"question":"Which colour?","options":[{"label":"Red"}]}]}`)
	out, err := withAnswers(in, map[string]string{"Which colour?": "Red"})
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Questions []any             `json:"questions"`
		Answers   map[string]string `json:"answers"`
	}
	if err := json.Unmarshal(out, &v); err != nil || len(v.Questions) != 1 || v.Answers["Which colour?"] != "Red" {
		t.Fatalf("got %s (%v)", out, err)
	}
	for _, bad := range []string{``, `null`, `[1]`, `"x"`} {
		if _, err := withAnswers(json.RawMessage(bad), map[string]string{"q": "a"}); err == nil {
			t.Errorf("input %q: no error", bad)
		}
	}
}
