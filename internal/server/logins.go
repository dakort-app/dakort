package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// A browser's login is a key of its own, not the server's token: a
// cookie on 127.0.0.1 goes to every server on that address, whatever its
// port, so any other local web server the browser visits receives it.
// What it receives now is one browser's login, which Log out other
// devices ends, never the token behind setup, pairing links and the
// tests. Only a hash of each key is kept.
//
// A cookie still holding the token (every browser logged in before this)
// is accepted once and swapped for a login of its own.

const loginPrefix = "s1."

type logins struct {
	mu    sync.Mutex
	file  string // empty: memory only
	byKey map[string]loginInfo
}

type loginInfo struct {
	Created time.Time `json:"created"`
}

func loadLogins(file string) *logins {
	l := &logins{file: file, byKey: map[string]loginInfo{}}
	if file == "" {
		return l
	}
	data, err := os.ReadFile(file)
	if err == nil {
		if err := json.Unmarshal(data, &l.byKey); err != nil {
			log.Printf("logins: %s unreadable, starting empty: %v", file, err)
			l.byKey = map[string]loginInfo{}
		}
	}
	return l
}

func keyHash(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}

// add makes a new login and returns the cookie's value.
func (l *logins) add() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	key := hex.EncodeToString(b)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.byKey[keyHash(key)] = loginInfo{Created: time.Now().UTC()}
	return loginPrefix + key, l.saveLocked()
}

// valid is a cookie value naming a login that has not been ended.
func (l *logins) valid(v string) bool {
	key, ok := strings.CutPrefix(v, loginPrefix)
	if !ok || key == "" {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, ok = l.byKey[keyHash(key)]
	return ok
}

// keepOnly ends every login but the one with this cookie value.
func (l *logins) keepOnly(v string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	kept := map[string]loginInfo{}
	if key, ok := strings.CutPrefix(v, loginPrefix); ok {
		if info, ok := l.byKey[keyHash(key)]; ok {
			kept[keyHash(key)] = info
		}
	}
	l.byKey = kept
	return l.saveLocked()
}

func (l *logins) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.byKey)
}

func (l *logins) saveLocked() error {
	if l.file == "" {
		return nil
	}
	data, err := json.Marshal(l.byKey)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(l.file), 0o700); err != nil {
		return err
	}
	tmp := l.file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, l.file)
}

// logOutOthers ends every login but this browser's (POST, no body).
func (s *Server) logOutOthers(w http.ResponseWriter, r *http.Request) {
	if !readJSON(w, r, &struct{}{}) {
		return
	}
	c, err := r.Cookie(cookieName)
	if err != nil || !s.logins.valid(c.Value) {
		// A browser still on the old cookie: give it a login of its own
		// first, so it is the one kept.
		v, err := s.logins.add()
		if err != nil {
			s.reply(w, http.StatusOK)(nil, err)
			return
		}
		s.writeCookie(w, v)
		c = &http.Cookie{Value: v}
	}
	s.reply(w, http.StatusOK)(struct{}{}, s.logins.keepOnly(c.Value))
}
