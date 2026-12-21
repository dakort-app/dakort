package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os/exec"
	"sync"
	"time"
)

// GET /api/clis/auth says, per CLI, whether it is installed and signed in,
// so the first page can say what to do before a turn fails on it (a
// signed-out Codex sat on Working for 15 seconds first). Measured
// 2026-12-18: `claude auth status` prints JSON with "loggedIn", and
// `codex login status` exits 0 when signed in. Each check is a CLI start,
// so answers are kept for a little while.

type cliAuth struct {
	Name     string `json:"name"`
	Found    bool   `json:"found"`
	SignedIn *bool  `json:"signedIn,omitempty"` // nil: could not tell
}

const cliAuthFor = 20 * time.Second

type cliAuthCache struct {
	mu   sync.Mutex
	at   time.Time
	last []cliAuth
}

func (s *Server) cliAuth(w http.ResponseWriter, r *http.Request) {
	c := &s.authCache
	c.mu.Lock()
	defer c.mu.Unlock()
	if r.URL.Query().Get("fresh") == "" && time.Since(c.at) < cliAuthFor && c.last != nil {
		writeJSON(w, c.last)
		return
	}
	paths := map[string]string{"claude": s.runner.clis.Claude(), "codex": s.runner.clis.Codex()}
	out := make([]cliAuth, 2)
	var wg sync.WaitGroup
	for i, name := range []string{"claude", "codex"} {
		out[i] = cliAuth{Name: name, Found: paths[name] != ""}
		if paths[name] == "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i].SignedIn = signedIn(r.Context(), name, paths[name])
		}()
	}
	wg.Wait()
	c.at, c.last = time.Now(), out
	writeJSON(w, out)
}

func signedIn(ctx context.Context, name, bin string) *bool {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	yes := func(b bool) *bool { return &b }
	switch name {
	case "claude":
		out, _ := exec.CommandContext(ctx, bin, "auth", "status").Output()
		var st struct {
			LoggedIn *bool `json:"loggedIn"`
		}
		if json.Unmarshal(out, &st) != nil || st.LoggedIn == nil {
			return nil // an older CLI without auth status
		}
		return st.LoggedIn
	case "codex":
		err := exec.CommandContext(ctx, bin, "login", "status").Run()
		if ctx.Err() != nil {
			return nil
		}
		if _, exited := err.(*exec.ExitError); err != nil && !exited {
			return nil
		}
		return yes(err == nil)
	}
	return nil
}
