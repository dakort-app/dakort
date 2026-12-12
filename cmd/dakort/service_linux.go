package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// On Linux the service is a systemd user unit (~/.config/systemd/user),
// enabled so it starts with the user's session and, with lingering on,
// at boot before anyone logs in. Restart=always makes an exit with code
// 75 after POST /api/restart a restart, and the server swaps a staged
// build in over itself as it starts (swap_other.go). The install folder
// is the user's data one (XDG_DATA_HOME, ~/.local/share).

const defaultServiceName = "dakort"

func installDir() (string, error) {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "dakort"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "dakort"), nil
}

type systemdService struct{ o setupOpts }

func newService(o setupOpts) service { return systemdService{o} }

func (s systemdService) bin() string    { return filepath.Join(s.o.home, "bin") }
func (s systemdService) logs() string   { return filepath.Join(s.o.home, "logs") }
func (s systemdService) exe() string    { return filepath.Join(s.bin(), "dakort") }
func (s systemdService) staged() string { return s.exe() + ".new" }
func (s systemdService) log() string    { return filepath.Join(s.logs(), "server.log") }
func (s systemdService) unit() string {
	root, err := os.UserConfigDir()
	if err != nil {
		root = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(root, "systemd", "user", s.o.name+".service")
}

// unitQuote quotes a word for a unit file's command line.
func unitQuote(a string) string {
	if !strings.ContainsAny(a, " \t\"'\\") {
		return a
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(a) + `"`
}

func (s systemdService) definition() string {
	var args []string
	for _, a := range append(append([]string{s.exe()}, s.o.serverArgs()...), "-log", s.log()) {
		args = append(args, unitQuote(a))
	}
	// ExecStart is a command line and Environment a list of assignments, so
	// words with spaces are quoted there; WorkingDirectory is one path,
	// taken as written, and quotes would make it "not absolute" (seen on
	// a folder with a space in its name: the unit failed to load).
	return `# Written by dakort setup.
[Unit]
Description=Dakort: Claude Code and Codex on your phone
After=network-online.target

[Service]
ExecStart=` + strings.Join(args, " ") + `
` + unitEnv() + `
WorkingDirectory=` + s.o.home + `
Restart=always
RestartSec=1

[Install]
WantedBy=default.target
`
}

func (s systemdService) installed() bool { return exists(s.unit()) }

func (s systemdService) running() bool {
	return exec.Command("systemctl", "--user", "is-active", "--quiet", s.o.name).Run() == nil
}

func (s systemdService) unchanged() bool {
	cur, err := os.ReadFile(s.unit())
	return err == nil && sameDefinition(string(cur), s.definition())
}

func systemctl(args ...string) error {
	out, err := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl --user %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (s systemdService) install() error {
	if err := os.MkdirAll(filepath.Dir(s.unit()), 0o755); err != nil {
		return err
	}
	if s.installed() {
		systemctl("stop", s.o.name)
	}
	stopDetached(s.exe())
	if exists(s.staged()) {
		if err := os.Rename(s.staged(), s.exe()); err != nil {
			return err
		}
	}
	if err := writePrivate(s.unit(), s.definition()); err != nil {
		return err
	}
	if err := systemctl("daemon-reload"); err != nil {
		return err
	}
	// The unit was stopped above, so --now starts it with the new file.
	if err := systemctl("enable", "--now", s.o.name); err != nil {
		return err
	}
	// Lingering keeps the user's services running with nobody logged in,
	// so the phone reaches the app after a reboot.
	if out, err := exec.Command("loginctl", "enable-linger").CombinedOutput(); err != nil {
		fmt.Printf("%s enabled; it starts when you log in. To have it run at boot before you log in: sudo loginctl enable-linger %s (%s)\n",
			s.o.name, os.Getenv("USER"), strings.TrimSpace(string(out)))
	} else {
		fmt.Printf("%s enabled; it starts at boot\n", s.o.name)
	}
	return nil
}

func (s systemdService) startDirect() error {
	return startDetached(s.exe(), s.o.serverArgs(), s.o.home, s.log())
}

func (s systemdService) remove() error {
	stopDetached(s.exe())
	if !s.installed() {
		return nil
	}
	systemctl("disable", "--now", s.o.name)
	if err := os.Remove(s.unit()); err != nil {
		return err
	}
	return systemctl("daemon-reload")
}

func consoleReady() {}

// unitEnv is serviceEnv as Environment= lines. systemd expands %
// specifiers there, so a literal % is doubled.
func unitEnv() string {
	var lines []string
	for _, kv := range serviceEnv() {
		lines = append(lines, "Environment="+unitQuote(strings.ReplaceAll(kv, "%", "%%")))
	}
	return strings.Join(lines, "\n")
}
