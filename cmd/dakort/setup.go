package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/dakort-app/dakort/internal/claude"
	"github.com/dakort-app/dakort/internal/cliver"
	"github.com/dakort-app/dakort/internal/codex"
	"github.com/dakort-app/dakort/internal/server"
)

// dakort setup installs the server as a background service under the
// user's own account, from login (a scheduled task on Windows, a launchd
// agent on macOS, a systemd user unit on Linux), then says how to
// reach it: the login link on this machine, which it opens, and which
// CLIs and whether Tailscale it found. The service runs a copy
// of this binary from the install folder (bin/dakort), so a package
// manager's update never writes over the running program.
//
// Run again after an update: the new binary is staged beside the running
// one and the server restarts with it once no turn runs (POST
// /api/restart; the Windows wrapper and the Unix self-swap at start do the
// swap). Nothing is cut off. A first install, or a change to the
// service's own definition, needs the service stopped and registered
// again, which waits for no turn to be running (or -force).
//
// No password here: the page's Other devices panel asks for one, on this
// machine, the first time it is opened, and shows the phone's address and
// a QR code from then on (internal/server/devices.go).
type setupOpts struct {
	port       int
	force      bool
	atBoot     bool // Windows: run at boot, in session 0, instead of from login
	noBrowser  bool
	https      bool
	httpsPort  int
	uninstall  bool
	autoUpdate bool   // the service installs newer releases by itself (the default)
	skipCLIs   bool   // leave Claude and Codex as they are (clisetup.go)
	install    string // the answer to "install which?" ahead: claude, codex, both, none
	home       string // the install folder: bin, logs, the service's files
	data       string // the server's -data, when not the user's config folder
	name       string // the task, agent or unit name

	// The elevated child on Windows: the cold path alone, its output to a
	// file the parent prints.
	step bool
	out  string
}

// serviceLogRoll is the size at which the service's log is rolled over
// (the Windows wrapper and -log do it).
const serviceLogRoll = 5_000_000

func setupMain(args []string) {
	fs := flag.NewFlagSet("dakort setup", flag.ExitOnError)
	var o setupOpts
	fs.IntVar(&o.port, "port", 3002, "the port, on this machine and on the tailnet")
	fs.BoolVar(&o.force, "force", false, "stop the service even while turns are running")
	fs.BoolVar(&o.atBoot, "at-boot", false, "Windows: run at boot, before anyone logs in (administrator rights once; Codex's shell commands fail there, its sandbox needs a signed-in desktop)")
	fs.BoolVar(&o.noBrowser, "no-browser", false, "do not open the browser once the service is up")
	fs.BoolVar(&o.https, "https", false, "also put it behind Tailscale Serve, for HTTPS on the tailnet (needs HTTPS certificates enabled for the tailnet)")
	fs.IntVar(&o.httpsPort, "https-port", 443, "the HTTPS port for -https")
	fs.BoolVar(&o.uninstall, "uninstall", false, "stop and remove the service; the files, token and sessions stay")
	fs.BoolVar(&o.autoUpdate, "auto-update", true, "the service installs newer releases by itself, once nothing runs; -auto-update=false leaves that to you (dakort update)")
	fs.StringVar(&o.install, "install", "", "when neither Claude Code nor Codex is here, install claude, codex, both or none without asking")
	fs.BoolVar(&o.skipCLIs, "skip-clis", false, "do not install or update Claude and Codex (setup otherwise offers to install one when neither is here, and updates one older than Dakort needs)")
	fs.StringVar(&o.home, "home", "", "the install folder (default: the user's app folder)")
	fs.StringVar(&o.data, "data", "", "the server's data folder (default: the user's config folder)")
	fs.StringVar(&o.name, "name", "", "the service's name (default: "+defaultServiceName+")")
	fs.BoolVar(&o.step, "install-step", false, "internal: the elevated install step")
	fs.StringVar(&o.out, "out", "", "internal: write the output here")
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), "usage: dakort setup [flags]\n\nInstalls Dakort as a background service that runs from login and shows how to reach it.\nRun it again after an update: the server restarts with the new build once no turn runs.\n\n")
		fs.PrintDefaults()
	}
	fs.Parse(args)
	if o.out != "" {
		f, err := os.OpenFile(o.out, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		os.Stdout, os.Stderr = f, f
		log.SetOutput(f)
	}
	if err := setup(o); err != nil {
		fmt.Println("setup failed:", err)
		os.Exit(1)
	}
}

func setup(o setupOpts) (err error) {
	consoleReady()
	if o.home == "" {
		d, err := installDir()
		if err != nil {
			return err
		}
		o.home = d
	}
	if o.name == "" {
		o.name = defaultServiceName
	}
	svc := newService(o)
	if o.uninstall {
		if err := svc.remove(); err != nil {
			return err
		}
		dropShortcut(o)
		fmt.Printf("%s removed; the files under %s, the token and the sessions stay\n", o.name, o.home)
		return nil
	}
	if o.step {
		return svc.install()
	}

	if !o.skipCLIs {
		e := realCLIEnv()
		choose, err := parseInstall(o.install)
		if err != nil {
			return err
		}
		e.choose = choose
		prepareCLIs(e) // before the service, which takes this PATH
	}

	for _, d := range []string{svc.bin(), svc.logs()} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	cfg := o.data
	if cfg == "" {
		root, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		cfg = moved(root, "dakort")
	}
	token, err := server.LoadToken(filepath.Join(cfg, "token"))
	if err != nil {
		return err
	}

	// Stage a copy of this binary, unless this is the installed one.
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	staged := false
	if !sameFile(exe, svc.exe()) {
		if err := copyFile(exe, svc.staged()); err != nil {
			return err
		}
		staged = true
	}
	defer func() { // said last, after the report; not for a failed setup
		if err == nil {
			addShortcut(o, svc)
		}
	}()

	base := fmt.Sprintf("http://127.0.0.1:%d", o.port)
	up := answering(base)
	if up && !isDakort(base, token) {
		return fmt.Errorf("something other than Dakort is listening on %s; stop it, or choose another port with -port", base)
	}
	if svc.installed() && svc.running() && svc.unchanged() && up && !o.force {
		// Hot path: the server restarts itself once idle and the new
		// build is swapped in on the way. Only with the service manager
		// running it: a server left on its own (once, by a wrapper that
		// died) would exit and not come back.
		if !staged {
			// Run again after installing Claude or Tailscale, as the
			// first report suggested: the same report, with what is
			// found now, and no browser (the page is already open).
			fmt.Printf("%s is running this build already\n", o.name)
			quiet := o
			quiet.noBrowser = true
			report(quiet, svc, base, token)
			return nil
		}
		n, err := askRestart(base, token)
		if err != nil {
			return fmt.Errorf("asking the server to restart: %w", err)
		}
		handOver(os.Stdout, svc, base, version, n)
		return nil
	}

	// Cold path: stop, swap, register, start. Not over running turns.
	if up && !o.force {
		n, err := runningTurns(base, token)
		if err != nil {
			return fmt.Errorf("the service must be stopped to install this, and it could not say whether turns are running (%v); run again, or -force", err)
		}
		if n > 0 {
			return fmt.Errorf("the service must be stopped to install this, and %d turn(s) are running; run again when they finish (or -force)", n)
		}
	}
	installErr := svc.install()
	if names := copiedNames(); installErr == nil && len(names) > 0 {
		fmt.Printf("The service has these settings from this shell too: %s\n", strings.Join(names, ", "))
	}
	if installErr != nil || !waitUp(base) {
		// The cold path must not end with the server down: a broken
		// service definition once left the phone offline (2026-11-05),
		// and a unit file the service manager refused did the same on
		// Linux. So the server is started here, outside the service, and
		// the problem is said out loud.
		reason := fmt.Sprintf("%s is registered but not answering on %s after 20 seconds", o.name, base)
		if installErr != nil {
			reason = fmt.Sprintf("%s could not be installed: %v", o.name, installErr)
		}
		fmt.Printf("%s (see %s).\nStarting the server directly so this machine is not cut off; it will not survive a logout or reboot. Run dakort setup again once the cause is fixed.\n", reason, svc.log())
		if err := svc.startDirect(); err != nil {
			return fmt.Errorf("%s; starting the server directly: %w", reason, err)
		}
		if !waitUp(base) {
			return fmt.Errorf("%s; the server is not answering on %s even when started directly; see %s", reason, base, svc.log())
		}
	}
	report(o, svc, base, token)
	return installErr
}

// report says where the server is and what it found, after a cold install.
func report(o setupOpts, svc service, base, token string) {
	fmt.Printf("dakort %s runs as %s on %s (log: %s)\n", version, o.name, base, svc.log())
	cl, clErr := claude.FindBinary()
	cx, cxErr := codex.FindBinary()
	if clErr == nil {
		fmt.Printf("claude: %s (%s)\n", cl, cliver.Version(cl))
	}
	if cxErr == nil {
		fmt.Printf("codex: %s (%s)\n", cx, cliver.Version(cx))
	}
	if clErr != nil && cxErr != nil {
		fmt.Printf("Neither Claude Code nor Codex is here. Install one in %s, then run dakort setup again:\n  Claude Code: %s\n  Codex: %s\n", shellWord(), cliver.InstallCommand("claude"), cliver.InstallCommand("codex"))
	}

	login := fmt.Sprintf("%s/login?token=%s", base, token)
	fmt.Printf("\nOn this machine: %s\n", login)
	// The phone's address lives in the page (the devices icon beside the
	// moon: it asks for a password the first time, then shows the address
	// and a QR code), so nobody has to come back to this output for it.
	const icon = "the devices icon in the page (beside the moon)"
	if ts, err := tailscaleBin(); err != nil {
		fmt.Printf("\nNo Tailscale here: the app is on this machine only. For a phone or another computer, install Tailscale on both (https://tailscale.com/download) and sign both in; %s then shows the address to open.\n", icon)
	} else if name, _, err := tailscaleSelf(ts); err != nil || name == "" {
		fmt.Printf("\nTailscale is installed but not up (%v); once it is, %s shows the address for a phone or another computer.\n", err, icon)
	} else {
		phone := fmt.Sprintf("http://%s:%d/", name, o.port)
		if o.https {
			cmd := exec.Command(ts, "serve", "--bg", fmt.Sprintf("--https=%d", o.httpsPort), base)
			if out, err := cmd.CombinedOutput(); err != nil {
				fmt.Printf("tailscale serve failed (are HTTPS certificates enabled for the tailnet?): %s\n", strings.TrimSpace(string(out)))
			} else {
				phone = fmt.Sprintf("https://%s:%d/", name, o.httpsPort)
			}
		}
		fmt.Printf("\nFor a phone or another computer: %s shows this machine's address, %s, and a QR code.\n", icon, phone)
	}
	if !o.noBrowser {
		openBrowser(login)
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		fmt.Println("could not open the browser:", err)
	}
}

// answering reports whether a server is up at base (401 is up: it wants
// the login cookie).
// waitUp gives the server up to 20 seconds to answer on base.
func waitUp(base string) bool {
	for i := 0; i < 40; i++ {
		time.Sleep(500 * time.Millisecond)
		if answering(base) {
			return true
		}
	}
	return false
}

func answering(base string) bool {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(base + "/")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200 || resp.StatusCode == 401
}

func withToken(req *http.Request, token string) {
	req.AddCookie(&http.Cookie{Name: "dakort_token", Value: token})
	// The name before 2026-11-09, for the update that swaps a server from
	// before the rename: it is asked to restart with the cookie it knows.
	// Remove after a release or two.
	req.AddCookie(&http.Cookie{Name: "made_token", Value: token})
}

// runningTurns asks the server how many turns are running. Not knowing
// is an error, not none: the cold path stops the server, and a timeout
// read as "nothing runs" stopped running work.
func runningTurns(base, token string) (int, error) {
	c := &http.Client{Timeout: 15 * time.Second}
	req, _ := http.NewRequest("GET", base+"/api/sessions", nil)
	withToken(req, token)
	resp, err := c.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("the server answered %s", resp.Status)
	}
	var sessions []struct {
		Running bool `json:"running"`
	}
	if err := decodeJSON(resp.Body, &sessions); err != nil {
		return 0, err
	}
	n := 0
	for _, s := range sessions {
		if s.Running {
			n++
		}
	}
	return n, nil
}

// askRestart asks the server to restart once idle and returns how many
// turns it waits for.
func askRestart(base, token string) (int, error) {
	c := &http.Client{Timeout: 10 * time.Second}
	req, _ := http.NewRequest("POST", base+"/api/restart", nil)
	withToken(req, token)
	resp, err := c.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return 0, errors.New(resp.Status + ": " + strings.TrimSpace(string(body)))
	}
	var r struct {
		Running int `json:"running"`
	}
	if err := decodeJSON(resp.Body, &r); err != nil {
		return 0, err
	}
	return r.Running, nil
}

func decodeJSON(r io.Reader, v any) error {
	return json.NewDecoder(r).Decode(v)
}

// service is the background service on this system (service_*.go).
type service interface {
	bin() string    // the folder the running binary lives in
	logs() string   // the log folder
	exe() string    // the installed binary
	staged() string // where a new build waits
	log() string    // the server's log
	installed() bool
	running() bool   // the service manager has it running (a server without it would not come back from a restart)
	unchanged() bool // the definition on disk is what install would write
	install() error  // write the definition, stop, swap the staged build in, register, start
	remove() error   // stop and unregister
	// startDirect runs the server outside the service manager, detached
	// from this process, when the manager failed to bring it up: the
	// machine stays reachable while the service is mended. The next cold
	// install ends it (it stops every server run from the install folder).
	startDirect() error
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func sameFile(a, b string) bool {
	fa, err := os.Stat(a)
	if err != nil {
		return false
	}
	fb, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(fa, fb)
}

// copyFile writes src to dst, executable, through a temp name so a
// half-written file is never taken for a build.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// servicePATH is the PATH the service gets: the one this command was run
// with, so the CLIs and the tools they use (git, node, LaTeX) are found by
// the service as they are from the terminal (a service gets a bare PATH
// of its own otherwise).
func servicePATH() string {
	return os.Getenv("PATH")
}

// serviceEnv is the environment the service is given, as NAME=value, PATH
// first and the rest sorted: the PATH (servicePATH) and the settings that
// decide how the CLIs sign in and where they keep their state. A service
// starts with a bare environment of its own, so a user who signs Claude in
// through Bedrock, Vertex or an API key in their shell profile, keeps its
// settings in CLAUDE_CONFIG_DIR or CODEX_HOME, or works behind a proxy
// would find the CLIs behaving one way in the terminal and another on the
// phone. Only these are copied, never the whole environment: a setup run
// inside a Claude Code turn carries that session's plumbing (CLAUDECODE,
// CLAUDE_CODE_SESSION_ID, ...), which must not reach the service's CLIs.
// The values can be keys, so the definitions are written for the user alone.
func serviceEnv() []string {
	env := []string{"PATH=" + servicePATH()}
	var rest []string
	seen := map[string]bool{}
	for _, kv := range os.Environ() {
		name, value, ok := strings.Cut(kv, "=")
		if !ok || name == "" || !copiedEnv(name) || strings.ContainsAny(value, "\r\n\x00") {
			continue
		}
		if up := strings.ToUpper(name); !seen[up] {
			seen[up] = true
			rest = append(rest, kv)
		}
	}
	sort.Strings(rest)
	return append(env, rest...)
}

// copiedEnv says whether a variable is one serviceEnv carries over: how
// Claude Code and Codex sign in, which cloud and region they use, where
// they keep their settings, and how they reach the network.
func copiedEnv(name string) bool {
	n := strings.ToUpper(name)
	for _, p := range []string{"ANTHROPIC_", "AWS_", "VERTEX_REGION_"} {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	switch n {
	case "CLAUDE_CONFIG_DIR", "CLAUDE_CODE_OAUTH_TOKEN",
		"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
		"CLAUDE_CODE_SKIP_BEDROCK_AUTH", "CLAUDE_CODE_SKIP_VERTEX_AUTH", "CLAUDE_CODE_SKIP_FOUNDRY_AUTH",
		"CLAUDE_CODE_CLIENT_CERT", "CLAUDE_CODE_CLIENT_KEY", "CLAUDE_CODE_CLIENT_KEY_PASSPHRASE",
		"CLAUDE_CODE_API_KEY_HELPER_TTL_MS",
		"CODEX_HOME", "OPENAI_API_KEY", "OPENAI_BASE_URL",
		"CLOUD_ML_REGION", "GOOGLE_APPLICATION_CREDENTIALS", "GOOGLE_CLOUD_PROJECT",
		"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "ALL_PROXY",
		"NODE_EXTRA_CA_CERTS", "SSL_CERT_FILE", "SSL_CERT_DIR":
		return true
	}
	return false
}

// copiedNames lists the variables serviceEnv carries beyond the PATH, for
// the setup report: names only, the values can be keys.
func copiedNames() []string {
	var names []string
	for _, kv := range serviceEnv()[1:] {
		name, _, _ := strings.Cut(kv, "=")
		names = append(names, name)
	}
	return names
}

// writePrivate writes a service definition readable by the user alone
// (it can hold keys, see serviceEnv), and tightens one an older setup
// wrote open to everyone.
func writePrivate(path, data string) error {
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

// sameDefinition compares a service definition on disk with the one setup
// would write, its environment aside: every shell has a PATH and settings
// of its own (a ship from inside a turn runs under Git Bash, the user's
// terminal is PowerShell), and a definition that differed in those lines
// alone made every update a cold install. The environment is refreshed by
// a cold install (-force, or a first one).
func sameDefinition(onDisk, fresh string) bool {
	return stripEnv(onDisk) == stripEnv(fresh)
}

// stripEnv drops a definition's environment: the plist's
// EnvironmentVariables dict, the unit's Environment= lines, the wrapper's
// set "NAME=value" lines (not its own set code= and set fresh=).
func stripEnv(def string) string {
	var out []string
	inDict := false
	for _, l := range strings.Split(strings.ReplaceAll(def, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(l)
		switch {
		case inDict:
			inDict = t != "</dict>"
		case t == "<key>EnvironmentVariables</key>":
			inDict = true
		case strings.HasPrefix(t, "Environment="), strings.HasPrefix(strings.ToLower(t), `set "`):
		default:
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// serverArgs is the service's command line after the binary.
func (o setupOpts) serverArgs() []string {
	args := []string{"-service", "-idle-compact", "-addr", fmt.Sprintf("127.0.0.1:%d", o.port)}
	if !o.autoUpdate {
		args = append(args, "-auto-update=false")
	}
	if o.data != "" {
		args = append(args, "-data", o.data)
	}
	return args
}
