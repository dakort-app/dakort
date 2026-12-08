package server

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// What the file tree's menu does besides delete (filetrash.go): rename or
// move a file or folder inside its project, make a new empty file or
// folder, and show one in the computer's file manager. Every path goes
// through os.Root, so nothing leads out of the project, and nothing
// inside .git is touched.
//
//	POST /api/files/rename?root=R&path=P   {to}: P becomes `to` (both inside R); answers {path}
//	POST /api/files/create?root=R&path=P   {dir}: a new empty file, or folder; answers {path}
//	POST /api/files/reveal?root=R&path=P   {}: select P in Finder (Explorer, the file manager); local requests only

func (s *Server) renameFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To string `json:"to"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	fail := s.reply(w, http.StatusOK)
	_, from, rt, err := s.fileOp(r, false)
	if err != nil {
		fail(nil, err)
		return
	}
	defer rt.Close()
	to, err := relPath(req.To)
	if err == nil && (to == "." || insideGit(to)) {
		err = badPath("not a name it can take")
	}
	if err != nil {
		fail(nil, err)
		return
	}
	src, err := rt.Lstat(from)
	if err != nil {
		fail(nil, gone(err))
		return
	}
	// A name already taken is refused, except by the same file: a change
	// of case only, on a disk that ignores case.
	if dst, err := rt.Lstat(to); err == nil && !os.SameFile(src, dst) {
		fail(nil, &httpError{status: 409, msg: filepath.Base(to) + " is already there"})
		return
	}
	if _, err := rt.Stat(filepath.Dir(to)); err != nil {
		fail(nil, badPath("its folder is not there"))
		return
	}
	if err := rt.Rename(from, to); err != nil {
		fail(nil, &httpError{status: 409, msg: "could not rename it (is it open in another program?)"})
		return
	}
	writeJSON(w, map[string]string{"path": filepath.ToSlash(to)})
}

func (s *Server) createFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir bool `json:"dir"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	fail := s.reply(w, http.StatusOK)
	_, p, rt, err := s.fileOp(r, false)
	if err != nil {
		fail(nil, err)
		return
	}
	defer rt.Close()
	if _, err := rt.Lstat(p); err == nil {
		fail(nil, &httpError{status: 409, msg: filepath.Base(p) + " is already there"})
		return
	}
	if _, err := rt.Stat(filepath.Dir(p)); err != nil {
		fail(nil, badPath("its folder is not there"))
		return
	}
	if req.Dir {
		err = rt.Mkdir(p, 0o755)
	} else {
		var f *os.File
		if f, err = rt.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644); err == nil {
			err = f.Close()
		}
	}
	if err != nil {
		fail(nil, &httpError{status: 409, msg: "could not make it"})
		return
	}
	writeJSON(w, map[string]string{"path": filepath.ToSlash(p)})
}

func (s *Server) revealFile(w http.ResponseWriter, r *http.Request) {
	if !readJSON(w, r, &struct{}{}) {
		return
	}
	fail := s.reply(w, http.StatusOK)
	if !onThisMachine(r) {
		fail(nil, forbidden("only from a browser on the computer Dakort runs on"))
		return
	}
	root, p, rt, err := s.fileOp(r, true)
	if err != nil {
		fail(nil, err)
		return
	}
	defer rt.Close()
	if _, err := rt.Lstat(p); err != nil {
		fail(nil, gone(err))
		return
	}
	if err := reveal(filepath.Join(root, p)); err != nil {
		fail(nil, &httpError{status: 500, msg: "opening the file manager: " + err.Error()})
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// fileOp checks root and path for the operations above and opens the
// root. The project folder itself is allowed only where asked (reveal).
func (s *Server) fileOp(r *http.Request, rootOK bool) (string, string, *os.Root, error) {
	q := r.URL.Query()
	root, err := s.fileRoot(q.Get("root"))
	if err != nil {
		return "", "", nil, err
	}
	p, err := relPath(q.Get("path"))
	if err != nil {
		return "", "", nil, err
	}
	if p == "." && !rootOK {
		return "", "", nil, badPath("not the project folder itself")
	}
	if insideGit(p) {
		return "", "", nil, forbidden("nothing inside .git is changed here")
	}
	rt, err := os.OpenRoot(root)
	if err != nil {
		return "", "", nil, &httpError{status: 404, msg: "folder not found"}
	}
	return root, p, rt, nil
}

func gone(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return &httpError{status: 404, msg: "it is gone"}
	}
	return badPath("cannot reach that file")
}

// reveal shows path selected in the file manager, as Finder's "Show in
// Finder" does.
func reveal(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-R", path)
	case "windows":
		cmd = exec.Command("explorer.exe", "/select,", path)
	default:
		cmd = exec.Command("xdg-open", filepath.Dir(path))
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
