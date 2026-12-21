# Questions

Back to the [README](../README.md). Install details are in [install.md](install.md).

## How is this different from Claude Desktop?

Claude Desktop is session-centric. It is one window with one list of
sessions, each with a folder attached, and the list holds only the
sessions it started itself. 

Dakort shows every session the CLIs have on
disk, Claude Code and Codex, grouped by project, with the project's files
beside them, and the same page opens on a phone. 


## Does Dakort skip Claude's permission checks?

No, unless you pick Bypass. Every Claude turn starts with
`--allow-dangerously-skip-permissions`, which only makes Bypass one of
the modes you can switch to. The turn runs in the mode the session
shows: Manual, Edits, Plan, Auto or Bypass. In Manual, each request
comes up as an Allow or Deny card.

Each Claude session also gets one tool allowed without asking: Ask
Codex, from Dakort's own MCP server on this computer (Codex sessions get
Ask Claude). The agent it starts runs in the same permission mode as the
session that asked, and its requests come up in that session.

## Does it change my Claude Code or Codex setup?

No. It reads the session files the CLIs keep and runs the CLIs for each
turn, so the sessions are written by the CLIs, as in a terminal.
Uninstalling removes the service and leaves your sessions where they
were. If neither CLI is installed, `dakort setup` asks which one you want
and runs that vendor's own installer.

## Why Go?

One static binary with the web UI inside, built for six platforms from one
machine, with the standard library covering the server. That keeps Dakort
at two dependencies and a 6 MB download, with nothing else to install.

## Does the computer have to stay on?

Yes. The agents run on it, and Dakort is the page in front of them. The
phone is a window, not a second computer.

## What if Claude Code or Codex asks me to sign in again?

The page offers the sign-in. It shows the agent's own sign-in link, and
either takes the code the Claude page gives you or shows the code the
Codex page asks for. Both work from the phone. Signing in from a
terminal on the computer works too, as always.

Claude's login lasts about a month, so expect this now and then. On a
computer nobody ever sits at, `claude setup-token` makes a token that
lasts much longer, set as `CLAUDE_CODE_OAUTH_TOKEN` in the environment
Dakort runs in. Claude Code says such tokens are for running the model
only, so things tied to your account (connectors, for one) may be
missing in those sessions.

## The page asks me to log in. Why?

The browser lost its cookie (a cleared history, a new browser), or
someone pressed Log out other devices. On the computer, run `dakort
open`; it opens the page logged in. On
another device, scan a fresh code from Other devices on the computer, or
log in with the password if you set one.

## I forgot the password.

Open Other devices on any device that is logged in, then Change
password. The old one is not asked for. Devices already logged in stay
logged in, and you can always log a device in with the QR code instead.
Log out other devices there ends every login but the one you are using.

## How do I uninstall it?

Two steps. First `dakort setup -uninstall`, which stops the service and
removes it. Then remove the program the way it came: `brew uninstall
--cask dakort`, `scoop uninstall dakort`, or delete the binary on Linux.

Your Claude Code and Codex sessions are not touched; they belong to the
CLIs. What stays behind is Dakort's own small folders, the password and
token in the config folder and the logs in the cache folder, named
`dakort` under the system's usual places (`%APPDATA%` and
`%LOCALAPPDATA%` on Windows, `~/Library/Application Support` and
`~/Library/Caches` on macOS, `~/.config` and `~/.cache` on Linux).
Delete them by hand if you want nothing left.
