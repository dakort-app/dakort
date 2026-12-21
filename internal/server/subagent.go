package server

// Subagents across agents: a session Dakort runs gets one more tool, from
// an MCP server Dakort serves itself (POST /mcp/{token}). A Claude session
// can hand a task to Codex, a Codex session to Claude. Dakort starts the
// other CLI as a session of its own in the same folder, files it as the
// caller's subagent (never listed, never a tab: it shows inside its
// parent), waits for its turn to end and returns its final answer as the
// tool's result. The token in the URL names the calling session; nothing
// else can call it, and only from this machine.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dakort-app/dakort/internal/agent"
)

// mcpLink is what a token stands for: the calling session and where it runs.
type mcpLink struct {
	session, provider, cwd string
}

type subagents struct {
	mu     sync.Mutex
	self   string // this server's loopback base URL; empty: no tool
	file   string // where parent links are kept; memory only when empty
	byTok  map[string]*mcpLink
	tokOf  map[string]string  // session -> its token
	parent map[string]string  // subagent session -> the session that ran it
	tool   map[string]string  // subagent session -> the tool call it ran for
	wait   map[string]chan Ev // subagent session -> its turn's done

	// running: each session's subagents at work, as background tasks, so
	// the composer shows a chip for each like the CLI's own agents.
	running map[string][]agent.Task
}

// subTaskPrefix marks a subagent's task id: "dakort:" and its session.
const subTaskPrefix = "dakort:"

// subTasks is a session's subagents at work, as tasks (hub.extraTasks).
func (r *runner) subTasks(session string) []agent.Task {
	r.sub.mu.Lock()
	defer r.sub.mu.Unlock()
	return append([]agent.Task(nil), r.sub.running[session]...)
}

// cliTasks is the session's own background tasks, as its CLI last said.
func (r *runner) cliTasks(session string) []agent.Task {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t := r.turns[session]; t != nil {
		return append([]agent.Task(nil), t.tasks...)
	}
	return nil
}

// showSubTask adds or removes a subagent's chip and republishes the
// parent's tasks (the hub adds the subagents to the CLI's list).
func (r *runner) showSubTask(parent string, k agent.Task, on bool) {
	r.sub.mu.Lock()
	if r.sub.running == nil {
		r.sub.running = map[string][]agent.Task{}
	}
	l := r.sub.running[parent][:0:0]
	for _, x := range r.sub.running[parent] {
		if x.ID != k.ID {
			l = append(l, x)
		}
	}
	if on {
		l = append(l, k)
	}
	if len(l) == 0 {
		delete(r.sub.running, parent)
	} else {
		r.sub.running[parent] = l
	}
	r.sub.mu.Unlock()
	r.hub.publish(Ev{Type: "tasks", Session: parent, Tasks: r.cliTasks(parent)})
}

// firstLine is a prompt's first line, cut to n runes: a chip's label
// when the call gave no description.
func firstLine(s string, n int) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	if r := []rune(s); len(r) > n {
		s = string(r[:n-1]) + "…"
	}
	return s
}

// stopSubTask stops a subagent from its chip: its turn is interrupted,
// and the call that asked for it answers that it was stopped.
func (r *runner) stopSubTask(parent, task string) (bool, error) {
	if !strings.HasPrefix(task, subTaskPrefix) {
		return false, nil
	}
	for _, k := range r.subTasks(parent) {
		if k.ID == task {
			return true, r.interrupt(strings.TrimPrefix(task, subTaskPrefix))
		}
	}
	return true, &httpError{status: 409, msg: "no such subagent (it may have ended)"}
}

// subLink is a subagent as kept on disk.
type subLink struct {
	Parent string `json:"parent"`
	Tool   string `json:"tool,omitempty"` // Claude's tool_use id, or the Codex item that made the call
}

// The tool each side gets, by the caller's provider.
var subTools = map[string]struct{ name, other, title, desc string }{
	"claude": {"codex", "codex", "Ask Codex",
		"Hand a task to Codex, OpenAI's coding agent, as your subagent in this same folder. " +
			"It sees nothing of this conversation: write the prompt as a complete brief (the goal, the files, what to return). " +
			"It works on its own and returns its final answer when done. " +
			"Use it for a second opinion from a different model, to review a change, or for work the user wants done by Codex. " +
			"Use this tool, not the codex command in a shell: the user sees this call as a Codex subagent in the chat and can stop it there, and a shell run stays hidden. " +
			"Call it directly, never through a subagent of your own."},
	"codex": {"claude", "claude", "Ask Claude",
		"Hand a task to Claude Code, Anthropic's coding agent, as your subagent in this same folder. " +
			"It sees nothing of this conversation: write the prompt as a complete brief (the goal, the files, what to return). " +
			"It works on its own and returns its final answer when done. " +
			"Use it for a second opinion from a different model, to review a change, or for work the user wants done by Claude. " +
			"Use this tool, not the claude command in a shell: the user sees this call as a Claude subagent in the chat and can stop it there, and a shell run stays hidden. " +
			"Call it directly, never through a subagent of your own."},
}

// mcpToolName is the tool as the calling CLI names it.
func mcpToolName(provider string) string {
	return "mcp__dakort__" + subTools[provider].name
}

func (r *runner) loadSubagents(file string) {
	r.sub.mu.Lock()
	defer r.sub.mu.Unlock()
	r.sub.file = file
	if file == "" {
		return
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return
	}
	var saved map[string]subLink
	if json.Unmarshal(data, &saved) != nil {
		log.Printf("subagents file %s is damaged; starting without it", file)
		return
	}
	for child, l := range saved {
		r.sub.parent[child], r.sub.tool[child] = l.Parent, l.Tool
		if r.idx != nil {
			r.idx.SetParent(child, l.Parent)
		}
	}
}

// mcpURL is the tool server's address for a process of session, minted on
// first use. Empty when there is no tool: no address known, or session is
// itself a subagent (one level only, so two agents cannot hand a task back
// and forth forever).
func (r *runner) mcpURL(session, provider, cwd, parent string) string {
	r.sub.mu.Lock()
	defer r.sub.mu.Unlock()
	if r.sub.self == "" || parent != "" || r.sub.parent[session] != "" || subTools[provider].name == "" {
		return ""
	}
	tok := r.sub.tokOf[session]
	if tok == "" {
		b := make([]byte, 24)
		if _, err := rand.Read(b); err != nil {
			return ""
		}
		tok = hex.EncodeToString(b)
		r.sub.tokOf[session] = tok
	}
	r.sub.byTok[tok] = &mcpLink{session: session, provider: provider, cwd: cwd}
	return r.sub.self + "/mcp/" + tok
}

// rekeyMCP moves a token to the id a CLI chose for a new session.
func (r *runner) rekeyMCP(old, id string) {
	r.sub.mu.Lock()
	defer r.sub.mu.Unlock()
	if tok := r.sub.tokOf[old]; tok != "" {
		delete(r.sub.tokOf, old)
		r.sub.tokOf[id] = tok
		r.sub.byTok[tok].session = id
	}
}

// claudeMCP is --mcp-config for a Claude process with the tool at url.
// writeMCPConfig writes Claude's MCP config to a file of its own, 0600.
func writeMCPConfig(config string) (string, error) {
	f, err := os.CreateTemp("", "dakort-mcp-*.json")
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(config); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), f.Close()
}

// dropMCPConfig removes a turn's MCP config file. Called with r.mu held.
func dropMCPConfig(t *turn) {
	if t.mcpFile != "" {
		os.Remove(t.mcpFile)
		t.mcpFile = ""
	}
}

func claudeMCP(url string) string {
	b, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"dakort": map[string]any{"type": "http", "url": url}}})
	return string(b)
}

// linkChild files child as parent's subagent, before its turn is
// announced, and readies the wait for its end.
func (r *runner) linkChild(child, parent, tool string) {
	r.sub.mu.Lock()
	r.sub.parent[child], r.sub.tool[child] = parent, tool
	r.sub.wait[child] = make(chan Ev, 1)
	saved := make(map[string]subLink, len(r.sub.parent))
	for c, p := range r.sub.parent {
		saved[c] = subLink{Parent: p, Tool: r.sub.tool[c]}
	}
	file := r.sub.file
	r.sub.mu.Unlock()
	if r.idx != nil {
		r.idx.SetParent(child, parent)
	}
	if file != "" {
		data, _ := json.MarshalIndent(saved, "", "  ")
		tmp := file + ".tmp"
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err == nil {
			if err := os.WriteFile(tmp, data, 0o600); err == nil {
				err = os.Rename(tmp, file)
				if err != nil {
					log.Printf("subagents: %v", err)
				}
			}
		}
	}
}

// parentOf is the hub's: a subagent's parent and tool call, empty for any
// other session.
func (r *runner) parentOf(session string) (string, string) {
	r.sub.mu.Lock()
	defer r.sub.mu.Unlock()
	return r.sub.parent[session], r.sub.tool[session]
}

// SubagentInfo is one subagent of a session, for its page.
type SubagentInfo struct {
	Session  string `json:"session"`
	Provider string `json:"provider"`
	Tool     string `json:"tool,omitempty"`
}

// subagentsOf lists a session's subagents.
func (s *Server) subagentsOf(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	out := []SubagentInfo{}
	s.runner.sub.mu.Lock()
	for c, p := range s.runner.sub.parent {
		if p == id {
			out = append(out, SubagentInfo{Session: c, Tool: s.runner.sub.tool[c]})
		}
	}
	s.runner.sub.mu.Unlock()
	for i := range out {
		if sess, ok := s.idx.Get(out[i].Session); ok {
			out[i].Provider = sess.Provider
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// subagentDone is the hub's onDone: a subagent's turn ended.
func (r *runner) subagentDone(e Ev) {
	r.sub.mu.Lock()
	ch := r.sub.wait[e.Session]
	delete(r.sub.wait, e.Session)
	r.sub.mu.Unlock()
	if ch != nil {
		ch <- e
	}
}

// runSubagent starts the other agent on prompt for the calling session
// and waits for its answer. A cancelled ctx (the caller was stopped)
// stops it.
func (r *runner) runSubagent(ctx context.Context, from *mcpLink, prompt, desc, tool string) (answer, child string, err error) {
	other := subTools[from.provider].other
	st := r.settingsOf(from.session)
	reply, err := r.send("", sendRequest{
		PromptID: newUUID(), Cwd: from.cwd, Provider: other, Text: prompt,
		PermissionMode: st.permissionMode, parent: from.session, tool: tool,
	})
	if err != nil {
		return "", "", err
	}
	child = reply.Session
	r.sub.mu.Lock()
	ch := r.sub.wait[child]
	r.sub.mu.Unlock()
	if ch == nil {
		return "", child, errors.New("the subagent's turn was not filed")
	}
	if desc = strings.TrimSpace(desc); desc == "" {
		desc = firstLine(prompt, 80)
	}
	k := agent.Task{ID: subTaskPrefix + child, Type: "dakort_" + other, Description: desc, ToolUseID: tool, Started: time.Now().UTC().Format(time.RFC3339)}
	r.showSubTask(from.session, k, true)
	defer r.showSubTask(from.session, k, false)
	select {
	case e := <-ch:
		switch {
		case e.Error != "":
			return "", child, errors.New(e.Error)
		case e.Result == nil:
			return "", child, errors.New("the subagent ended without an answer")
		case e.Result.Interrupted:
			return "", child, errors.New("the subagent was stopped")
		case !e.Result.OK:
			msg := strings.Join(e.Result.Errors, "; ")
			if msg == "" {
				msg = "the subagent failed"
			}
			return e.Result.Text, child, errors.New(msg)
		}
		return e.Result.Text, child, nil
	case <-ctx.Done():
		_ = r.interrupt(child)
		return "", child, ctx.Err()
	}
}

// sameMachine is a request from this computer: loopback, or one of its
// own addresses calling itself.
func sameMachine(req *http.Request) bool {
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	if la, ok := req.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
		if lh, _, err := net.SplitHostPort(la.String()); err == nil {
			return net.ParseIP(lh).Equal(ip)
		}
	}
	return false
}

type rpcReq struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// keepAlive is how often a long tool call's open response gets a comment,
// so no client or proxy between gives up on a quiet connection.
var keepAlive = 20 * time.Second

// mcp serves the tool over MCP's streamable HTTP: JSON-RPC posts, a
// tools/call answered as an event stream that stays open until the
// subagent is done.
func (s *Server) mcp(w http.ResponseWriter, req *http.Request) {
	if !sameMachine(req) {
		http.NotFound(w, req)
		return
	}
	s.runner.sub.mu.Lock()
	link := s.runner.sub.byTok[req.PathValue("token")]
	var from mcpLink
	if link != nil {
		from = *link
	}
	s.runner.sub.mu.Unlock()
	// A token works only while its session's CLI runs: one read off an
	// old process list is no use once that turn has ended.
	if link != nil {
		s.runner.mu.Lock()
		t := s.runner.turns[from.session]
		s.runner.mu.Unlock()
		if t == nil {
			link = nil
		}
	}
	if link == nil {
		http.NotFound(w, req)
		return
	}
	if req.Method != http.MethodPost {
		// No server-initiated stream (GET), nothing to end (DELETE).
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, 4<<20))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var m rpcReq
	if json.Unmarshal(body, &m) != nil || m.Method == "" {
		writeRPC(w, nil, nil, &rpcErr{-32700, "parse error"})
		return
	}
	if len(m.ID) == 0 || string(m.ID) == "null" {
		w.WriteHeader(http.StatusAccepted) // a notification
		return
	}
	tool := subTools[from.provider]
	switch m.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(m.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		writeRPC(w, m.ID, map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "dakort", "title": "Dakort", "version": s.hub.build},
		}, nil)
	case "ping":
		writeRPC(w, m.ID, map[string]any{}, nil)
	case "tools/list":
		writeRPC(w, m.ID, map[string]any{"tools": []any{map[string]any{
			"name": tool.name, "title": tool.title, "description": tool.desc,
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"prompt":      map[string]any{"type": "string", "description": "The task, as a complete brief"},
					"description": map[string]any{"type": "string", "description": "A short (3 to 5 word) label for the task"},
				},
				"required": []string{"prompt"},
			},
		}}}, nil)
	case "tools/call":
		var p struct {
			Name      string `json:"name"`
			Arguments struct {
				Prompt      string `json:"prompt"`
				Description string `json:"description"`
			} `json:"arguments"`
			Meta json.RawMessage `json:"_meta"`
		}
		if json.Unmarshal(m.Params, &p) != nil || p.Name != tool.name {
			writeRPC(w, m.ID, nil, &rpcErr{-32602, "unknown tool"})
			return
		}
		if strings.TrimSpace(p.Arguments.Prompt) == "" {
			writeRPC(w, m.ID, toolText("prompt is empty", true), nil)
			return
		}
		// The call's id, to show the subagent under it: Claude's
		// tool_use id, or Codex's call id, which its transcript's
		// McpToolCall item carries too.
		var meta struct {
			ToolUse string `json:"claudecode/toolUseId"`
			Call    string `json:"callId"`
		}
		_ = json.Unmarshal(p.Meta, &meta)
		call := meta.ToolUse
		if call == "" {
			call = meta.Call
		}
		log.Printf("session %s: asks %s (call %s)", from.session, tool.other, call)
		s.callTool(w, req, m.ID, &from, p.Arguments.Prompt, p.Arguments.Description, call)
	default:
		writeRPC(w, m.ID, nil, &rpcErr{-32601, "method not found"})
	}
}

// callTool runs the subagent, keeping the response alive while it works.
func (s *Server) callTool(w http.ResponseWriter, req *http.Request, id json.RawMessage, from *mcpLink, prompt, desc, call string) {
	fl, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if fl != nil {
		fl.Flush()
	}
	type out struct {
		answer, child string
		err           error
	}
	done := make(chan out, 1)
	go func() {
		a, c, err := s.runner.runSubagent(req.Context(), from, prompt, desc, call)
		done <- out{a, c, err}
	}()
	tick := time.NewTicker(keepAlive)
	defer tick.Stop()
	for {
		select {
		case o := <-done:
			res := toolText(o.answer, false)
			if o.err != nil {
				msg := o.err.Error()
				if o.answer != "" {
					msg = o.answer + "\n\n" + msg
				}
				res = toolText(msg, true)
			}
			if o.child != "" {
				res["_meta"] = map[string]any{"dakort/session": o.child}
			}
			data, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": res})
			fmt.Fprintf(w, "event: message\ndata: %s\n\n", data)
			if fl != nil {
				fl.Flush()
			}
			return
		case <-tick.C:
			if _, err := io.WriteString(w, ": working\n\n"); err != nil {
				return // gone; runSubagent sees the context end
			}
			if fl != nil {
				fl.Flush()
			}
		}
	}
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func toolText(text string, isErr bool) map[string]any {
	if text == "" {
		text = "(no answer)"
	}
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": isErr}
}

func writeRPC(w http.ResponseWriter, id json.RawMessage, result any, e *rpcErr) {
	msg := map[string]any{"jsonrpc": "2.0", "id": id}
	if e != nil {
		msg["error"] = e
	} else {
		msg["result"] = result
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(msg)
}
