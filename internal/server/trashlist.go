package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/dakort-app/dakort/internal/transcript"
)

// The Trash panel's list: everything in the app's trash, newest first, so
// what went is found again after its Undo has gone (10 s). Each kind is put
// back by its own endpoint, which checks it again:
//
//	session   POST /api/trash/{name}/restore
//	file      POST /api/files/restore {trash}   (a file or a whole folder)
//	changes   POST /api/git/restore {trash}     (what a discard took)
//
//	GET /api/trash   [{name, kind, title, root, paths, deleted, expires}]

type trashEntry struct {
	Name     string    `json:"name"`
	Kind     string    `json:"kind"` // session, file, folder or changes
	Title    string    `json:"title,omitempty"`
	Provider string    `json:"provider,omitempty"` // a session's: claude or codex
	Root     string    `json:"root,omitempty"`     // the project, for a file, folder or changes
	Paths    []string  `json:"paths,omitempty"`    // inside root, with forward slashes
	Deleted  time.Time `json:"deleted"`
	Expires  time.Time `json:"expires"`
}

func (s *Server) listTrash(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, readTrash(s.trash))
}

// readTrash reads each entry's meta.json; an entry it cannot read is left
// out (emptyTrash still removes it in time).
func readTrash(trash string) []trashEntry {
	out := []trashEntry{}
	if trash == "" {
		return out
	}
	ents, err := os.ReadDir(trash)
	if err != nil {
		return out
	}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		dir := filepath.Join(trash, name)
		data, err := os.ReadFile(filepath.Join(dir, "meta.json"))
		if err != nil {
			continue
		}
		var t trashEntry
		switch {
		case trashName.MatchString(name):
			var m trashMeta
			if json.Unmarshal(data, &m) != nil {
				continue
			}
			t = trashEntry{Kind: "session", Title: m.Title, Provider: "claude", Deleted: m.Deleted}
			if id, ok := transcript.IsRollout(filepath.Base(m.Path)); ok && id == m.ID {
				t.Provider = "codex"
			}
		case fileTrashName.MatchString(name):
			var m fileTrashMeta
			if json.Unmarshal(data, &m) != nil {
				continue
			}
			t = trashEntry{Kind: "file", Root: m.Root, Paths: []string{m.Path}, Deleted: m.Deleted}
			if fi, err := os.Lstat(filepath.Join(dir, trashedFile)); err == nil && fi.IsDir() {
				t.Kind = "folder"
			}
		case gitTrashName.MatchString(name):
			var m gitTrashMeta
			if json.Unmarshal(data, &m) != nil || len(m.Items) == 0 {
				continue
			}
			t = trashEntry{Kind: "changes", Root: m.Root, Deleted: m.Deleted}
			for _, it := range m.Items {
				t.Paths = append(t.Paths, it.Path)
			}
		default:
			continue
		}
		t.Name = name
		t.Expires = t.Deleted.Add(trashKeep)
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Deleted.After(out[j].Deleted) })
	return out
}
