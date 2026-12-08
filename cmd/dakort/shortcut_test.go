package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIcoFromPNG(t *testing.T) {
	png := []byte("\x89PNG fake")
	ico := icoFromPNG(png, 192)
	if binary.LittleEndian.Uint16(ico[2:]) != 1 || binary.LittleEndian.Uint16(ico[4:]) != 1 {
		t.Fatalf("header %x", ico[:6])
	}
	if ico[6] != 192 || ico[7] != 192 {
		t.Fatalf("size %d x %d", ico[6], ico[7])
	}
	if binary.LittleEndian.Uint32(ico[14:]) != uint32(len(png)) || binary.LittleEndian.Uint32(ico[18:]) != 22 {
		t.Fatal("length or offset wrong")
	}
	if !bytes.Equal(ico[22:], png) {
		t.Fatal("the PNG is not what follows the header")
	}
}

// The entry is written where this system lists programs (a temp home
// standing in), rewritten in place by a second setup, and gone after
// uninstall, marker included; a test's service name makes none.
func TestShortcut(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("HOME", dir)
	p, err := shortcutPath()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p, dir) {
		t.Fatalf("the entry would go to %s, outside the temp home", p)
	}
	home := filepath.Join(dir, "madetest home")
	os.MkdirAll(home, 0o700)

	other := setupOpts{port: 3005, home: home, name: "DakortTest"}
	addShortcut(other, newService(other))
	if exists(p) {
		t.Fatal("a test's service made the user's entry")
	}

	o := setupOpts{port: 3005, home: home, name: defaultServiceName}
	addShortcut(o, newService(o))
	o.port = 3006
	addShortcut(o, newService(o))
	if !exists(filepath.Join(home, shortcutMark)) {
		t.Fatal("no mark")
	}
	body := readEntry(t, p)
	if !strings.Contains(body, "3006") || strings.Contains(body, "3005") {
		t.Fatalf("the second setup's port is not the one in the entry:\n%s", body)
	}
	if strings.Contains(body, "token") {
		t.Fatalf("a token in the entry:\n%s", body)
	}

	dropShortcut(o)
	if exists(p) || exists(filepath.Join(home, shortcutMark)) {
		t.Fatal("uninstall left the entry or the mark")
	}
}

// The hook at the service's start acts only for the copy in the default
// install folder: this test binary, like a test's service, makes none.
func TestServiceShortcutOnlyInstalled(t *testing.T) {
	dir := t.TempDir()
	for _, k := range []string{"APPDATA", "LOCALAPPDATA", "XDG_DATA_HOME", "HOME"} {
		t.Setenv(k, dir)
	}
	serviceShortcut("127.0.0.1:3005", "")
	p, _ := shortcutPath()
	if exists(p) {
		t.Fatal("a server outside the install folder made the entry")
	}
}

// readEntry is the entry's text: the file, or the app's program on a Mac.
func readEntry(t *testing.T, p string) string {
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		p = filepath.Join(p, "Contents", "MacOS", "Dakort")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
