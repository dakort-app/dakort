package server

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/dakort-app/dakort/internal/codex"
)

// The CLIs update themselves when they start in a terminal, not when the
// app runs them for a turn (2026-11-29: a machine used only through the
// app stays on the version it was installed with). So the service asks
// them to, once a day: `claude update` and `codex update`. Each CLI knows
// how it was installed better than the app can guess: the native Claude
// installs a newer version, an npm Codex runs npm. The run reads
// `--version` before and after, so what it says does not hang on the
// CLI's wording: updated, up to date, or left to a package manager
// (Homebrew or winget: `claude update` answers "up to date" there and
// changes nothing), with the command that does it. What the last runs
// said is in GET /api/config (cliUpdates); only a run that failed is red.

type CLIUpdateConfig struct {
	On    bool
	Every time.Duration // cliUpdateEvery when zero
	First time.Duration // the wait before the first run; cliUpdateFirst when zero
	Retry time.Duration // the wait when a turn runs at the hour; cliUpdateRetry when zero
	// Run runs `bin args...` and returns what it printed; the real command
	// when nil (tests pass their own).
	Run func(ctx context.Context, bin string, args ...string) (string, error)
	// Codex is the codex to run `update` on, empty for none; codexUpdater
	// when nil.
	Codex func() string
}

const (
	cliUpdateEvery   = 24 * time.Hour
	cliUpdateFirst   = 5 * time.Minute
	cliUpdateRetry   = 5 * time.Minute
	cliUpdateTimeout = 5 * time.Minute
)

func (c CLIUpdateConfig) withDefaults() CLIUpdateConfig {
	if c.Every == 0 {
		c.Every = cliUpdateEvery
	}
	if c.Retry == 0 {
		c.Retry = cliUpdateRetry
	}
	if c.First == 0 {
		c.First = cliUpdateFirst
	}
	if c.Run == nil {
		c.Run = func(ctx context.Context, bin string, args ...string) (string, error) {
			out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput() // stdin is the null device: a question ends it
			return string(out), err
		}
	}
	if c.Codex == nil {
		c.Codex = codexUpdater
	}
	return c
}

// codexUpdater is the codex that can update itself: the one on PATH, the
// npm launcher on Windows (codex.cmd). Turns run the program inside npm's
// folder directly, but only the launcher tells `codex update` that npm
// installed it. The desktop app's own copy is the app's to update.
func codexUpdater() string {
	bin, err := codex.FindBinary()
	if err != nil {
		return ""
	}
	p := codex.Launcher(bin)
	if s := strings.ToLower(filepath.ToSlash(p)); strings.Contains(s, "/openai/codex/bin/") && !strings.Contains(s, "/programs/openai/codex/bin/") {
		return "" // the desktop app's; the standalone installer's is under Programs
	}
	return p
}

// cliUpdate is a CLI's last run, as the page shows it.
type cliUpdate struct {
	At      time.Time `json:"at"`
	State   string    `json:"state"`             // updated, current, managed (a package manager updates it) or failed
	Was     string    `json:"was,omitempty"`     // the version before
	Version string    `json:"version,omitempty"` // the version after
	Said    string    `json:"said"`              // its last line
	Command string    `json:"command,omitempty"` // what to type in a terminal, when managed or failed
}

type cliUpdates struct {
	mu      sync.Mutex
	last    map[string]*cliUpdate // by CLI: claude, codex
	run     func(ctx context.Context, bin string, args ...string) (string, error)
	codex   func() string
	running sync.Mutex // one run at a time: the day's and a click's
}

func (u *cliUpdates) get(name string) *cliUpdate {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.last[name]
}

func (u *cliUpdates) all() map[string]*cliUpdate {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.last) == 0 {
		return nil
	}
	m := make(map[string]*cliUpdate, len(u.last))
	for k, v := range u.last {
		m[k] = v
	}
	return m
}

// The day's run waits for a moment when no turn runs: an npm or winget
// install cannot replace a program that is open, and the run would show
// red for nothing. And it skips a CLI whose own updates were turned off:
// Claude's DISABLE_AUTOUPDATER or DISABLE_UPDATES (in the environment or
// in the env of ~/.claude/settings.json), Codex's
// check_for_update_on_startup = false. Those people keep a version on
// purpose. The Settings menu's Update is a click, so it runs regardless.
func (s *Server) cliUpdateLoop(c CLIUpdateConfig) {
	defer s.done.Done()
	first := c.First
	if s.cliTooOld("claude") != "" || s.cliTooOld("codex") != "" {
		first = 0 // every turn would fail on it: no waiting a day, or five minutes
	}
	wait := time.NewTimer(first)
	defer wait.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-wait.C:
		}
		if s.runner.count() > 0 {
			wait.Reset(c.Retry)
			continue
		}
		// A CLI too old for the app is updated even when its own updates
		// are off: kept as it is, it cannot run a turn here.
		if !updatesTurnedOff(os.Getenv, readClaudeSettings().Env) || s.cliTooOld("claude") != "" {
			s.updateCLI("claude")
		}
		if !codexUpdatesOff() || s.cliTooOld("codex") != "" {
			s.updateCLI("codex")
		}
		wait.Reset(c.Every)
	}
}

// updatesTurnedOff says whether Claude's own updates are off: the
// variable set to anything but empty, 0 or false, the environment first,
// then the settings.
func updatesTurnedOff(getenv func(string) string, settings map[string]string) bool {
	for _, k := range []string{"DISABLE_AUTOUPDATER", "DISABLE_UPDATES"} {
		v := getenv(k)
		if v == "" {
			v = settings[k]
		}
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "", "0", "false":
		default:
			return true
		}
	}
	return false
}

var codexNoCheck = regexp.MustCompile(`(?m)^\s*check_for_update_on_startup\s*=\s*false\b`)

func codexUpdatesOff() bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	dir := os.Getenv("CODEX_HOME")
	if dir == "" {
		dir = filepath.Join(home, ".codex")
	}
	data, err := os.ReadFile(filepath.Join(dir, "config.toml"))
	return err == nil && codexNoCheck.Match(data)
}

// cliUpdateNow is the Settings menu's Update: the same run, now, and what
// it said. A second click while one runs waits for it and gets the same
// answer.
func (s *Server) cliUpdateNow(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name != "claude" && name != "codex" {
		http.NotFound(w, r)
		return
	}
	u := s.updateCLI(name)
	if u == nil {
		http.Error(w, name+" is not installed", http.StatusConflict)
		return
	}
	writeJSON(w, u)
}

func (s *Server) updaterBin(name string) string {
	if name == "claude" {
		return s.runner.clis.Claude()
	}
	if s.runner.clis.Codex() == "" {
		return ""
	}
	return s.cliUpd.codex()
}

var versionRe = regexp.MustCompile(`\d+\.\d+\.\d+`)

// updateCLI runs a CLI's update once, keeps what came of it and returns
// it; nil when the CLI is not here. Called while another run goes on, it
// waits and returns that run's when it was the same CLI's.
func (s *Server) updateCLI(name string) *cliUpdate {
	bin := s.updaterBin(name)
	if bin == "" {
		return nil
	}
	before := s.cliUpd.get(name)
	s.cliUpd.running.Lock()
	defer s.cliUpd.running.Unlock()
	if now := s.cliUpd.get(name); now != before {
		return now // one finished while this waited
	}
	ctx, cancel := context.WithTimeout(context.Background(), cliUpdateTimeout)
	defer cancel()
	go func() {
		select {
		case <-s.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	version := func() string {
		out, _ := s.cliUpd.run(ctx, bin, "--version")
		return lastVersion(out)
	}
	was := version()
	out, err := s.cliUpd.run(ctx, bin, "update")
	u := judgeCLIUpdate(name, installedWith(name, bin), was, version(), out, err)
	log.Printf("%s update: %s: %s", name, u.State, u.Said)
	s.cliUpd.mu.Lock()
	if s.cliUpd.last == nil {
		s.cliUpd.last = map[string]*cliUpdate{}
	}
	s.cliUpd.last[name] = u
	s.cliUpd.mu.Unlock()
	// Look again either way: the newest copy may now be another one.
	s.runner.clis.forget(name)
	if u.State == "updated" {
		if name == "claude" {
			// A new version may bring new models: the next ask starts the CLI.
			s.claude.mu.Lock()
			s.claude.at = time.Time{}
			s.claude.mu.Unlock()
		}
	}
	return u
}

// cliTooOld is the version of the CLI the app would run, when that is
// older than the app needs (cliver.Min); empty otherwise, or when the CLI
// is not here.
func (s *Server) cliTooOld(name string) string {
	return s.runner.clis.tooOld(name)
}

func lastVersion(s string) string {
	if v := versionRe.FindAllString(s, -1); len(v) > 0 {
		return v[len(v)-1]
	}
	return ""
}

// judgeCLIUpdate turns a run into what the page says. The versions
// before and after decide; the CLI's words only name a version when
// --version did not answer. A run that worked and changed nothing is a
// package manager's to update when the CLI was installed with one that
// the CLI does not drive (Homebrew, winget), or when Claude answered
// without naming a version (its words on those installs).
func judgeCLIUpdate(name string, pm installer, was, now, out string, err error) *cliUpdate {
	u := &cliUpdate{At: time.Now(), Was: was, Version: now}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(out, "\r", "")), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			u.Said = l
			break
		}
	}
	if u.Version == "" {
		u.Version = lastVersion(u.Said)
	}
	switch {
	case err != nil:
		u.State = "failed"
		if u.Said == "" {
			u.Said = err.Error()
		}
		u.Command = pm.command
		if u.Command == "" {
			u.Command = name + " update"
		}
	case was != "" && now != "" && was != now:
		u.State = "updated"
	case pm.managed || (name == "claude" && lastVersion(u.Said) == ""):
		u.State = "managed"
		u.Command = pm.command
	default:
		u.State = "current"
	}
	return u
}

// installer is what installed a CLI, read from where its program lives
// (links followed): the command that updates it, and whether that is a
// package manager the CLI's own update does not drive.
type installer struct {
	command string
	managed bool
}

func installedWith(name, bin string) installer {
	if real, err := filepath.EvalSymlinks(bin); err == nil {
		bin = real
	}
	p := strings.ToLower(strings.ReplaceAll(bin, `\`, "/")) // a Windows path reads the same on any system
	pkg := map[string]string{"claude": "@anthropic-ai/claude-code", "codex": "@openai/codex"}[name]
	switch {
	case strings.Contains(p, "/winget/"):
		if name == "claude" {
			return installer{"winget upgrade Anthropic.ClaudeCode", true}
		}
		return installer{"winget upgrade " + name, true}
	case strings.Contains(p, "/cellar/") || strings.Contains(p, "/caskroom/") || strings.Contains(p, "/homebrew/") || strings.Contains(p, "/linuxbrew/"):
		if name == "claude" {
			return installer{"brew upgrade --cask claude-code", true}
		}
		return installer{"brew upgrade codex", true}
	case strings.Contains(p, "/node_modules/") || (runtime.GOOS == "windows" && strings.Contains(p, "/npm/")):
		return installer{"npm install -g " + pkg + "@latest", false}
	}
	return installer{}
}
