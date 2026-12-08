# Install Dakort

Back to the [README](../README.md).

## What it needs first

Claude Code or Codex, or both. They are the agents; Dakort is the page
around them and has no keys or accounts of its own. If you already use
one of them in a terminal, there is nothing to do here: your sessions
are already Dakort projects.

### Claude Code

Needs a Claude Pro, Max, Team or Enterprise plan, or an API key. The free
plan does not include it. Install it with the command for your system,
from [Anthropic's own page](https://code.claude.com/docs/en/setup):

macOS and Linux:

```
curl -fsSL https://claude.ai/install.sh | bash
```

Windows, in PowerShell:

```
irm https://claude.ai/install.ps1 | iex
```

Then open a terminal in a project folder, run `claude`, and sign in in
the browser window it opens. Say hello to it once. That folder is now a
project in Dakort, with that session in it.

### Codex

Needs a ChatGPT Plus, Pro, Business, Edu or Enterprise plan, or an API
key. From [OpenAI's own page](https://github.com/openai/codex):

macOS and Linux:

```
curl -fsSL https://chatgpt.com/codex/install.sh | sh
```

Windows, in PowerShell:

```
powershell -ExecutionPolicy ByPass -c "irm https://chatgpt.com/codex/install.ps1 | iex"
```

Then run `codex` in a project folder and choose "Sign in with ChatGPT".

If you install an agent after Dakort, run `dakort setup` again so it
finds it. The page also says which command to run if you send a message
to an agent that is not installed.

Tailscale is needed only for your other devices, as under [Your other devices](#your-other-devices).

## macOS

With [Homebrew](https://brew.sh). If you do not have it, this line from
brew.sh installs it first, in Terminal:

```
/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
```

Then:

```
brew install dakort-app/tap/dakort
dakort setup
```

## Windows

With [Scoop](https://scoop.sh). If you do not have it, these two lines
from scoop.sh install it first, in PowerShell, no administrator rights:

```
Set-ExecutionPolicy -ExecutionPolicy RemoteSigned -Scope CurrentUser
Invoke-RestMethod -Uri https://get.scoop.sh | Invoke-Expression
```

Then:

```
scoop bucket add dakort https://github.com/dakort-app/scoop-bucket
scoop install dakort
dakort setup
```

Or unzip the Windows archive from the
[release page](https://github.com/dakort-app/dakort/releases) anywhere
and run `dakort setup` from there. SmartScreen warns the first time; the
binary is not code-signed yet.

## Linux

From the [release page](https://github.com/dakort-app/dakort/releases):
a `.deb` for Debian and Ubuntu, an `.rpm` for Fedora and friends, a
`.tar.gz` for the rest. amd64 and arm64.

```
sudo apt install ./dakort_*_linux_amd64.deb
dakort setup
```

## What setup does

Installs Dakort as a service that starts when you log in, finds the
Claude Code and Codex CLIs, and opens the page in your browser, logged
in. That is all; there is nothing to choose.

`dakort setup -uninstall` removes the service; your sessions stay. On
Windows, `dakort setup -at-boot` runs it before anyone logs in, for a
machine nobody signs in to. Codex's shell commands do not work there; its
sandbox needs a signed-in desktop.

## Your other devices

Dakort reaches your phone, or another computer, through [Tailscale](https://tailscale.com), a
private network between your own devices. It is free for personal use
and needs no router settings, no port forwarding and no public address.
Nothing is exposed to the internet; only devices signed in to your
Tailscale account can see the computer at all.

1. Install Tailscale on the computer and on the phone, from
   tailscale.com/download or the app store, and sign both in with the
   same account (a Google account, say).
2. In Dakort on the computer, open **Other devices** in the settings (the
   gear). It shows a QR code.
3. Scan it with the phone's camera. Dakort opens on the phone, logged in,
   with no password to choose or type. A code works once, for ten
   minutes, and the panel makes a new one when you need it.

For a device without a camera, the panel also shows the computer's
address: open it there and log in with a password, set in the same
panel. If Tailscale is off or missing, the panel says so. Without it,
Dakort is on the computer only, and picks Tailscale up when it is
installed later.

**On the home screen.** Once the phone is logged in, add the page to the
home screen (Share, then Add to Home Screen on an iPhone; the browser
menu, then Add to Home screen or Install on Android) and Dakort opens
full screen, with its own icon, like an app. On Android the install
offer needs HTTPS, so set up `dakort setup -https` first, as below.

The connection is encrypted by Tailscale itself; the page
goes over plain HTTP inside it. For HTTPS on the tailnet, with the lock
icon, `dakort setup -https` puts it behind Tailscale Serve, which needs
HTTPS certificates enabled in your Tailscale admin console.

**Without Tailscale.** On a home network you can instead run
`dakort setup -expose 192.168.1.20:3002` with the computer's own address
on that network. Anyone on the network then gets the login page, and the
password is all that stands between them and the computer, so Tailscale
is the better way. Five wrong passwords close the login for five minutes.

## Updating

Dakort updates itself. When a newer release has been out for an hour, the
service fetches it, checks it against the release's checksums, and
restarts with it once nothing is running. Nothing to press, nothing to
read. The version you are on is at the foot of the Open project sheet.

To keep that in your own hands, run `dakort setup -auto-update=false`
once. Then, when the page says a release is out:

```
dakort update
```

After an update through brew or scoop, run `dakort setup` again
instead, so the service takes the new copy.

## Building from source

Go 1.27 and Node 22.

```
cd web && npm ci && npm run build && cd ..
go build ./cmd/dakort
```
