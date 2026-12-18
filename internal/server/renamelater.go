package server

import (
	"errors"
	"sync"
	"time"
)

// Renaming a session while a turn runs. The name is stored the CLI's way
// (/rename for Claude, the app-server for Codex), and either needs the
// session free: /rename is itself a turn, and a second process writing
// would fork the transcript. So the name waits here, shows in the list at
// once, and is applied when the turn has ended. A second rename before
// then replaces the first.
type laterNames struct {
	mu sync.Mutex
	m  map[string]*laterName
}

type laterName struct {
	title string
	sent  time.Time // when it was applied; kept until the index has it
}

// laterPoll is how often a waiting name checks whether its turn has ended.
var laterPoll = 2 * time.Second

// laterKeep is how long an applied name still shows when the index has
// not read it back yet.
const laterKeep = time.Minute

func (s *Server) renameLater(id, title string) {
	s.later.mu.Lock()
	if s.later.m == nil {
		s.later.m = map[string]*laterName{}
	}
	n, waiting := s.later.m[id]
	waiting = waiting && n.sent.IsZero()
	s.later.m[id] = &laterName{title: title}
	s.later.mu.Unlock()
	s.hub.publish(Ev{Type: "sessions"})
	if !waiting {
		go s.applyLater(id)
	}
}

// applyLater waits for the session's turn to end, then names it.
func (s *Server) applyLater(id string) {
	for {
		time.Sleep(laterPoll)
		if s.runner.running(id) {
			continue
		}
		s.later.mu.Lock()
		n := s.later.m[id]
		s.later.mu.Unlock()
		if n == nil || !n.sent.IsZero() {
			return
		}
		err := s.renameNow(id, n.title)
		var he *httpError
		if errors.As(err, &he) && he.status == 409 {
			continue // a turn started again in the meantime
		}
		s.later.mu.Lock()
		if s.later.m[id] == n {
			if err != nil {
				delete(s.later.m, id) // the old name shows again
			} else {
				n.sent = time.Now()
			}
		}
		s.later.mu.Unlock()
		s.hub.publish(Ev{Type: "sessions"})
		return
	}
}

// laterTitle is the name a session shows while its rename waits or until
// the index has read it back ("" when none).
func (s *Server) laterTitle(id, indexed string) string {
	s.later.mu.Lock()
	defer s.later.mu.Unlock()
	n := s.later.m[id]
	if n == nil {
		return ""
	}
	if !n.sent.IsZero() && (indexed == n.title || time.Since(n.sent) > laterKeep) {
		delete(s.later.m, id)
		return ""
	}
	return n.title
}
