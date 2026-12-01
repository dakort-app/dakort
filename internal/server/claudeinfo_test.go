package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The initialize answer of claude 2.1.307 (2026-10-28), trimmed: the
// aliases come first, then older models by full id, which the picker
// lists behind More models.
const initAnswer = `{"commands":[],"models":[
{"value":"default","resolvedModel":"claude-sonnet-5-5","displayName":"Default (recommended)","description":"Sonnet 5.5 · Efficient for routine tasks","supportsEffort":true,"supportedEffortLevels":["low","medium","high","xhigh","max"]},
{"value":"opus","resolvedModel":"claude-opus-5-5","displayName":"Opus 5.5","description":"For complex work and everyday tasks","supportsEffort":true,"supportedEffortLevels":["low","medium","high","xhigh","max"]},
{"value":"fable","resolvedModel":"claude-fable-5-1","displayName":"Fable 5.1","description":"For your toughest challenges","supportedEffortLevels":["low","medium","high","xhigh","max"]},
{"value":"haiku","resolvedModel":"claude-haiku-5-5","displayName":"Haiku 5.5","description":"Fastest for quick answers"},
{"value":"claude-haiku-4-5-20251001","resolvedModel":"claude-haiku-4-5-20251001","displayName":"Haiku 4.5","description":"Fastest for quick answers","supportsThinkingOff":true},
{"value":"claude-opus-5","resolvedModel":"claude-opus-5","displayName":"Opus 5","description":"Best for everyday, complex tasks"}
]}`

// A resumed Claude turn names its model (a resume without --model kept the
// old one): Default as the CLI would decide it for the folder, else the
// CLI's own "default". A new session with no pick names none.
func TestTurnModel(t *testing.T) {
	isolateCLIHomes(t)
	t.Setenv("ANTHROPIC_MODEL", "")
	dir := t.TempDir()
	write := func(path, body string) {
		os.MkdirAll(filepath.Dir(path), 0o700)
		os.WriteFile(path, []byte(body), 0o600)
	}
	if got := turnModel("", true, dir); got != "default" {
		t.Errorf("no settings: %q", got)
	}
	home, _ := os.UserHomeDir()
	write(filepath.Join(home, ".claude", "settings.json"), `{"model":"opus"}`)
	if got := turnModel("", true, dir); got != "opus" {
		t.Errorf("user settings: %q", got)
	}
	if got := turnModel("", false, dir); got != "" {
		t.Errorf("new session: %q", got)
	}
	if got := turnModel("claude-fable-5-1", true, dir); got != "claude-fable-5-1" {
		t.Errorf("picked: %q", got)
	}

	// The order measured on 2026-11-30 (claude 2.1.333).
	write(filepath.Join(dir, ".claude", "settings.json"), `{"model":"haiku"}`)
	if got := claudeDefault(dir); got != (modelDefault{"haiku", "project"}) {
		t.Errorf("project over user: %+v", got)
	}
	write(filepath.Join(dir, ".claude", "settings.local.json"), `{"model":"sonnet"}`)
	if got := claudeDefault(dir); got != (modelDefault{"sonnet", "project"}) {
		t.Errorf("local over project: %+v", got)
	}
	t.Setenv("ANTHROPIC_MODEL", "fable")
	if got := claudeDefault(dir); got != (modelDefault{"fable", "env"}) {
		t.Errorf("variable over files: %+v", got)
	}
	write(filepath.Join(home, ".claude", "settings.json"), `{"model":"opus","env":{"ANTHROPIC_MODEL":"haiku"}}`)
	if got := claudeDefault(dir); got != (modelDefault{"haiku", "settings"}) {
		t.Errorf("an env block over the variable: %+v", got)
	}
	if got := turnModel("", true, dir); got != "haiku" {
		t.Errorf("resume: %q", got)
	}
}

// Only the sent prompt's echo is tagged with it, not a queued notice the
// held process echoes in the same moment.
func TestIsEcho(t *testing.T) {
	cases := []struct {
		echo, prompt string
		want         bool
	}{
		{"just tell me the text", "just tell me the text", true},
		{"look\n[Image #1]", "look", true},
		{"<task-notification>\n<task-id>b1</task-id>", "just tell me the text", false},
		{"", "hi", true},       // Codex's echo has no text
		{"anything", "", true}, // images only
	}
	for _, c := range cases {
		if got := isEcho(c.echo, c.prompt); got != c.want {
			t.Errorf("isEcho(%q, %q) = %v", c.echo, c.prompt, got)
		}
	}
}

func TestParseClaudeModels(t *testing.T) {
	info := parseClaudeModels(json.RawMessage(initAnswer))
	if info == nil {
		t.Fatal("no models")
	}
	if info.DefaultModel != "claude-sonnet-5-5" {
		t.Errorf("default: %q", info.DefaultModel)
	}
	if len(info.Models) != 5 || info.Models[4].ID != "claude-opus-5" || info.Models[4].Label != "Opus 5" || info.Models[0].ID != "opus" || info.Models[0].Full != "claude-opus-5-5" || info.Models[0].Label != "Opus 5.5" ||
		info.Models[1].ID != "fable" || len(info.Models[1].Efforts) != 5 || info.Models[2].ID != "haiku" || info.Models[2].Efforts != nil {
		t.Errorf("models: %+v", info.Models)
	}
	if parseClaudeModels(json.RawMessage(`{"commands":[]}`)) != nil {
		t.Error("an answer without models should give nil")
	}
}
