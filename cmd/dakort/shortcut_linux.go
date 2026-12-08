package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/dakort-app/dakort/internal/server"
)

const shortcutPlace = "Dakort to the desktop's app list"

// A desktop entry (the freedesktop.org spec) that runs `dakort open`, so
// GNOME, KDE and the rest list "Dakort" with the other programs.
func shortcutPath() (string, error) {
	d := os.Getenv("XDG_DATA_HOME")
	if d == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		d = filepath.Join(h, ".local", "share")
	}
	return filepath.Join(d, "applications", "dakort.desktop"), nil
}

func writeShortcut(o setupOpts, svc service) error {
	p, err := shortcutPath()
	if err != nil {
		return err
	}
	png, err := server.UIFile("icons/icon-192.png")
	if err != nil {
		return err
	}
	icon := filepath.Join(o.home, "dakort.png")
	if err := os.WriteFile(icon, png, 0o644); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	words := []string{execQuote(svc.exe())}
	for _, a := range o.openArgs() {
		words = append(words, execQuote(a))
	}
	body := "[Desktop Entry]\nType=Application\nName=Dakort\nComment=Claude Code and Codex in your browser\n" +
		"Exec=" + strings.Join(words, " ") + "\nIcon=" + icon + "\nTerminal=false\nCategories=Development;\n"
	return os.WriteFile(p, []byte(body), 0o644)
}

func removeShortcut(o setupOpts) error {
	os.Remove(filepath.Join(o.home, "dakort.png"))
	p, err := shortcutPath()
	if err != nil {
		return err
	}
	return os.Remove(p)
}

// execQuote quotes one word of a desktop entry's Exec line: inside double
// quotes, a backslash before " ` $ and \, then every backslash doubled
// again, as the key's value is itself an escaped string; % doubled, or it
// would start a field code.
func execQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`, `%`, `%%`)
	return strings.ReplaceAll(`"`+r.Replace(s)+`"`, `\`, `\\`)
}
