package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// claudeDefault is the model a Claude session in folder cwd runs when none
// is picked, and where that comes from, as the CLI decides it (measured
// 2026-11-30, claude 2.1.333, a new session with no --model): ANTHROPIC_MODEL
// in a settings file's env block first, then the variable in the process's
// environment, then a settings file's model. Between files the folder's
// .claude/settings.local.json wins over its .claude/settings.json, which
// wins over ~/.claude/settings.json. Empty when none says: the CLI's own
// default then.
//
// From is "project" (a file in the folder), "env" (the variable) or
// "settings" (the person's own file), so the picker can say why.
type modelDefault struct {
	Model string `json:"model"`
	From  string `json:"from"`
}

func claudeDefault(cwd string) modelDefault {
	type layer struct {
		from string
		st   claudeSettings
	}
	var layers []layer // strongest first
	if cwd != "" {
		for _, name := range []string{"settings.local.json", "settings.json"} {
			layers = append(layers, layer{"project", readSettingsFile(filepath.Join(cwd, ".claude", name))})
		}
	}
	layers = append(layers, layer{"settings", readClaudeSettings()})
	for _, l := range layers {
		if m := strings.TrimSpace(l.st.Env["ANTHROPIC_MODEL"]); m != "" {
			return modelDefault{m, l.from}
		}
	}
	if m := strings.TrimSpace(os.Getenv("ANTHROPIC_MODEL")); m != "" {
		return modelDefault{m, "env"}
	}
	for _, l := range layers {
		if m := strings.TrimSpace(l.st.Model); m != "" {
			return modelDefault{m, l.from}
		}
	}
	return modelDefault{}
}

func readSettingsFile(path string) claudeSettings {
	var st claudeSettings
	if data, err := os.ReadFile(path); err == nil {
		json.Unmarshal(data, &st)
	}
	return st
}

// turnModel is the --model a Claude turn names: the session's pick. With
// none, a new session names nothing (the CLI then reads the same sources
// claudeDefault does), but a resumed one must name it: a resume without
// --model kept the model the session last ran (measured 2026-11-30, claude
// 2.1.332: the chip said Opus 5.5, the turns ran Fable 5.1). With no source
// it names "default", the CLI's own (measured to work on a resume).
func turnModel(picked string, resume bool, cwd string) string {
	if picked != "" || !resume {
		return picked
	}
	if d := claudeDefault(cwd); d.Model != "" {
		return d.Model
	}
	return "default"
}

// GET /api/claude/default?cwd=D: what Default means for a Claude session
// in folder D, for the model chip. {"model":"","from":""} when the CLI's
// own default applies.
func (s *Server) handleClaudeDefault(w http.ResponseWriter, r *http.Request) {
	cwd := r.URL.Query().Get("cwd")
	if cwd != "" && !filepath.IsAbs(cwd) {
		http.Error(w, "cwd must be an absolute path", http.StatusBadRequest)
		return
	}
	writeJSON(w, claudeDefault(cwd))
}
