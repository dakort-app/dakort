package server

import (
	"context"
	"os/exec"
	"testing"
)

// Codex with an empty home is not signed in; the real one says yes or no.
func TestRealCodexSignedIn(t *testing.T) {
	if testing.Short() {
		t.Skip("real CLI test")
	}
	bin, err := exec.LookPath("codex")
	if err != nil {
		t.Skip(err)
	}
	t.Setenv("CODEX_HOME", t.TempDir())
	if got := signedIn(context.Background(), "codex", bin); got == nil || *got {
		t.Errorf("codex with an empty CODEX_HOME: signed in = %v, want false", got)
	}
}
