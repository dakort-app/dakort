package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/dakort-app/dakort/internal/server"
)

const shortcutPlace = "Dakort to the Start menu"

// An Internet shortcut (.url) in the user's Start menu, not a .lnk to
// `dakort open`: the program is a console one, and a .lnk would flash a
// console window on every click. The browser setup opened holds the
// sign-in cookie, and a .url opens that same default browser. The token
// stays out of it: the Start menu folder roams with the profile.
func shortcutPath() (string, error) {
	d := os.Getenv("APPDATA")
	if d == "" {
		return "", errors.New("APPDATA is not set")
	}
	return filepath.Join(d, "Microsoft", "Windows", "Start Menu", "Programs", "Dakort.url"), nil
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
	ico := filepath.Join(o.home, "dakort.ico")
	if err := os.WriteFile(ico, icoFromPNG(png, 192), 0o644); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	body := fmt.Sprintf("[InternetShortcut]\r\nURL=http://127.0.0.1:%d/\r\nIconFile=%s\r\nIconIndex=0\r\n", o.port, ico)
	return os.WriteFile(p, []byte(body), 0o644)
}

func removeShortcut(o setupOpts) error {
	os.Remove(filepath.Join(o.home, "dakort.ico"))
	p, err := shortcutPath()
	if err != nil {
		return err
	}
	return os.Remove(p)
}
