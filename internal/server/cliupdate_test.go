package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dakort-app/dakort/internal/index"
)

// What came of a run, from the versions before and after and what the
// CLI printed (Claude's words as measured on 2026-11-29 on a native
// install; on Homebrew and winget it answers "up to date" with no
// version and changes nothing).
func TestJudgeCLIUpdate(t *testing.T) {
	native := installer{}
	brew := installer{"brew upgrade --cask claude-code", true}
	npm := installer{"npm install -g @openai/codex@latest", false}
	cases := []struct {
		name     string
		pm       installer
		was, now string
		out      string
		err      error
		state    string
		version  string
		said     string
		command  string
	}{
		{"claude", native, "2.1.332", "2.1.332", "Current version: 2.1.332\r\nChecking for updates to latest version…\r\nClaude Code is up to date (2.1.332)\r\n", nil, "current", "2.1.332", "Claude Code is up to date (2.1.332)", ""},
		{"claude", native, "2.1.332", "2.1.333", "Current version: 2.1.332\nSuccessfully updated from 2.1.332 to version 2.1.333\n\n", nil, "updated", "2.1.333", "Successfully updated from 2.1.332 to version 2.1.333", ""},
		{"claude", brew, "2.1.330", "2.1.330", "Claude is up to date!\n", nil, "managed", "2.1.330", "Claude is up to date!", "brew upgrade --cask claude-code"},
		{"claude", native, "2.1.330", "2.1.330", "Claude is up to date!\n", nil, "managed", "2.1.330", "Claude is up to date!", ""},
		{"claude", native, "2.1.332", "2.1.332", "Current version: 2.1.332\nError: permission denied\n", errors.New("exit status 1"), "failed", "2.1.332", "Error: permission denied", "claude update"},
		{"claude", native, "", "", "", errors.New("exec: not found"), "failed", "", "exec: not found", "claude update"},
		{"codex", npm, "0.163.0", "0.164.0", "added 2 packages in 3s\n", nil, "updated", "0.164.0", "added 2 packages in 3s", ""},
		{"codex", npm, "0.163.0", "0.163.0", "codex is up to date\n", nil, "current", "0.163.0", "codex is up to date", ""},
		{"codex", npm, "0.163.0", "0.163.0", "npm ERR! EBUSY\n", errors.New("exit status 1"), "failed", "0.163.0", "npm ERR! EBUSY", "npm install -g @openai/codex@latest"},
	}
	for _, c := range cases {
		u := judgeCLIUpdate(c.name, c.pm, c.was, c.now, c.out, c.err)
		if u.State != c.state || u.Version != c.version || u.Said != c.said || u.Command != c.command {
			t.Errorf("%s %q: %+v, want %s %q %q %q", c.name, c.out, u, c.state, c.version, c.said, c.command)
		}
	}
}

// Where a program lives names what installed it.
func TestInstalledWith(t *testing.T) {
	cases := []struct{ name, bin, command string }{
		{"claude", `C:\Users\x\AppData\Local\Microsoft\WinGet\Links\claude.exe`, "winget upgrade Anthropic.ClaudeCode"},
		{"claude", "/opt/homebrew/Caskroom/claude-code/2.1.330/claude", "brew upgrade --cask claude-code"},
		{"codex", "/usr/local/lib/node_modules/@openai/codex/bin/codex.js", "npm install -g @openai/codex@latest"},
		{"claude", "/home/x/.local/bin/claude", ""},
	}
	for _, c := range cases {
		if got := installedWith(c.name, c.bin).command; got != c.command {
			t.Errorf("%s at %s: %q, want %q", c.name, c.bin, got, c.command)
		}
	}
}

// The CLI's own switch for its updates turns the day's run off too, from
// the environment or the settings' env; empty, 0 and false leave it on.
func TestUpdatesTurnedOff(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	cases := []struct {
		env, settings map[string]string
		off           bool
	}{
		{nil, nil, false},
		{map[string]string{"DISABLE_AUTOUPDATER": "1"}, nil, true},
		{nil, map[string]string{"DISABLE_UPDATES": "true"}, true},
		{map[string]string{"DISABLE_AUTOUPDATER": "0"}, nil, false},
		{nil, map[string]string{"DISABLE_AUTOUPDATER": "false"}, false},
		{map[string]string{"DISABLE_AUTOUPDATER": "0"}, map[string]string{"DISABLE_AUTOUPDATER": "1"}, false},
	}
	for _, c := range cases {
		if got := updatesTurnedOff(env(c.env), c.settings); got != c.off {
			t.Errorf("env %v settings %v: off %v, want %v", c.env, c.settings, got, c.off)
		}
	}
}

// fakeCLIs answers --version with what versions holds for the program
// and update with an update to next, and counts the updates.
type fakeCLIs struct {
	mu       sync.Mutex
	versions map[string]string
	next     map[string]string
	updates  chan string
}

func (f *fakeCLIs) run(ctx context.Context, bin string, args ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(args) == 1 && args[0] == "--version" {
		return f.versions[bin] + " (madetest)\n", nil
	}
	f.updates <- bin
	if v := f.next[bin]; v != "" {
		old := f.versions[bin]
		f.versions[bin] = v
		return "Successfully updated from " + old + " to version " + v + "\n", nil
	}
	return "up to date (" + f.versions[bin] + ")\n", nil
}

func newFakeCLIs() *fakeCLIs {
	return &fakeCLIs{versions: map[string]string{"madetest-claude": "2.1.332", "madetest-codex": "0.163.0"}, next: map[string]string{}, updates: make(chan string, 8)}
}

// isolateCLIHomes points the homes at an empty folder and clears the
// update switches, so the machine's own settings cannot turn a run off.
func isolateCLIHomes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("DISABLE_AUTOUPDATER", "")
	t.Setenv("DISABLE_UPDATES", "")
}

func waitFor(t *testing.T, ch chan string, what string) string {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal(what)
	}
	return ""
}

// The loop updates both CLIs the server uses, keeps what came of each
// for the page, and lets Claude's model list be asked again.
func TestCLIUpdateLoop(t *testing.T) {
	isolateCLIHomes(t)
	f := newFakeCLIs()
	f.next["madetest-claude"] = "2.1.333"
	s := New(Config{Token: "tok", ClaudeBin: "madetest-claude", CodexBin: "madetest-codex-turns", CLIUpdate: CLIUpdateConfig{On: true, First: time.Millisecond, Every: time.Hour,
		Run: f.run, Codex: func() string { return "madetest-codex" }}})
	defer s.Close()
	s.claude.mu.Lock()
	s.claude.at = time.Now()
	s.claude.mu.Unlock()
	got := []string{waitFor(t, f.updates, "claude never updated"), waitFor(t, f.updates, "codex never updated")}
	if got[0] != "madetest-claude" || got[1] != "madetest-codex" {
		t.Fatalf("updated %v, want claude then codex's launcher", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for s.cliUpd.get("codex") == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if u := s.cliUpd.get("claude"); u == nil || u.State != "updated" || u.Was != "2.1.332" || u.Version != "2.1.333" {
		t.Fatalf("claude kept %+v", u)
	}
	if u := s.cliUpd.get("codex"); u == nil || u.State != "current" || u.Version != "0.163.0" {
		t.Fatalf("codex kept %+v", u)
	}
	s.claude.mu.Lock()
	stale := s.claude.at.IsZero()
	s.claude.mu.Unlock()
	if !stale {
		t.Error("the model list was not let go after the update")
	}
	select {
	case <-f.updates:
		t.Error("ran twice within Every")
	default:
	}
}

// The day's run waits while a turn runs and goes once none does.
func TestCLIUpdateWaitsForIdle(t *testing.T) {
	isolateCLIHomes(t)
	f := newFakeCLIs()
	s := New(Config{Token: "tok", ClaudeBin: "madetest-claude", CLIUpdate: CLIUpdateConfig{On: true, First: time.Millisecond, Retry: 20 * time.Millisecond, Every: time.Hour,
		Run: f.run, Codex: func() string { return "" }}})
	defer s.Close()
	s.runner.mu.Lock()
	s.runner.turns["madetest-session"] = &turn{}
	s.runner.mu.Unlock()
	select {
	case <-f.updates:
		t.Fatal("ran while a turn ran")
	case <-time.After(200 * time.Millisecond):
	}
	s.runner.mu.Lock()
	delete(s.runner.turns, "madetest-session")
	s.runner.mu.Unlock()
	waitFor(t, f.updates, "never ran once idle")
}

// Someone who turned a CLI's updates off gets no daily run of it.
func TestCLIUpdateTurnedOff(t *testing.T) {
	isolateCLIHomes(t)
	t.Setenv("DISABLE_AUTOUPDATER", "1")
	f := newFakeCLIs()
	s := New(Config{Token: "tok", ClaudeBin: "madetest-claude", CLIUpdate: CLIUpdateConfig{On: true, First: time.Millisecond, Every: 20 * time.Millisecond,
		Run: f.run, Codex: func() string { return "" }}})
	defer s.Close()
	select {
	case <-f.updates:
		t.Fatal("ran with updates turned off")
	case <-time.After(200 * time.Millisecond):
	}
}

// The Settings menu's Update runs it now, on a server without the daily
// run too, and answers what came of it; GET /api/config says the same.
func TestCLIUpdateNow(t *testing.T) {
	f := newFakeCLIs()
	f.next["madetest-claude"] = "2.1.333"
	root := t.TempDir()
	s := New(Config{Token: "tok", ClaudeBin: "madetest-claude",
		Index:     &index.Index{Root: filepath.Join(root, "projects"), Registry: filepath.Join(root, "sessions")},
		CLIUpdate: CLIUpdateConfig{Run: f.run, Codex: func() string { return "" }}})
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	t.Cleanup(s.Close)
	post := func(name string) *http.Response {
		req, _ := http.NewRequest("POST", srv.URL+"/api/cli/"+name+"/update", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "dakort_token", Value: "tok"})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	resp := post("claude")
	defer resp.Body.Close()
	var u cliUpdate
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&u) != nil {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if len(f.updates) != 1 || u.State != "updated" || u.Version != "2.1.333" {
		t.Fatalf("updates %d, answered %+v", len(f.updates), u)
	}
	if got := s.cliUpd.all()["claude"]; got == nil || got.Version != "2.1.333" {
		t.Fatalf("kept %+v", got)
	}
	if r := post("codex"); r.StatusCode != http.StatusConflict {
		t.Errorf("codex not here: status %d, want 409", r.StatusCode)
	}
	if r := post("madetest-other"); r.StatusCode != http.StatusNotFound {
		t.Errorf("an unknown CLI: status %d, want 404", r.StatusCode)
	}
}
