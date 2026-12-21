package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
)

// hello proves to dakort setup, open and update that this is the Dakort
// holding their token before they send it: anything could be listening on
// the port, and a token sent to it would be its to use. The answer is the
// HMAC of the caller's nonce under the token, which only a server that
// knows the token can give, and which gives nothing of it away. Open,
// before the login.
func (s *Server) hello(w http.ResponseWriter, r *http.Request) {
	nonce := r.URL.Query().Get("nonce")
	if len(nonce) < 16 || len(nonce) > 128 {
		http.Error(w, "nonce: 16 to 128 characters", http.StatusBadRequest)
		return
	}
	writeJSON(w, struct {
		Proof string `json:"proof"`
	}{HelloProof(s.token, nonce)})
}

// HelloProof is the answer hello gives for a nonce.
func HelloProof(token, nonce string) string {
	m := hmac.New(sha256.New, []byte(token))
	m.Write([]byte("dakort hello " + nonce))
	return hex.EncodeToString(m.Sum(nil))
}
