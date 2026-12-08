package cliver

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestOlder(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"2.0.28", "2.1.200", true},
		{"2.1.200", "2.1.200", false},
		{"2.1.333 (Claude Code)", "2.1.200", false},
		{"codex-cli 0.9.0", "0.163.0", true},
		{"0.163.0", "0.99.0", false}, // numbers, not text
		{"", "2.1.200", true},          // unknown is older than known
		{"2.1.200", "", false},
		{"", "", false},
	} {
		if got := Older(c.a, c.b); got != c.want {
			t.Errorf("Older(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
	if TooOld("claude", "") {
		t.Error("an unknown version must not be judged too old")
	}
	if !TooOld("claude", "2.0.28") || TooOld("claude", "2.1.333") {
		t.Error("TooOld got the floor wrong")
	}
}

// fake writes a program called name into dir that prints version.
func fake(t *testing.T, dir, name, version string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	body := "#!/bin/sh\necho '" + version + " (Claude Code)'\n"
	if runtime.GOOS == "windows" {
		p += ".cmd"
		body = "@echo " + version + " (Claude Code)\r\n"
	}
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// Two copies on PATH, the old one first (the Mac of 2026-12-01): the
// newest is the one to run, whatever the order.
func TestNewestOnPath(t *testing.T) {
	root := t.TempDir()
	old := fake(t, filepath.Join(root, "usr-local-bin"), "claude", "2.0.28")
	cur := fake(t, filepath.Join(root, "homebrew-bin"), "claude", "2.1.333")
	t.Setenv("PATH", filepath.Dir(old)+string(os.PathListSeparator)+filepath.Dir(cur)+string(os.PathListSeparator)+filepath.Dir(old))
	copies := OnPath("claude")
	if len(copies) != 2 {
		t.Fatalf("OnPath = %v, want the two copies once each", copies)
	}
	if got := Newest(copies); got != cur {
		t.Errorf("Newest = %s, want %s", got, cur)
	}
	if v := Version(old); v != "2.0.28" {
		t.Errorf("Version(old) = %q", v)
	}
	if got := Newest([]string{cur, old}); got != cur {
		t.Errorf("Newest in the other order = %s", got)
	}
}
