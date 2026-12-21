package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/dakort-app/dakort/internal/index"
	"github.com/dakort-app/dakort/internal/server"
	"github.com/dakort-app/dakort/internal/transcript"
)

// The token goes only to the Dakort that holds it: not to one holding
// another token, nor to another program on the port.
func TestIsDakort(t *testing.T) {
	root := t.TempDir()
	const token = "madetest-hello-token-0123456789abcdef"
	s := server.New(server.Config{Token: token, Assets: transcript.Dir(filepath.Join(root, "assets")),
		Index: &index.Index{Root: filepath.Join(root, "projects"), Registry: filepath.Join(root, "sessions")}})
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	t.Cleanup(s.Close)
	if !isDakort(srv.URL, token) {
		t.Error("the server holding the token was not recognised")
	}
	if isDakort(srv.URL, token+"x") {
		t.Error("a server with another token was taken for ours")
	}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"proof":"00"}`))
	}))
	t.Cleanup(other.Close)
	if isDakort(other.URL, token) {
		t.Error("another program was taken for Dakort")
	}
}
