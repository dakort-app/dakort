package main

import (
	"bufio"
	"runtime"
	"strings"
	"testing"
)

// world is a machine for prepareCLIs: the copies of each CLI, their
// versions, and what running a command does to them.
type world struct {
	copies   map[string][]string
	versions map[string]string
	ran      []string
	onRun    func(argv []string)
}

func (w *world) env(answer string, interactive bool) (cliEnv, *strings.Builder) {
	out := &strings.Builder{}
	return cliEnv{
		copies:  func(name string) []string { return w.copies[name] },
		version: func(bin string) string { return w.versions[bin] },
		updater: func(name, bin string) string { return bin },
		run: func(argv ...string) error {
			w.ran = append(w.ran, strings.Join(argv, " "))
			if w.onRun != nil {
				w.onRun(argv)
			}
			return nil
		},
		installDir:  func(string) string { return "" },
		in:          bufio.NewReader(strings.NewReader(answer)),
		out:         out,
		interactive: interactive,
	}, out
}

func installs(argv []string, name string) bool {
	s := strings.Join(argv, " ")
	if name == "codex" {
		return strings.Contains(s, "chatgpt.com/codex/install")
	}
	return strings.Contains(s, "claude.ai/install")
}

// Nothing here, someone at the terminal picks Codex: only Codex is
// installed.
func TestPrepareCLIsAsksWhichToInstall(t *testing.T) {
	w := &world{copies: map[string][]string{}, versions: map[string]string{}}
	w.onRun = func(argv []string) {
		if installs(argv, "codex") {
			w.copies["codex"] = []string{"/home/u/.local/bin/codex"}
			w.versions["/home/u/.local/bin/codex"] = "0.172.0"
		}
	}
	e, out := w.env("2\n", true)
	prepareCLIs(e)
	if len(w.ran) != 1 || !installs(strings.Fields(w.ran[0]), "codex") {
		t.Fatalf("ran %q, want the Codex installer alone\n%s", w.ran, out)
	}
}

// Nothing here and no one to ask (a script): nothing is installed.
func TestPrepareCLIsDoesNotInstallUnasked(t *testing.T) {
	w := &world{copies: map[string][]string{}, versions: map[string]string{}}
	e, _ := w.env("", false)
	prepareCLIs(e)
	if len(w.ran) != 0 {
		t.Fatalf("ran %q with no one to answer", w.ran)
	}
}

// The Mac of 2026-12-01: an old copy whose own update cannot write its
// folder. Its update is tried, then a current one is installed beside it,
// and the terminal's old copy is named with the command that links it.
func TestPrepareCLIsReplacesAnOldClaude(t *testing.T) {
	old, cur := "/usr/local/bin/claude", "/home/u/.local/bin/claude"
	w := &world{copies: map[string][]string{"claude": {old}}, versions: map[string]string{old: "2.0.28"}}
	w.onRun = func(argv []string) {
		if installs(argv, "claude") {
			w.copies["claude"] = []string{old, cur}
			w.versions[cur] = "2.1.334"
		}
	}
	e, out := w.env("", false)
	prepareCLIs(e)
	if len(w.ran) != 2 || w.ran[0] != old+" update" || !installs(strings.Fields(w.ran[1]), "claude") {
		t.Fatalf("ran %q, want its update, then the installer", w.ran)
	}
	wants := []string{"2.1.334 ready", "still the older 2.0.28 at " + old}
	if runtime.GOOS != "windows" {
		wants = append(wants, "ln -sf")
	}
	for _, want := range wants {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

// A current copy: nothing runs.
func TestPrepareCLIsLeavesACurrentOneAlone(t *testing.T) {
	cur := "/home/u/.local/bin/claude"
	w := &world{copies: map[string][]string{"claude": {cur}}, versions: map[string]string{cur: "2.1.333"}}
	e, out := w.env("", true)
	prepareCLIs(e)
	if len(w.ran) != 0 || out.Len() != 0 {
		t.Fatalf("ran %q, said %q", w.ran, out)
	}
}

// -install answers the question ahead, for a script: both installers run
// with no one at the terminal.
func TestPrepareCLIsInstallAnswerGivenAhead(t *testing.T) {
	choose, err := parseInstall("both")
	if err != nil {
		t.Fatal(err)
	}
	w := &world{copies: map[string][]string{}, versions: map[string]string{}}
	e, _ := w.env("", false)
	e.choose = choose
	prepareCLIs(e)
	if len(w.ran) != 2 || !installs(strings.Fields(w.ran[0]), "claude") || !installs(strings.Fields(w.ran[1]), "codex") {
		t.Fatalf("ran %q, want both installers", w.ran)
	}
	if _, err := parseInstall("all"); err == nil {
		t.Error("an unknown answer must be refused")
	}
}
