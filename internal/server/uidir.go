package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"
)

// A UI folder: the server serves the web UI from a folder on disk instead
// of the copy built into it, so a change to the UI alone goes live without
// a restart, and a restart ends every turn in progress (2026-12-02).
// The folder is read again whenever its index.html changes, and every page
// is told, so open tabs, the phone's included, reload once hidden.
//
// A deploy writes the new build to a folder of its own and then points the
// UI folder (a symlink) at it in one rename, so the server never reads half
// of one build and half of the next. A file an older build had and the new
// one dropped stays served, for a page still open on the older build.

const uiDirEvery = 2 * time.Second

func (s *Server) watchUI(dir string) {
	seen, files := "", map[string]*uiFile{}
	load := func() {
		mark := uiMark(dir)
		if mark == "" || mark == seen {
			return
		}
		next := loadUI(os.DirFS(dir))
		if uiMark(dir) != mark { // swapped while read: the next tick reads it whole
			return
		}
		merged := make(map[string]*uiFile, len(files)+len(next))
		for p, f := range files {
			merged[p] = f
		}
		for p, f := range next {
			merged[p] = f
		}
		files = merged
		s.ui.files.Store(&merged)
		if seen != "" {
			log.Printf("the UI in %s changed, pages reload", dir)
		}
		seen = mark
		s.hub.publish(Ev{Type: "ui", UI: mark})
	}
	load()
	if seen == "" {
		log.Printf("no UI in %s, serving the built-in one until it appears", dir)
		ui, _ := fs.Sub(uiFiles, "ui")
		builtin := loadUI(ui)
		s.ui.files.Store(&builtin)
	}
	s.done.Add(1)
	go func() {
		defer s.done.Done()
		tick := time.NewTicker(uiDirEvery)
		defer tick.Stop()
		for {
			select {
			case <-s.stop:
				return
			case <-tick.C:
				load()
			}
		}
	}()
}

// uiMark fingerprints the folder: where its link points and every file's
// name, size and time. The build names its files without hashes (app.js
// in every build), so index.html alone does not change; a deploy, which
// writes a new folder, always changes this. Empty when there is no UI.
func uiMark(dir string) string {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return ""
	}
	if _, err := os.Stat(filepath.Join(real, "index.html")); err != nil {
		return ""
	}
	h := sha256.New()
	fmt.Fprintln(h, real)
	filepath.WalkDir(real, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if i, err := d.Info(); err == nil {
			fmt.Fprintln(h, p, i.Size(), i.ModTime().UnixNano())
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil)[:6])
}
