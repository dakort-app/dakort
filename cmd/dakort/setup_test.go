package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The service's definition names the binary, the port and the data
// folder, and on Windows is a CRLF batch file with the restart loop.
func TestServiceDefinition(t *testing.T) {
	// A space in the install folder, as in most user folders.
	o := setupOpts{port: 3005, home: filepath.Join(t.TempDir(), "madetest home"), data: `C:\x y\data`, name: "DakortTest"}
	svc := newService(o)
	def := ""
	switch s := svc.(type) {
	case interface{ definition() string }:
		def = s.definition()
	default:
		t.Fatalf("no definition on %T", svc)
	}
	for _, want := range []string{svc.exe(), "127.0.0.1:3005", "-idle-compact", "x y"} {
		if !strings.Contains(def, want) {
			t.Errorf("definition lacks %q:\n%s", want, def)
		}
	}
	if runtime.GOOS == "windows" {
		if !strings.Contains(def, "\r\n") || strings.Contains(strings.ReplaceAll(def, "\r\n", ""), "\n") {
			t.Error("the wrapper must be CRLF throughout")
		}
		if !strings.Contains(def, `"75"`) || !strings.Contains(def, svc.staged()) {
			t.Error("the wrapper lacks the restart loop")
		}
	}
	if runtime.GOOS == "linux" {
		// systemd takes a path setting as written: quotes around a folder
		// with a space made the unit fail to load.
		if !strings.Contains(def, "\nWorkingDirectory="+o.home+"\n") {
			t.Errorf("the unit's WorkingDirectory is not the bare path:\n%s", def)
		}
	}
	if svc.unchanged() {
		t.Error("unchanged before anything was written")
	}
	// The PATH line is every shell's own: a definition that differs in it
	// alone is unchanged (a ship from inside a turn runs under Git Bash;
	// the user's terminal is PowerShell).
	var defPath string
	switch runtime.GOOS {
	case "windows":
		defPath = filepath.Join(o.home, "start.cmd")
	default:
		t.Skip("the definition's place on this system needs the user's folders")
	}
	os.MkdirAll(filepath.Dir(defPath), 0o755)
	other := strings.Replace(def, "PATH="+os.Getenv("PATH"), `PATH=C:\elsewhere`, 1)
	if other == def {
		t.Fatal("the definition does not carry the PATH")
	}
	os.WriteFile(defPath, []byte(other), 0o600)
	if !svc.unchanged() {
		t.Error("a definition differing in PATH alone counts as changed")
	}
	os.WriteFile(defPath, []byte(strings.Replace(def, "3005", "3006", 1)), 0o600)
	if svc.unchanged() {
		t.Error("a definition differing in the port counts as unchanged")
	}
}

// The service gets the settings that decide how the CLIs sign in and
// where they keep their state, and none of a parent Claude Code
// session's plumbing. Differences in them alone leave the definition
// unchanged, like the PATH's.
func TestServiceEnv(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "sk-test")
	t.Setenv("CLAUDE_CODE_USE_BEDROCK", "1")
	t.Setenv("AWS_REGION", "us-west-2")
	t.Setenv("CODEX_HOME", "/tmp/codex home")
	t.Setenv("HTTPS_PROXY", "http://proxy:3128")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "abc")
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")
	t.Setenv("DAKORT_ENV_TEST_OTHER", "x")
	t.Setenv("OPENAI_BASE_URL", "line one\nline two")
	env := serviceEnv()
	if !strings.HasPrefix(env[0], "PATH=") {
		t.Errorf("PATH is not first: %v", env)
	}
	has := map[string]bool{}
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		has[name] = true
	}
	for _, want := range []string{"ANTHROPIC_API_KEY", "CLAUDE_CODE_USE_BEDROCK", "AWS_REGION", "CODEX_HOME", "HTTPS_PROXY"} {
		if !has[want] {
			t.Errorf("%s not carried: %v", want, env)
		}
	}
	for _, not := range []string{"CLAUDECODE", "CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_ENTRYPOINT", "DAKORT_ENV_TEST_OTHER", "OPENAI_BASE_URL"} {
		if has[not] {
			t.Errorf("%s carried: %v", not, env)
		}
	}

	o := setupOpts{port: 3005, home: filepath.Join(t.TempDir(), "madetest home"), data: `C:\x y\data`, name: "DakortTest"}
	s, ok := newService(o).(interface{ definition() string })
	if !ok {
		t.Fatal("no definition")
	}
	def := s.definition()
	if !strings.Contains(def, "ANTHROPIC_API_KEY") || !strings.Contains(def, "us-west-2") {
		t.Errorf("the definition lacks the copied settings:\n%s", def)
	}
	t.Setenv("ANTHROPIC_API_KEY", "sk-other")
	t.Setenv("AWS_PROFILE", "work")
	t.Setenv("PATH", "/elsewhere")
	if !sameDefinition(def, s.definition()) {
		t.Error("a definition differing in its environment alone counts as changed")
	}
	if sameDefinition(def, strings.Replace(s.definition(), "3005", "3006", 1)) {
		t.Error("a definition differing in the port counts as unchanged")
	}
	if runtime.GOOS == "darwin" { // launchd must still read it
		p := filepath.Join(t.TempDir(), "x.plist")
		os.WriteFile(p, []byte(def), 0o600)
		if out, err := exec.Command("/usr/bin/plutil", "-lint", p).CombinedOutput(); err != nil {
			t.Errorf("plutil: %v: %s", err, out)
		}
	}
}

// Each format's environment comes out whole, and only it.
func TestStripEnv(t *testing.T) {
	plist := "<dict>\n\t<key>EnvironmentVariables</key>\n\t<dict>\n\t\t<key>PATH</key>\n\t\t<string>/a</string>\n\t</dict>\n\t<key>RunAtLoad</key>\n</dict>"
	if got := stripEnv(plist); got != "<dict>\n\t<key>RunAtLoad</key>\n</dict>" {
		t.Errorf("plist: %q", got)
	}
	unit := "[Service]\nExecStart=x\nEnvironment=PATH=/a\nEnvironment=\"K=a b\"\nRestart=always"
	if got := stripEnv(unit); got != "[Service]\nExecStart=x\nRestart=always" {
		t.Errorf("unit: %q", got)
	}
	wrapper := "@echo off\r\nset \"PATH=C:\\a\"\r\nset \"K=v\"\r\n:run\r\nset code=%errorlevel%\r\nset fresh="
	if got := stripEnv(wrapper); got != "@echo off\n:run\nset code=%errorlevel%\nset fresh=" {
		t.Errorf("wrapper: %q", got)
	}
}

// exposedHosts: a named address is itself; every interface becomes this
// machine's own IPv4 addresses, each with the port.
func TestExposedHosts(t *testing.T) {
	if got := exposedHosts("192.168.1.20:3002"); len(got) != 1 || got[0] != "192.168.1.20:3002" {
		t.Errorf("named: %v", got)
	}
	for _, all := range []string{":3002", "0.0.0.0:3002"} {
		for _, h := range exposedHosts(all) {
			host, port, err := net.SplitHostPort(h)
			if err != nil || port != "3002" || net.ParseIP(host) == nil || net.ParseIP(host).IsLoopback() || net.ParseIP(host).IsUnspecified() {
				t.Errorf("%s gave %q", all, h)
			}
		}
	}
}
