package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dakort-app/dakort/internal/index"
	"github.com/dakort-app/dakort/internal/server"
	"github.com/dakort-app/dakort/internal/transcript"
)

// A fake speech-to-text service stands in for Groq or OpenAI: it checks
// the key and the upload, and answers with a fixed text.
func TestDictation(t *testing.T) {
	var gotAuth, gotModel, gotName string
	var gotAudio []byte
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/html/audio/transcriptions" {
			gotAuth = r.Header.Get("Authorization")
			w.Write([]byte("<html>a login page</html>"))
			return
		}
		if r.URL.Path != "/v1/audio/transcriptions" {
			http.NotFound(w, r)
			return
		}
		gotAuth = r.Header.Get("Authorization")
		if gotAuth != "Bearer sk-good" {
			w.WriteHeader(401)
			w.Write([]byte(`{"error":{"message":"bad key"}}`))
			return
		}
		f, h, err := r.FormFile("file")
		if err != nil {
			t.Error("no file in the upload:", err)
			return
		}
		gotAudio, _ = io.ReadAll(f)
		gotName, gotModel = h.Filename, r.FormValue("model")
		w.Write([]byte(`{"text":" refactor FolderBar.tsx "}`))
	}))
	t.Cleanup(fake.Close)

	root := t.TempDir()
	file := filepath.Join(root, "cfg", "dictation.json")
	s := server.New(server.Config{Token: token, Dictation: file, Assets: transcript.Dir(filepath.Join(root, "assets")),
		Index: &index.Index{Root: filepath.Join(root, "projects"), Registry: filepath.Join(root, "sessions")}})
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	t.Cleanup(s.Close)
	u := srv.URL

	state := func() map[string]any {
		_, body := fetch(t, u+"/api/dictation", token)
		var m map[string]any
		json.Unmarshal(body, &m)
		return m
	}
	if m := state(); m["service"] != "groq" || m["keySet"] != false || m["local"] != true {
		t.Fatalf("default state: %v", m)
	}

	// Through Serve (another device) the settings cannot be changed.
	data, _ := json.Marshal(map[string]any{"service": "custom", "url": fake.URL + "/v1", "key": "sk-good"})
	req, _ := http.NewRequest("POST", u+"/api/dictation", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "100.101.102.103")
	req.AddCookie(&http.Cookie{Name: "dakort_token", Value: token})
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != 403 {
		t.Fatalf("set from another device: %v %v", resp.StatusCode, err)
	}

	dictate := func() (int, string) {
		req, _ := http.NewRequest("POST", u+"/api/dictate", strings.NewReader("RIFFfakeaudio"))
		req.Header.Set("Content-Type", "audio/webm;codecs=opus")
		req.AddCookie(&http.Cookie{Name: "dakort_token", Value: token})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if code, body := dictate(); code != 409 {
		t.Errorf("without a key: %d %s", code, body)
	}

	// A wrong key: the service's refusal comes back in words.
	if code, body := post(t, u+"/api/dictation", map[string]any{"service": "custom", "url": fake.URL + "/v1/", "model": "whisper-x", "key": "sk-bad"}); code != 200 {
		t.Fatalf("set: %d %s", code, body)
	}
	if code, body := dictate(); code != 502 || !strings.Contains(body, "refused the key") {
		t.Errorf("wrong key: %d %s", code, body)
	}

	// The right key: the text comes back trimmed, and the key never does.
	if code, body := post(t, u+"/api/dictation", map[string]any{"service": "custom", "url": fake.URL + "/v1", "model": "whisper-x", "key": "sk-good"}); code != 200 || strings.Contains(string(body), "sk-good") {
		t.Fatalf("set: %d %s", code, body)
	}
	code, body := dictate()
	if code != 200 || !strings.Contains(body, `"text":"refactor FolderBar.tsx"`) {
		t.Errorf("dictate: %d %s", code, body)
	}
	if gotModel != "whisper-x" || gotName != "speech.webm" || string(gotAudio) != "RIFFfakeaudio" {
		t.Errorf("the service got model %q, file %q, audio %q", gotModel, gotName, gotAudio)
	}
	if m := state(); m["keySet"] != true || m["url"] != fake.URL+"/v1" {
		t.Errorf("state after set: %v", m)
	}

	// Saved for the next start.
	if fi, err := os.Stat(file); err != nil || fi.Size() == 0 {
		t.Errorf("settings file: %v", err)
	}
	s2 := server.New(server.Config{Token: token, Dictation: file, Assets: transcript.Dir(filepath.Join(root, "assets2")),
		Index: &index.Index{Root: filepath.Join(root, "projects"), Registry: filepath.Join(root, "sessions")}})
	srv2 := httptest.NewServer(s2.Handler())
	t.Cleanup(srv2.Close)
	t.Cleanup(s2.Close)
	if _, b := fetch(t, srv2.URL+"/api/dictation", token); !strings.Contains(string(b), `"keySet":true`) {
		t.Errorf("after a restart: %s", b)
	}

	// Another address keeps nobody's key, and a reply that is not a
	// transcript is said, not taken for silence.
	if code, body := post(t, u+"/api/dictation", map[string]any{"service": "custom", "url": fake.URL + "/html", "model": "whisper-x"}); code != 200 || strings.Contains(string(body), `"keySet":true`) {
		t.Errorf("a new address kept the key: %d %s", code, body)
	}
	if code, body := dictate(); code != 502 || !strings.Contains(body, "not a transcript") {
		t.Errorf("an HTML reply: %d %s", code, body)
	}
	if gotAuth != "" {
		t.Errorf("the old key went to the new address: %q", gotAuth)
	}

	// Switching to a preset fills in its address and drops the old key.
	if code, body := post(t, u+"/api/dictation", map[string]any{"service": "openai"}); code != 200 {
		t.Fatalf("set preset: %d %s", code, body)
	}
	if m := state(); m["url"] != "https://api.openai.com/v1" || m["model"] != "gpt-transcribe" || m["keySet"] != false {
		t.Errorf("preset: %v", m)
	}
	if code, _ := post(t, u+"/api/dictation", map[string]any{"service": "custom", "url": "file:///etc"}); code != 400 {
		t.Errorf("a non-http address: %d", code)
	}
}
