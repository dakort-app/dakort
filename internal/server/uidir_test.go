package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A UI folder swapped under a running server is served at once, open pages
// are told, and a file only the build before had stays reachable. Both
// builds have the same index.html, as real ones do (no hashes in names).
func TestUIDir(t *testing.T) {
	root := t.TempDir()
	build := func(name, index, asset string) string {
		d := filepath.Join(root, name)
		os.MkdirAll(filepath.Join(d, "assets"), 0o755)
		os.WriteFile(filepath.Join(d, "index.html"), []byte(index), 0o644)
		os.WriteFile(filepath.Join(d, "assets", asset), []byte("js "+name), 0o644)
		return d
	}
	link := filepath.Join(root, "current")
	// Windows makes a symlink only with Developer Mode or as an
	// administrator; without, there is no deploy here to test.
	if err := os.Symlink(build("a", "<p>app</p>", "a.js"), link); err != nil {
		t.Skip("no symlinks here:", err)
	}

	s := New(Config{Token: "tok", UIDir: link})
	t.Cleanup(s.Close)
	get := func(p string) (int, string) {
		w := httptest.NewRecorder()
		s.ui.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		return w.Code, w.Body.String()
	}
	if _, body := get("/"); body != "<p>app</p>" {
		t.Fatalf("the folder's UI: %q", body)
	}
	sub, _, snap := s.hub.subscribe("")
	var first Ev
	json.Unmarshal(snap.data, &first)
	if first.UI == "" {
		t.Fatalf("the snapshot names no UI: %s", snap.data)
	}

	// The deploy: a new build beside, then the link moved in one rename.
	tmp := filepath.Join(root, "next")
	os.Symlink(build("b", "<p>app</p>", "b.js"), tmp)
	if err := os.Rename(tmp, link); err != nil {
		// Windows will not rename a link over another one, so the
		// one-rename deploy is a Unix move only.
		if runtime.GOOS == "windows" {
			t.Skip("no link-over-link rename here:", err)
		}
		t.Fatal(err)
	}
	select {
	case e := <-sub.ch:
		var got Ev
		json.Unmarshal(e.data, &got)
		if got.Type != "ui" || got.UI == "" || got.UI == first.UI {
			t.Fatalf("the event after the swap: %s", e.data)
		}
	case <-time.After(3 * uiDirEvery):
		t.Fatal("no ui event after the swap")
	}
	if code, body := get("/assets/b.js"); code != 200 || body != "js b" {
		t.Errorf("after the swap: %d %q", code, body)
	}
	if code, body := get("/assets/a.js"); code != 200 || !strings.Contains(body, "js a") {
		t.Errorf("the old build's file, for a page still on it: %d %q", code, body)
	}
}

// Without a folder, the built-in UI.
func TestUIBuiltIn(t *testing.T) {
	s := New(Config{Token: "tok"})
	t.Cleanup(s.Close)
	w := httptest.NewRecorder()
	s.ui.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "<html") {
		t.Fatalf("built-in UI: %d", w.Code)
	}
}
