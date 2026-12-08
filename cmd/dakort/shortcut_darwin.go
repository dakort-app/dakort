package main

import (
	"os"
	"path/filepath"
	"strings"
)

const shortcutPlace = "Dakort to Applications (and Launchpad)"

// A small app in ~/Applications whose program runs `dakort open`, so
// Launchpad and Spotlight find "Dakort". It has the system's plain app
// icon: a proper one needs an .icns, which the build does not make.
func shortcutPath() (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "Applications", "Dakort.app"), nil
}

const shortcutPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>Dakort</string>
	<key>CFBundleDisplayName</key><string>Dakort</string>
	<key>CFBundleIdentifier</key><string>app.dakort.open</string>
	<key>CFBundleExecutable</key><string>Dakort</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>LSUIElement</key><true/>
</dict>
</plist>
`

func writeShortcut(o setupOpts, svc service) error {
	app, err := shortcutPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(shortcutPlist), 0o644); err != nil {
		return err
	}
	words := []string{shQuote(svc.exe())}
	for _, a := range o.openArgs() {
		words = append(words, shQuote(a))
	}
	script := "#!/bin/sh\nexec " + strings.Join(words, " ") + "\n"
	return os.WriteFile(filepath.Join(app, "Contents", "MacOS", "Dakort"), []byte(script), 0o755)
}

// removeShortcut takes out the files it wrote and then the folders, each
// only once empty: never a recursive delete of a computed path.
func removeShortcut(o setupOpts) error {
	app, err := shortcutPath()
	if err != nil {
		return err
	}
	os.Remove(filepath.Join(app, "Contents", "MacOS", "Dakort"))
	os.Remove(filepath.Join(app, "Contents", "Info.plist"))
	os.Remove(filepath.Join(app, "Contents", "MacOS"))
	os.Remove(filepath.Join(app, "Contents"))
	return os.Remove(app)
}

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
