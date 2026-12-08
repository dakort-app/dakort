package server_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/dakort-app/dakort/internal/index"
	"github.com/dakort-app/dakort/internal/server"
	"github.com/dakort-app/dakort/internal/transcript"
)

// The file tree's menu: rename and new file or folder stay inside the
// project, never overwrite, and leave .git alone.
func TestFilesRenameAndCreate(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "proj")
	for name, body := range map[string]string{"a.txt": "a", "b.txt": "b", "sub/c.txt": "c", ".git/config": "x"} {
		p := filepath.Join(root, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	s := server.New(server.Config{Token: token, Trash: filepath.Join(tmp, "trash"), Assets: transcript.Dir(filepath.Join(tmp, "assets")),
		Index: &index.Index{Root: filepath.Join(tmp, "projects"), Registry: filepath.Join(tmp, "sessions")}})
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	t.Cleanup(s.Close)
	base := srv.URL
	if code, out := post(t, base+"/api/folders/open", map[string]string{"path": root}); code != 200 {
		t.Fatalf("open: %d %s", code, out)
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			return "<none>"
		}
		return string(b)
	}
	call := func(op, path string, body any) (int, string) {
		t.Helper()
		code, out := post(t, fileURL(base, op, root, path), body)
		var r struct{ Path, Error string }
		json.Unmarshal(out, &r)
		return code, r.Path + r.Error
	}

	if code, p := call("rename", "a.txt", map[string]string{"to": "sub/a2.txt"}); code != 200 || p != "sub/a2.txt" || read("sub/a2.txt") != "a" || read("a.txt") != "<none>" {
		t.Fatalf("rename into a folder: %d %q", code, p)
	}
	if code, p := call("rename", "sub", map[string]string{"to": "lib"}); code != 200 || p != "lib" || read("lib/c.txt") != "c" {
		t.Fatalf("rename a folder: %d %q", code, p)
	}
	for _, c := range []struct {
		from, to string
		want     int
	}{
		{"b.txt", "lib/c.txt", 409},  // taken: never written over
		{"b.txt", "../out.txt", 400}, // outside
		{"b.txt", ".git/b.txt", 400}, // into .git
		{".git/config", "x", 403},    // out of .git
		{"nope.txt", "y.txt", 404},
		{"b.txt", "none/b.txt", 400}, // no such folder
	} {
		if code, msg := call("rename", c.from, map[string]string{"to": c.to}); code != c.want {
			t.Errorf("rename %q to %q: %d %q, want %d", c.from, c.to, code, msg, c.want)
		}
	}
	if read("b.txt") != "b" || read("lib/c.txt") != "c" {
		t.Error("a refused rename changed a file")
	}

	if code, p := call("create", "lib/new.md", map[string]bool{"dir": false}); code != 200 || p != "lib/new.md" || read("lib/new.md") != "" {
		t.Fatalf("new file: %d %q", code, p)
	}
	if code, p := call("create", "docs", map[string]bool{"dir": true}); code != 200 || p != "docs" {
		t.Fatalf("new folder: %d %q", code, p)
	}
	if fi, err := os.Stat(filepath.Join(root, "docs")); err != nil || !fi.IsDir() {
		t.Fatal("the new folder is not there")
	}
	for path, want := range map[string]int{"b.txt": 409, "docs": 409, "../x": 400, ".git/y": 403, "none/z.txt": 400} {
		if code, msg := call("create", path, map[string]bool{"dir": false}); code != want {
			t.Errorf("create %q: %d %q, want %d", path, code, msg, want)
		}
	}
	if read("b.txt") != "b" {
		t.Error("create wrote over a file")
	}

	// Reveal (not run here: it would open Finder) checks the path first.
	for path, want := range map[string]int{"nope.txt": 404, "../x": 400} {
		if code, msg := call("reveal", path, map[string]any{}); code != want {
			t.Errorf("reveal %q: %d %q, want %d", path, code, msg, want)
		}
	}
}
