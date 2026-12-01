package server

import (
	"crypto/rand"
	"encoding/hex"
	"html"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Pairing: a phone or another computer logs in by scanning a QR code in
// the Other devices panel, with no password to choose or type
// (2026-11-30: a password to invent was the step most likely to lose a new
// user). The code is a link to /pair with a one-time code: opened once,
// within pairTTL, it sets the same long-lived cookie a password login
// sets. Only a logged-in device can mint one, and the link goes over the
// tailnet, which Tailscale encrypts and only the user's own devices
// reach. The password stays for what the QR cannot reach (-expose, a
// device without a camera).
//
//	POST /api/devices/pair {url}  a one-time link at one of this computer's addresses, and its QR code (SVG)
//	GET  /pair?code=              the link: logs this browser in, once

const (
	pairTTL  = 10 * time.Minute
	pairKeep = 16 // live codes kept; the oldest goes first
)

type pairing struct {
	code    string
	expires time.Time
}

type pairCodes struct {
	mu    sync.Mutex
	codes []pairing
}

func (p *pairCodes) mint(now time.Time) pairing {
	var b [16]byte
	rand.Read(b[:])
	c := pairing{code: hex.EncodeToString(b[:]), expires: now.Add(pairTTL)}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.prune(now)
	p.codes = append(p.codes, c)
	if len(p.codes) > pairKeep {
		p.codes = p.codes[len(p.codes)-pairKeep:]
	}
	return c
}

// take spends a code: true once, for a live one.
func (p *pairCodes) take(code string, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.prune(now)
	for i, c := range p.codes {
		if code != "" && c.code == code {
			p.codes = append(p.codes[:i], p.codes[i+1:]...)
			return true
		}
	}
	return false
}

func (p *pairCodes) prune(now time.Time) {
	live := p.codes[:0]
	for _, c := range p.codes {
		if now.Before(c.expires) {
			live = append(live, c)
		}
	}
	p.codes = live
}

func (s *Server) pairStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	known := false
	if s.devices != nil {
		for _, a := range s.devices().Addrs {
			known = known || a.URL == req.URL
		}
	}
	if !known {
		s.reply(w, http.StatusOK)(nil, &httpError{status: 404, msg: "not one of this computer's addresses"})
		return
	}
	c := s.pairs.mint(time.Now())
	link := strings.TrimSuffix(req.URL, "/") + "/pair?code=" + c.code
	svg, err := qrSVG(link)
	if err != nil {
		s.reply(w, http.StatusOK)(nil, err)
		return
	}
	writeJSON(w, struct {
		Link    string `json:"link"`
		QR      string `json:"qr"`
		Expires string `json:"expires"`
	}{link, string(svg), c.expires.UTC().Format(time.RFC3339)})
}

// pair answers the link. It does not redirect: a cookie set on a page the
// camera app opened is SameSite=Strict, and a redirect in that same
// navigation would arrive without it. The page moves on by itself, a
// navigation of its own, which does carry it.
func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !s.pairs.take(r.URL.Query().Get("code"), time.Now()) {
		page := strings.NewReplacer("{{mode}}", "none", "{{note}}", html.EscapeString("This code has expired or was used already. On the computer, open Other devices for a new one.")).Replace(loginHTML)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(page))
		return
	}
	s.setCookie(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(pairedHTML))
}

const pairedHTML = `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Dakort</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;font:15px -apple-system,system-ui,sans-serif;background:#fbfaf7;color:#1c1b19}@media (prefers-color-scheme:dark){body{background:#1c1b19;color:#f2f2ee}}</style></head>
<body><p>Logged in. Opening Dakort…</p><script>location.replace('/')</script><noscript><a href="/">Open Dakort</a></noscript></body></html>`
