package server

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/dakort-app/dakort/internal/claude"
	"github.com/dakort-app/dakort/internal/cliver"
	"github.com/dakort-app/dakort/internal/codex"
)

// The server never installs Claude or Codex (dakort setup does, in a
// terminal, when asked): it says what is missing and how to get it (GET
// /api/config, clis), and a CLI installed while the app runs is found on
// the next ask, so following the hint needs no restart. A CLI too old for
// the app it updates (cliupdate.go).

// lookAgain is how often a missing CLI is looked for again.
const lookAgain = 10 * time.Second

type cliPaths struct {
	mu                    sync.Mutex
	claude, codex         string
	claudeLook, codexLook time.Time
	findClaude, findCodex func() (string, error) // the packages' FindBinary
}

func newCLIPaths(claudeBin, codexBin string) *cliPaths {
	return &cliPaths{claude: claudeBin, codex: codexBin, claudeLook: time.Now(), codexLook: time.Now(),
		findClaude: claude.FindBinary, findCodex: codex.FindBinary}
}

// get is a CLI's program, looked for again while missing (every
// lookAgain). The look runs outside the lock: it can run --version on
// each copy, and a send must not wait behind it.
func (c *cliPaths) get(name string) string {
	c.mu.Lock()
	path, at, find := &c.claude, &c.claudeLook, c.findClaude
	if name == "codex" {
		path, at, find = &c.codex, &c.codexLook, c.findCodex
	}
	p := *path
	due := p == "" && find != nil && time.Since(*at) >= lookAgain
	if due {
		*at = time.Now()
	}
	c.mu.Unlock()
	if !due {
		return p
	}
	found, _ := find()
	c.mu.Lock()
	defer c.mu.Unlock()
	if *path == "" {
		*path = found
	}
	return *path
}

// forget looks for a CLI again, after an update: an npm update can move
// the program inside its folder, and the newest copy may now be another
// one. A path the server was started with (-claude, a test's fake) is
// kept.
func (c *cliPaths) forget(name string) {
	c.mu.Lock()
	path, at, find := &c.claude, &c.claudeLook, c.findClaude
	if name == "codex" {
		path, at, find = &c.codex, &c.codexLook, c.findCodex
	}
	c.mu.Unlock()
	if find == nil {
		return
	}
	p, err := find()
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		*path = p
	} else if filepath.IsAbs(*path) {
		if _, err := os.Stat(*path); err != nil {
			*path, *at = "", time.Time{}
		}
	}
}

// tooOld is the version of the CLI the app would run when it is older
// than the app needs, empty otherwise.
func (c *cliPaths) tooOld(name string) string {
	bin := c.Claude()
	if name == "codex" {
		bin = c.Codex()
	}
	if bin == "" {
		return ""
	}
	if v := cliver.Version(bin); cliver.TooOld(name, v) {
		return v
	}
	return ""
}

// Claude is claude's program, empty when not installed.
func (c *cliPaths) Claude() string { return c.get("claude") }

// Codex is codex's program, empty when not installed.
func (c *cliPaths) Codex() string { return c.get("codex") }

// cliStatus is one CLI as the UI shows it: whether it is here, and, if
// not, the command that installs it on this OS. Signing in is the CLI's
// own first run, in a terminal, or from the page (signin.go) once it is
// installed.
type cliStatus struct {
	Name    string `json:"name"` // claude or codex
	Found   bool   `json:"found"`
	Install string `json:"install,omitempty"` // a terminal command, when not found
	Shell   string `json:"shell"`             // where to type it: PowerShell on Windows
	SignIn  string `json:"signIn"`            // the command whose first run signs in
}

// shellName is where an install command is typed: Claude's Windows one
// is PowerShell's.
func shellName() string {
	if runtime.GOOS == "windows" {
		return "PowerShell"
	}
	return "a terminal"
}

func (c *cliPaths) status() []cliStatus {
	shell := shellName()
	cl, cx := c.Claude(), c.Codex()
	return []cliStatus{
		{Name: "claude", Found: cl != "", Install: installHint("claude", cl), Shell: shell, SignIn: "claude"},
		{Name: "codex", Found: cx != "", Install: installHint("codex", cx), Shell: shell, SignIn: "codex"},
	}
}

// installHint is the official install command (Anthropic's native
// installer; OpenAI's npm package, which needs Node), empty when found.
func installHint(name, path string) string {
	if path != "" {
		return ""
	}
	return cliver.InstallCommand(name)
}
