package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/dakort-app/dakort/internal/claude"
	"github.com/dakort-app/dakort/internal/cliver"
	"github.com/dakort-app/dakort/internal/codex"
)

// Setup gets the CLIs ready before the service starts, so the first
// prompt works (2026-12-01: a new install on a Mac failed its first turn
// on a Claude from a year before, and `claude update` in the terminal
// updated another copy than the one the service ran):
//
//   - neither Claude nor Codex here: ask which to install, and run its
//     vendor's installer (into the home folder, no administrator rights);
//   - the copy the app would run is older than it needs (cliver.Min):
//     run its own update, and when that leaves it old (an npm copy in a
//     folder only an administrator can write), install a current one with
//     the vendor's installer beside it; the app runs the newest copy;
//   - an older copy stays first in the terminal: say so, with the command.
//
// Only the first asks; the rest needs no answer, so it runs from a script
// too.

// cliEnv is what prepareCLIs works with; the real one runs programs, a
// test's records them.
type cliEnv struct {
	copies      func(name string) []string
	version     func(bin string) string
	updater     func(name, bin string) string // the program `update` is run on
	run         func(argv ...string) error
	installDir  func(name string) string
	in          *bufio.Reader
	out         io.Writer
	interactive bool
	choose      []string // -install: the answer to "install which?", given ahead
}

var cliNames = map[string]string{"claude": "Claude Code", "codex": "Codex"}

func realCLIEnv() cliEnv {
	interactive := false
	if fi, err := os.Stdin.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
		interactive = true
	}
	return cliEnv{
		copies: func(name string) []string {
			if name == "codex" {
				return codex.Copies()
			}
			return claude.Copies()
		},
		version: cliver.Version,
		updater: func(name, bin string) string {
			if name == "codex" {
				return codex.Launcher(bin)
			}
			return bin
		},
		run: func(argv ...string) error {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if interactive {
				cmd.Stdin = os.Stdin
			}
			cmd.Env = installerEnv()
			return cmd.Run()
		},
		installDir:  cliver.InstallDir,
		in:          bufio.NewReader(os.Stdin),
		out:         os.Stdout,
		interactive: interactive,
	}
}

func prepareCLIs(e cliEnv) {
	if len(e.copies("claude")) == 0 && len(e.copies("codex")) == 0 {
		for _, name := range e.askWhich() {
			e.install(name)
		}
	}
	for _, name := range []string{"claude", "codex"} {
		if len(e.copies(name)) > 0 {
			e.freshen(name)
		}
	}
}

// askWhich asks which CLI to install when there is none; nothing when no
// one is there to answer (the report then says how).
func (e cliEnv) askWhich() []string {
	if e.choose != nil {
		return e.choose
	}
	if !e.interactive {
		return nil
	}
	fmt.Fprint(e.out, "\nDakort runs Claude Code or Codex, and neither is on this machine.\nInstall which? 1 Claude Code, 2 Codex, 3 both, n neither [1]: ")
	line, _ := e.in.ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "1", "claude":
		return []string{"claude"}
	case "2", "codex":
		return []string{"codex"}
	case "3", "both":
		return []string{"claude", "codex"}
	}
	return nil
}

// install runs the vendor's installer and puts its folder on this
// process's PATH, so the service, which takes this PATH, finds it.
func (e cliEnv) install(name string) {
	fmt.Fprintf(e.out, "\nInstalling %s with its official installer: %s\n", cliNames[name], cliver.InstallCommand(name))
	if err := e.run(cliver.InstallArgv(name)...); err != nil {
		fmt.Fprintf(e.out, "The %s installer failed (%v). Run it yourself: %s, then dakort setup again.\n", cliNames[name], err, cliver.InstallCommand(name))
	}
	if dir := e.installDir(name); dir != "" {
		addToPATH(dir)
	}
}

// freshen brings the copy the app would run up to cliver.Min.
func (e cliEnv) freshen(name string) {
	min := cliver.Min[name]
	bin := cliver.NewestOf(e.copies(name), e.version)
	v := e.version(bin)
	if !cliver.TooOld(name, v) {
		e.noteOlderFirst(name, bin, v)
		return
	}
	fmt.Fprintf(e.out, "\n%s %s (%s) is older than Dakort needs (%s). Updating it.\n", cliNames[name], v, bin, min)
	e.run(e.updater(name, bin), "update")
	bin = cliver.NewestOf(e.copies(name), e.version)
	if v = e.version(bin); cliver.TooOld(name, v) {
		fmt.Fprintf(e.out, "It is still %s (its folder may need administrator rights). Installing a current one in your home folder instead; Dakort runs the newest copy.\n", v)
		e.install(name)
		bin = cliver.NewestOf(e.copies(name), e.version)
		v = e.version(bin)
	}
	if cliver.TooOld(name, v) {
		fmt.Fprintf(e.out, "%s is still %s. In a terminal: %s, then dakort setup again.\n", cliNames[name], v, cliver.InstallCommand(name))
		return
	}
	fmt.Fprintf(e.out, "%s %s ready (%s).\n", cliNames[name], v, bin)
	e.noteOlderFirst(name, bin, v)
}

// noteOlderFirst says when the terminal's own `claude` is an older copy
// than the app runs: typed there, it would still be the old one.
func (e cliEnv) noteOlderFirst(name, bin, v string) {
	copies := e.copies(name)
	if len(copies) < 2 || copies[0] == bin {
		return
	}
	first := copies[0]
	if fv := e.version(first); cliver.Older(fv, v) {
		fmt.Fprintf(e.out, "Note: %s in a terminal is still the older %s at %s. Dakort runs %s. To make the terminal's the same: %s\n", name, fv, first, bin, linkCommand(first, bin))
	}
}

// linkCommand makes the old path a link to the new program, with sudo
// when the folder is not the person's to write.
func linkCommand(old, new string) string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf("remove %s, or put %s before it in PATH", old, filepath.Dir(new))
	}
	real := old
	if r, err := filepath.EvalSymlinks(old); err == nil {
		real = r
	}
	if l := strings.ToLower(real); strings.Contains(l, "/homebrew/") || strings.Contains(l, "/cellar/") || strings.Contains(l, "/caskroom/") {
		return old + " update" // Homebrew's link: not one to write over
	}
	cmd := fmt.Sprintf("ln -sf %q %q", new, old)
	if !writable(filepath.Dir(old)) {
		cmd = "sudo " + cmd
	}
	return cmd
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".dakort-write-")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// installerEnv is this environment with Windows' own folder first on
// PATH there. Codex's install.ps1 unpacks with `tar`, and from Git Bash
// the first tar is Git's, which reads "C:" as a host to connect to (the
// CI's fresh Windows runner, 2026-12-02: "Cannot connect to C: resolve
// failed"). Windows' tar.exe is in System32.
func installerEnv() []string {
	env := os.Environ()
	if runtime.GOOS != "windows" {
		return env
	}
	sys := filepath.Join(os.Getenv("SystemRoot"), "System32")
	for i, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && strings.EqualFold(k, "PATH") {
			env[i] = k + "=" + sys + string(os.PathListSeparator) + v
		}
	}
	return env
}

// parseInstall reads -install: claude, codex, both or none. An empty
// value leaves the question to the terminal.
func parseInstall(s string) ([]string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return nil, nil
	case "claude":
		return []string{"claude"}, nil
	case "codex":
		return []string{"codex"}, nil
	case "both", "claude,codex", "codex,claude":
		return []string{"claude", "codex"}, nil
	case "none":
		return []string{}, nil
	}
	return nil, fmt.Errorf("-install takes claude, codex, both or none, not %q", s)
}

// clisMain is `dakort clis`: setup's CLI step alone, then what the app
// would run. It exits 1 when a CLI is missing or older than the app
// needs, so a script (the CI's fresh machines) can tell.
func clisMain(args []string) {
	fs := flag.NewFlagSet("dakort clis", flag.ExitOnError)
	install := fs.String("install", "", "when neither Claude Code nor Codex is here, install claude, codex, both or none without asking")
	check := fs.Bool("check", false, "only say what is here; install and update nothing")
	fs.Parse(args)
	choose, err := parseInstall(*install)
	if err != nil {
		fmt.Println(err)
		os.Exit(2)
	}
	e := realCLIEnv()
	e.choose = choose
	if !*check {
		prepareCLIs(e)
	}
	ok := true
	for _, name := range []string{"claude", "codex"} {
		copies := e.copies(name)
		if len(copies) == 0 {
			fmt.Printf("%s: not found\n", name)
			for _, c := range choose {
				ok = ok && c != name // asked for and not there
			}
			continue
		}
		bin := cliver.NewestOf(copies, e.version)
		v := e.version(bin)
		state := "ok"
		if cliver.TooOld(name, v) || v == "" {
			state, ok = "too old or unreadable, needs "+cliver.Min[name], false
		}
		fmt.Printf("%s: %s %s (%s; %d cop%s)\n", name, bin, v, state, len(copies), map[bool]string{true: "y", false: "ies"}[len(copies) == 1])
	}
	if !ok {
		os.Exit(1)
	}
}

// shellWord is where an install command is typed: Claude's Windows one is
// PowerShell's.
func shellWord() string {
	if runtime.GOOS == "windows" {
		return "PowerShell"
	}
	return "a terminal"
}

func addToPATH(dir string) {
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.EqualFold(filepath.Clean(d), filepath.Clean(dir)) {
			return
		}
	}
	os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
