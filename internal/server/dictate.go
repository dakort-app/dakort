package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Dictation: the composer's mic records in the browser, posts the audio
// here, and the server sends it on to a speech-to-text service with the
// person's own key, in the OpenAI-compatible request that Groq, OpenAI and
// local Whisper servers all accept. The key stays on this computer: the
// page only learns whether one is set. The settings are changed only from
// a browser on this computer, as the password is chosen.
//
//	GET  /api/dictation   {service, url, model, keySet, local}
//	POST /api/dictation   {service, url, model, key?, clearKey?}; this computer only
//	POST /api/dictate     body: the recording (audio/*); {text}

// A preset fills in the address and model; "custom" takes them as given.
type dictPreset struct{ URL, Model string }

var dictPresets = map[string]dictPreset{
	"groq":   {"https://api.groq.com/openai/v1", "whisper-large-v3-turbo"},
	"openai": {"https://api.openai.com/v1", "gpt-transcribe"},
}

const (
	maxRecording = 25 << 20 // the services' own cap per file
	dictateWait  = 90 * time.Second
)

type dictConf struct {
	Service string `json:"service"`
	URL     string `json:"url"`
	Model   string `json:"model"`
	Key     string `json:"key,omitempty"`
}

type dictStore struct {
	file string // memory only when empty
	mu   sync.Mutex
	c    dictConf
}

func loadDictation(file string) *dictStore {
	d := &dictStore{file: file, c: dictConf{Service: "groq", URL: dictPresets["groq"].URL, Model: dictPresets["groq"].Model}}
	if file == "" {
		return d
	}
	if data, err := os.ReadFile(file); err == nil {
		var c dictConf
		if json.Unmarshal(data, &c) == nil && c.URL != "" {
			d.c = c
		}
	}
	return d
}

func (d *dictStore) get() dictConf {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.c
}

func (d *dictStore) set(c dictConf) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.file != "" {
		data, _ := json.Marshal(c)
		if err := os.MkdirAll(filepath.Dir(d.file), 0o700); err != nil {
			return err
		}
		tmp := d.file + ".tmp"
		if err := os.WriteFile(tmp, data, 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmp, d.file); err != nil {
			return err
		}
	}
	d.c = c
	return nil
}

func (s *Server) dictationState(w http.ResponseWriter, r *http.Request) {
	c := s.dict.get()
	writeJSON(w, map[string]any{"service": c.Service, "url": c.URL, "model": c.Model, "keySet": c.Key != "", "local": onThisMachine(r)})
}

func (s *Server) dictationSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		dictConf
		ClearKey bool `json:"clearKey"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	fail := s.reply(w, http.StatusOK)
	if !onThisMachine(r) {
		fail(nil, forbidden("dictation is set up on the computer Dakort runs on"))
		return
	}
	c := s.dict.get()
	oldService, oldURL := c.Service, c.URL
	if p, ok := dictPresets[req.Service]; ok {
		c.URL, c.Model = p.URL, p.Model
		if req.Model != "" {
			c.Model = strings.TrimSpace(req.Model)
		}
	} else if req.Service == "custom" {
		u, err := url.Parse(strings.TrimSpace(req.URL))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			fail(nil, badPath("the address should start with http:// or https://"))
			return
		}
		c.URL, c.Model = strings.TrimRight(u.String(), "/"), strings.TrimSpace(req.Model)
	} else {
		fail(nil, badPath("unknown service"))
		return
	}
	if req.Service != oldService || c.URL != oldURL {
		c.Key = "" // a key belongs to its service: never sent to another address
	}
	c.Service = req.Service
	if k := strings.TrimSpace(req.Key); k != "" {
		c.Key = k
	}
	if req.ClearKey {
		c.Key = ""
	}
	if err := s.dict.set(c); err != nil {
		fail(nil, err)
		return
	}
	s.dictationState(w, r)
}

// dictate sends a recording to the service and answers with its text.
func (s *Server) dictate(w http.ResponseWriter, r *http.Request) {
	fail := s.reply(w, http.StatusOK)
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if !strings.HasPrefix(mt, "audio/") {
		http.Error(w, "send audio/*", http.StatusUnsupportedMediaType)
		return
	}
	c := s.dict.get()
	if c.Key == "" && c.Service != "custom" {
		fail(nil, &httpError{status: 409, msg: "no dictation key is set; add one in Settings"})
		return
	}
	audio, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRecording))
	if err != nil {
		fail(nil, &httpError{status: 413, msg: "the recording is too long; keep it under a few minutes"})
		return
	}
	text, err := transcribe(r.Context(), c, audio, audioExt(mt))
	if err != nil {
		fail(nil, err)
		return
	}
	writeJSON(w, map[string]string{"text": text})
}

// audioExt names the file by its type: the services tell the format by
// the name's extension.
func audioExt(mt string) string {
	switch mt {
	case "audio/webm":
		return "webm"
	case "audio/ogg":
		return "ogg"
	case "audio/mp4", "audio/aac", "audio/x-m4a":
		return "m4a"
	case "audio/mpeg":
		return "mp3"
	case "audio/wav", "audio/x-wav":
		return "wav"
	}
	return "webm"
}

func transcribe(ctx context.Context, c dictConf, audio []byte, ext string) (string, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "speech."+ext)
	fw.Write(audio)
	if c.Model != "" {
		mw.WriteField("model", c.Model)
	}
	mw.WriteField("response_format", "json")
	mw.Close()

	ctx, cancel := context.WithTimeout(ctx, dictateWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/audio/transcriptions", &body)
	if err != nil {
		return "", &httpError{status: 400, msg: "the dictation address is not usable: " + err.Error()}
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", &httpError{status: 502, msg: "the dictation service cannot be reached: " + err.Error()}
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		Text  *string `json:"text"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	parsed := json.Unmarshal(data, &out) == nil
	switch {
	case resp.StatusCode == 401 || resp.StatusCode == 403:
		return "", &httpError{status: 502, msg: "the dictation service refused the key; check it in Settings"}
	case resp.StatusCode == 429:
		return "", &httpError{status: 429, msg: "the dictation service's limit is reached; try again in a minute"}
	case resp.StatusCode != http.StatusOK:
		msg := out.Error.Message
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return "", &httpError{status: 502, msg: "the dictation service said: " + msg}
	case !parsed || out.Text == nil:
		return "", &httpError{status: 502, msg: "the dictation service sent a reply that is not a transcript; check the address in Settings"}
	}
	return strings.TrimSpace(*out.Text), nil
}
