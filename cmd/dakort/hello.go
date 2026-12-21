package main

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/dakort-app/dakort/internal/server"
)

// isDakort is base answering as the Dakort that holds token, asked before
// the token goes to it (server/hello.go): another program on the port
// would otherwise receive it with the first request.
func isDakort(base, token string) bool {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return false
	}
	nonce := hex.EncodeToString(b)
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get(base + "/api/hello?nonce=" + nonce)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		var r struct{ Proof string }
		return decodeJSON(resp.Body, &r) == nil && r.Proof == server.HelloProof(token, nonce)
	}
	// A Dakort from before hello (v0.2.7 and older) has no such page: its
	// login page then, for the one update that replaces it.
	if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusUnauthorized {
		return false
	}
	page, err := c.Get(base + "/login")
	if err != nil {
		return false
	}
	defer page.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(page.Body, 64<<10))
	return strings.Contains(string(body), `<meta name="apple-mobile-web-app-title" content="Dakort">`)
}
