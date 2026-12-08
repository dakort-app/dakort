package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dakort-app/dakort/internal/index"
)

// A Claude older than the app needs (2026-12-01: 2.0.28, which knows no
// --permission-mode auto): a send says so in words and starts an update,
// rather than starting the CLI and showing its flag error.
func TestSendToATooOldCLI(t *testing.T) {
	isolateCLIHomes(t)
	root := t.TempDir()
	bin := filepath.Join(root, "madetest-claude")
	body := "#!/bin/sh\necho '2.0.28 (Claude Code)'\n"
	if runtime.GOOS == "windows" {
		bin += ".cmd"
		body = "@echo 2.0.28 (Claude Code)\r\n"
	}
	if err := os.WriteFile(bin, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	f := newFakeCLIs()
	s := New(Config{Token: "tok", ClaudeBin: bin,
		Index:     &index.Index{Root: filepath.Join(root, "projects"), Registry: filepath.Join(root, "sessions")},
		CLIUpdate: CLIUpdateConfig{Run: f.run, Codex: func() string { return "" }}})
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	t.Cleanup(s.Close)

	data, _ := json.Marshal(map[string]string{"cwd": root, "text": "hi", "promptId": "madetest-1", "provider": "claude"})
	req, _ := http.NewRequest("POST", srv.URL+"/api/sessions", strings.NewReader(string(data)))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "dakort_token", Value: "tok"})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var reply struct {
		Error string `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&reply)
	if resp.StatusCode == 200 || !strings.Contains(reply.Error, "2.0.28") || !strings.Contains(reply.Error, "too old") || !strings.Contains(reply.Error, "updating it now") {
		t.Fatalf("status %d, said %q", resp.StatusCode, reply.Error)
	}
	if got := waitFor(t, f.updates, "no update started"); got != bin {
		t.Errorf("updated %s, want %s", got, bin)
	}
}
