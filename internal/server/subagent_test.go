package server_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dakort-app/dakort/internal/claude"
	"github.com/dakort-app/dakort/internal/codex"
	"github.com/dakort-app/dakort/internal/index"
	"github.com/dakort-app/dakort/internal/server"
	"github.com/dakort-app/dakort/internal/testcwd"
	"github.com/dakort-app/dakort/internal/transcript"
)

// A Claude session asks Codex through Dakort's own tool: Codex runs as its
// subagent in the same folder, the answer comes back as the tool's result,
// and the Codex session is filed under its parent, never listed.
func TestRealAskCodex(t *testing.T) {
	t.Parallel()
	askOther(t, "claude", "codex")
}

// The same the other way: a Codex session asks Claude. Both ask first
// (manual): the tool itself never waits on an approval.
func TestRealAskClaude(t *testing.T) {
	t.Parallel()
	askOther(t, "codex", "claude")
}

func askOther(t *testing.T, provider, other string) {
	if testing.Short() {
		t.Skip("real CLI test")
	}
	if _, err := claude.FindBinary(); err != nil {
		t.Skip(err)
	}
	if _, err := codex.FindBinary(); err != nil {
		t.Skip(err)
	}
	// The tool's address is the server's own, so the listener comes first.
	srv := httptest.NewUnstartedServer(nil)
	base := "http://" + srv.Listener.Addr().String()
	links := filepath.Join(t.TempDir(), "subagents.json")
	s := server.New(server.Config{Token: token, Index: index.New(), Assets: transcript.Dir(t.TempDir()), Self: base, Subagents: links})
	srv.Config.Handler = s.Handler()
	srv.Start()
	t.Cleanup(srv.Close)
	t.Cleanup(s.Close)

	st := openStream(t, base, "")
	pos := 0
	st.wait(t, &pos, "snapshot", func(e server.Ev) bool { return e.Type == "snapshot" })

	cwd := testcwd.New(t)
	if err := os.WriteFile(filepath.Join(cwd, "note.txt"), []byte("the secret word is pumpkin\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{
		"promptId": testcwd.UUID(), "cwd": cwd, "provider": provider, "permissionMode": "manual",
		"text": "Use your " + other + " tool (from the dakort MCP server) to ask " + other + " to read note.txt in this folder and reply with only the secret word. " +
			"Then reply with exactly the word it answered, nothing else.",
	}
	if provider == "claude" {
		body["model"] = "haiku"
	}
	code, out := post(t, base+"/api/sessions", body)
	var rep struct{ Session string }
	if code != 202 || json.Unmarshal(out, &rep) != nil {
		t.Fatalf("new session: %d %s", code, out)
	}
	parent := rep.Session
	if provider == "codex" {
		t.Cleanup(func() { removeTestRollout(t, parent) })
	}

	// The subagent's own turn, announced under its own id.
	var child string
	st.wait(t, &pos, "subagent turn", func(e server.Ev) bool {
		if e.Type == "turn" && e.State == "starting" && e.Session != parent {
			if e.Parent != parent || e.Tool == "" {
				t.Errorf("subagent turn: parent %q tool %q", e.Parent, e.Tool)
			}
			child = e.Session
			return true
		}
		return false
	})
	if other == "codex" {
		t.Cleanup(func() { removeTestRollout(t, child) })
	}
	// A chip on the parent while it works, gone once it answers.
	subTask := func(e server.Ev) bool {
		for _, k := range e.Tasks {
			if k.ID == "dakort:"+child && k.Type == "dakort_"+other && k.Description != "" {
				return true
			}
		}
		return false
	}
	st.wait(t, &pos, "subagent chip", func(e server.Ev) bool { return e.Type == "tasks" && e.Session == parent && subTask(e) })
	cdone := st.wait(t, &pos, "subagent done", turnDone(child))
	if r := cdone.ev.Result; r == nil || !r.OK || !strings.Contains(strings.ToLower(r.Text), "pumpkin") {
		t.Fatalf("subagent: %+v %s", r, cdone.ev.Error)
	}
	st.wait(t, &pos, "subagent chip gone", func(e server.Ev) bool { return e.Type == "tasks" && e.Session == parent && !subTask(e) })
	done := st.wait(t, &pos, "done", turnDone(parent))
	if r := done.ev.Result; r == nil || !r.OK || oneWord(r.Text) != "pumpkin" {
		t.Fatalf("parent: %+v %s", r, done.ev.Error)
	}

	// Filed under its parent: its rows load by id, it is never listed.
	if resp, body := fetch(t, base+"/api/sessions/"+child+"/rows", token); resp.StatusCode != 200 || !strings.Contains(string(body), "pumpkin") {
		t.Errorf("subagent rows: %d", resp.StatusCode)
	}
	if _, listed := findSession(t, base, child); listed {
		t.Error("the subagent is listed as a session of its own")
	}
	var subs []server.SubagentInfo
	if resp, body := fetch(t, base+"/api/sessions/"+parent+"/subagents", token); resp.StatusCode != 200 || json.Unmarshal(body, &subs) != nil ||
		len(subs) != 1 || subs[0].Session != child || subs[0].Provider != other || subs[0].Tool == "" {
		t.Errorf("subagents: %d %+v", resp.StatusCode, subs)
	}
	// The parent's transcript has the call the subagent is filed under.
	var page struct {
		Rows []transcript.Row `json:"rows"`
	}
	found := false
	if resp, body := fetch(t, base+"/api/sessions/"+parent+"/rows", token); resp.StatusCode == 200 && json.Unmarshal(body, &page) == nil {
		for _, r := range page.Rows {
			for _, b := range r.Blocks {
				found = found || len(subs) == 1 && b.Type == "tool_use" && b.ID == subs[0].Tool && b.Name == "mcp__dakort__"+other
			}
		}
	}
	if !found {
		t.Errorf("no %s call in the parent's rows with the subagent's call id", other)
	}
	data, err := os.ReadFile(links)
	if err != nil || !strings.Contains(string(data), child) {
		t.Errorf("link not kept: %v %s", err, data)
	}
}
