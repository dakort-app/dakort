// Package cliver knows which Claude and Codex programs are on this
// machine, how new each one is, and how new Dakort needs them to be.
//
// A machine can hold more than one copy of a CLI (2026-12-01: an old npm
// claude in /usr/local/bin and a newer one in /opt/homebrew/bin; the
// service found the old one and every turn failed on --permission-mode
// auto). So the app runs the newest copy it finds, and setup brings it
// up to the minimum first.
package cliver

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Min is the oldest version of each CLI the app works with. Claude:
// --permission-mode manual arrived in 2.1.200 (auto without
// --enable-auto-mode in 2.1.111). Codex: the oldest app-server measured
// (0.163.0, BRIEF.md).
var Min = map[string]string{"claude": "2.1.200", "codex": "0.163.0"}

var versionRe = regexp.MustCompile(`\d+\.\d+\.\d+`)

// Parse is the last x.y.z in what --version printed, empty when none.
func Parse(out string) string {
	if v := versionRe.FindAllString(out, -1); len(v) > 0 {
		return v[len(v)-1]
	}
	return ""
}

// Older says whether version a is older than b. An unknown version (empty
// or unreadable) is older than any known one.
func Older(a, b string) bool {
	pa, oka := parts(a)
	pb, okb := parts(b)
	if !oka || !okb {
		return !oka && okb
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return false
}

func parts(v string) ([3]int, bool) {
	var p [3]int
	f := strings.Split(Parse(v), ".")
	if len(f) != 3 {
		return p, false
	}
	for i, s := range f {
		n, err := strconv.Atoi(s)
		if err != nil {
			return p, false
		}
		p[i] = n
	}
	return p, true
}

// TooOld says whether a CLI at this version is older than the app needs.
// An unknown version is not judged: a CLI whose --version printed
// something new is let through.
func TooOld(name, version string) bool {
	return version != "" && Older(version, Min[name])
}

type cached struct {
	mod     time.Time
	size    int64
	version string
}

var (
	cacheMu sync.Mutex
	cache   = map[string]cached{}
)

// Version runs `bin --version` and returns the version it names, empty
// when it would not say. Kept per program file until the file changes.
func Version(bin string) string {
	fi, err := os.Stat(bin)
	if err != nil {
		return ""
	}
	cacheMu.Lock()
	c, ok := cache[bin]
	cacheMu.Unlock()
	if ok && c.mod.Equal(fi.ModTime()) && c.size == fi.Size() {
		return c.version
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--version")
	cmd.WaitDelay = 2 * time.Second // a launcher's child holding the pipe must not hold this
	out, _ := cmd.Output()
	v := Parse(string(out))
	// A copy that would not say is kept too, so it is not asked on every
	// send; a new file (an update) is asked again.
	cacheMu.Lock()
	cache[bin] = cached{fi.ModTime(), fi.Size(), v}
	cacheMu.Unlock()
	return v
}

// OnPath is every program called name in the folders of PATH, in PATH
// order, each once (a link and its target are one).
func OnPath(name string) []string {
	var out []string
	seen := map[string]bool{}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" || !filepath.IsAbs(dir) {
			continue // a relative entry means the working folder: never a program from there
		}
		p, err := exec.LookPath(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		key := p
		if real, err := filepath.EvalSymlinks(p); err == nil {
			key = real
		}
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if !seen[key] {
			seen[key] = true
			out = append(out, p)
		}
	}
	return out
}

// Newest is the copy with the highest version, the first one on a tie
// (PATH order decides between equals); empty for none.
func Newest(paths []string) string {
	return NewestOf(paths, Version)
}

// NewestOf is Newest with the versions read by version.
func NewestOf(paths []string, version func(string) string) string {
	if len(paths) <= 1 {
		if len(paths) == 1 {
			return paths[0]
		}
		return ""
	}
	best, bestV := paths[0], version(paths[0])
	for _, p := range paths[1:] {
		if v := version(p); Older(bestV, v) {
			best, bestV = p, v
		}
	}
	return best
}

// Exists says whether p is a file.
func Exists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// InstallCommand is the vendor's own installer for a CLI on this OS, as a
// person types it: Anthropic's native installer, OpenAI's standalone one.
// Both install into the user's home, no administrator rights.
func InstallCommand(name string) string {
	switch {
	case name == "codex" && runtime.GOOS == "windows":
		return `powershell -ExecutionPolicy ByPass -c "irm https://chatgpt.com/codex/install.ps1 | iex"`
	case name == "codex":
		return "curl -fsSL https://chatgpt.com/codex/install.sh | sh"
	case runtime.GOOS == "windows":
		return "irm https://claude.ai/install.ps1 | iex"
	default:
		return "curl -fsSL https://claude.ai/install.sh | bash"
	}
}

// InstallArgv is InstallCommand as a program and its arguments, to run.
func InstallArgv(name string) []string {
	if runtime.GOOS == "windows" {
		url := "https://claude.ai/install.ps1"
		if name == "codex" {
			url = "https://chatgpt.com/codex/install.ps1"
		}
		return []string{"powershell", "-NoProfile", "-ExecutionPolicy", "ByPass", "-Command", "irm " + url + " | iex"}
	}
	if name == "codex" {
		return []string{"sh", "-c", "curl -fsSL https://chatgpt.com/codex/install.sh | sh"}
	}
	return []string{"bash", "-c", "curl -fsSL https://claude.ai/install.sh | bash"}
}

// InstallDir is where the vendor's installer puts the program, so it is
// found before PATH is refreshed (a new terminal).
func InstallDir(name string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	if name == "codex" {
		if d := os.Getenv("CODEX_INSTALL_DIR"); d != "" {
			return d
		}
		if runtime.GOOS == "windows" {
			return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "OpenAI", "Codex", "bin")
		}
	}
	return filepath.Join(home, ".local", "bin")
}

// ExeName is the program's file name on this OS.
func ExeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}
