package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The way back to the page without knowing its address (a friend could
// not remember http://127.0.0.1:3002): setup puts a "Dakort" entry where
// the system lists its programs (the Start menu, ~/Applications, the
// desktop's app list; shortcut_*.go), and `dakort open` opens the page,
// signed in.

// shortcutMark says the entry was made once, so an update made after it
// does not bring back an entry the user deleted.
const shortcutMark = "shortcut-added"

func openMain(args []string) {
	fs := flag.NewFlagSet("dakort open", flag.ExitOnError)
	port := fs.Int("port", 3002, "the port the service listens on")
	data := fs.String("data", "", "the server's data folder (default: the user's config folder)")
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), "usage: dakort open [flags]\n\nOpens Dakort in the browser, signed in.\n\n")
		fs.PrintDefaults()
	}
	fs.Parse(args)
	base := fmt.Sprintf("http://127.0.0.1:%d", *port)
	if !answering(base) {
		fmt.Printf("Dakort is not answering on %s; run dakort setup\n", base)
		os.Exit(1)
	}
	// The token link signs in a browser that has no cookie yet; without
	// the token the page asks for the password.
	url := base + "/"
	if t := readToken(*data); t != "" {
		if !isDakort(base, t) {
			fmt.Printf("Something other than Dakort is answering on %s, so the login is not sent to it.\nStop that program, or run Dakort on another port (dakort setup -port).\n", base)
			os.Exit(1)
		}
		url = base + "/login?token=" + t
	}
	openBrowser(url)
}

// readToken is the server's token, or "" when there is none to read
// (never made here: that is the server's and setup's job).
func readToken(data string) string {
	cfg := data
	if cfg == "" {
		root, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		cfg = filepath.Join(root, "dakort")
	}
	b, err := os.ReadFile(filepath.Join(cfg, "token"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// addShortcut writes the entry, again on every setup, so a new port or
// install folder is followed. Only for the default service: a test's or
// a second install's would replace the user's.
func addShortcut(o setupOpts, svc service) {
	if o.name != defaultServiceName {
		return
	}
	// Said when the entry is new, not by the mark: on a first install the
	// service has made both by the time setup gets here.
	p, _ := shortcutPath()
	fresh := !exists(p)
	if err := writeShortcut(o, svc); err != nil {
		fmt.Println("could not add the Dakort shortcut:", err)
		return
	}
	if fresh {
		fmt.Printf("Added %s: open Dakort from there.\n", shortcutPlace)
	}
	os.WriteFile(filepath.Join(o.home, shortcutMark), nil, 0o600)
}

// serviceShortcut is the service's part, at start: the entry for an
// install made before there was one, which updates itself and so never
// runs setup again. Once only (the mark), and in the log. Only the copy
// in the default install folder: a server knows no service name, and a
// test's service (setup_windows_test.go) runs with -service too.
func serviceShortcut(addr, data string) {
	home, err := installDir()
	if err != nil || exists(filepath.Join(home, shortcutMark)) {
		return
	}
	o := setupOpts{home: home, data: data, name: defaultServiceName}
	svc := newService(o)
	if self, err := os.Executable(); err != nil || !sameFile(self, svc.exe()) {
		return
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return
	}
	if o.port, err = strconv.Atoi(port); err != nil {
		return
	}
	if err := writeShortcut(o, svc); err != nil {
		log.Printf("could not add the Dakort shortcut: %v", err)
		return
	}
	log.Printf("added %s", shortcutPlace)
	os.WriteFile(filepath.Join(home, shortcutMark), nil, 0o600)
}

func dropShortcut(o setupOpts) {
	if o.name != defaultServiceName {
		return
	}
	if err := removeShortcut(o); err != nil && !os.IsNotExist(err) {
		fmt.Println("could not remove the Dakort shortcut:", err)
	}
	os.Remove(filepath.Join(o.home, shortcutMark))
}

// openArgs is the command line after the binary that opens this
// service's page.
func (o setupOpts) openArgs() []string {
	args := []string{"open", "-port", fmt.Sprint(o.port)}
	if o.data != "" {
		args = append(args, "-data", o.data)
	}
	return args
}

// icoFromPNG wraps a square PNG in an .ico (Windows reads PNG inside one
// since Vista); size is its width, under 256.
func icoFromPNG(png []byte, size int) []byte {
	b := make([]byte, 22, 22+len(png))
	binary.LittleEndian.PutUint16(b[2:], 1) // an icon
	binary.LittleEndian.PutUint16(b[4:], 1) // one image
	b[6], b[7] = byte(size), byte(size)
	binary.LittleEndian.PutUint16(b[10:], 1)  // planes
	binary.LittleEndian.PutUint16(b[12:], 32) // bits per pixel
	binary.LittleEndian.PutUint32(b[14:], uint32(len(png)))
	binary.LittleEndian.PutUint32(b[18:], 22)
	return append(b, png...)
}
