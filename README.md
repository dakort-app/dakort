<p align="center">
  <img src="docs/brand/banner.png" width="860" alt="Dakort">
</p>

<h3 align="center">An ultra-lightweight agent workspace for the browser written in Go</h3>

<p align="center">
  For Claude Code and Codex. A 6 MB download. Ready in under a second.
</p>

<p align="center">
  <a href="https://github.com/dakort-app/dakort/releases/latest"><img src="https://img.shields.io/github/v/release/dakort-app/dakort?style=flat-square&color=c7f24f&labelColor=14170e" alt="Latest release"></a>
  <a href="https://github.com/dakort-app/dakort/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/dakort-app/dakort/ci.yml?branch=main&style=flat-square&labelColor=14170e&label=ci" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/dakort-app/dakort?style=flat-square&color=c7f24f&labelColor=14170e" alt="MIT license"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/dakort-app/dakort?style=flat-square&color=c7f24f&labelColor=14170e&label=go" alt="Go version"></a>
  <a href="https://github.com/dakort-app/dakort/releases/latest"><img src="https://img.shields.io/badge/download-6%20MB-c7f24f?style=flat-square&labelColor=14170e" alt="6 MB download"></a>
</p>

<p align="center">
  <a href="#install"><strong>Install</strong></a> ·
  <a href="https://dakort-app.github.io/">Website</a> ·
  <a href="#why-dakort">Why Dakort</a> ·
  <a href="#how-it-compares">How it compares</a> ·
  <a href="docs/install.md">Install guide</a> ·
  <a href="docs/faq.md">FAQ</a> ·
  <a href="https://github.com/dakort-app/dakort/discussions">Discussions</a>
</p>

<p align="center">
  <a href="docs/demo.mp4"><img src="docs/demo-poster.png" width="860" alt="Play the demo video. Dakort, half dark and half light: a Claude Code session in the demo-app project with App.tsx open beside it"></a>
  <br>
  <a href="docs/demo.mp4"><strong>▶ Watch the 90-second demo</strong></a> (sound on)
</p>

## Install

```sh
# macOS
brew install dakort-app/tap/dakort && dakort setup

# Windows (Scoop)
scoop bucket add dakort https://github.com/dakort-app/scoop-bucket
scoop install dakort; dakort setup

# Linux: a .deb, .rpm or .tar.gz from the release page, then
dakort setup
```

You need [Claude Code](https://code.claude.com/docs/en/setup) or
[Codex](https://github.com/openai/codex) installed and signed in.
`dakort setup` starts Dakort when you log in. Then it opens Dakort in your
browser. The [install guide](docs/install.md) covers each system, phones,
updates and uninstalling.

## Why Dakort

### Written in Go

Dakort is one Go binary with the web UI inside. The download is 6 MB. It
is ready in under a second. On our machine it runs 16 projects and
459 sessions in about 60 MB of memory. You install nothing else on macOS,
Windows or Linux.

| Download size | |
|:--|--:|
| **Dakort** (Go) | **6 MB** |
| opcode (Tauri) | 13 MB |
| Vibe Kanban (Rust, run with Node.js) | 47 MB + Node.js |
| T3 Code (Electron) | 132 to 171 MB |
| Emdash (Electron) | 173 to 227 MB |
| Paradev, formerly Superset (Electron) | 239 to 275 MB |
| Codex app (Electron) | 497 MB |

Each project gets its own browser tab. The tab icon turns green when an
agent finishes. One look at your tabs tells you what needs you.

<p align="center">
  <img src="docs/demo-tabs.gif" width="860" alt="Three projects open in browser tabs: a prompt in the site project, a switch to another tab, then the site tab's icon turns green when Claude finishes">
</p>

### Claude and Codex help each other

A Claude session can hand a task to Codex, and a Codex session can hand
one to Claude, in the same conversation. Ask for a second opinion or a
review from the other model. The call shows the other agent's whole
session as it works. Its permission prompts come up where you already
are. No second session clutters your list.

<p align="center">
  <img src="docs/demo-subagent.gif" width="860" alt="Claude is asked to have Codex review wordfreq.py; an Ask Codex row and a chip appear, the row opens on Codex's own session as it reads the file, then Claude applies the fixes Codex found">
</p>

### Your terminal sessions show up live

Dakort reads the session files that Claude Code and Codex already write.
Your past sessions are there on day one. A session you start in a terminal
shows up while it runs. A session you start in Dakort continues in the
terminal with `claude --resume`. If you uninstall Dakort, every session
stays where the CLI left it.

<p align="center">
  <img src="docs/demo-terminal.gif" width="860" alt="claude -p runs in the terminal panel; its session opens as a new tab and streams the edit to wordfreq.py">
</p>

### Use it from your phone

Scan a QR code to log in on your phone over
[Tailscale](https://tailscale.com). Your phone shows the same page. A
prompt you send from the phone runs on your computer. Your laptop shows
the reply as it streams. No Dakort account or server sits in between. Add
the page to your home screen and it opens like an app.

<p align="center">
  <img src="docs/demo-phone.gif" width="860" alt="Dakort added to an iPhone Home Screen from Safari, opened from its icon, and a prompt sent from it; the reply streams on the phone and on the laptop beside it">
</p>

### Open PDFs, Word and Excel next to the chat

Open any file the agent writes next to the chat. Dakort shows code, PDF,
Word, Excel, CSV, images and video. The view updates when the file
changes. For LaTeX, the PDF updates on every recompile. ⌘-click the PDF
(Ctrl+click on Windows and Linux) to open the source at that line.

<p align="center">
  <img src="docs/demo-latex.gif" width="860" alt="Claude fixes two typos in a .tex file and recompiles; the PDF beside it updates, then a ⌘-click in the PDF opens main.tex at that line">
</p>

## How it compares

| | **Dakort** | [T3 Code](https://github.com/pingdotgg/t3code) | [CloudCLI](https://github.com/siteboon/claudecodeui) | [Vibe Kanban](https://github.com/BloopAI/vibe-kanban) | [opcode](https://github.com/winfunc/opcode) | [Paradev](https://github.com/superset-sh/superset) | Claude & Codex apps |
|:--|:-:|:-:|:-:|:-:|:-:|:-:|:-:|
| **Light** | | | | | | | |
| Under 20 MB to download | ✅ | ❌ | ❌ | ❌ | ✅ | ❌ | ❌ |
| One native binary, no Node or Electron | ✅ | ❌ | ❌ | ❌ | ✅ | ❌ | ❌ |
| Runs in the browser you already have open | ✅ | ✅ | ✅ | ✅ | 🟡 | 🟡 | ❌ |
| macOS, Windows and Linux | ✅ | ✅ | ✅ | ✅ | ❌ | ❌ | ❌ |
| **Private** | | | | | | | |
| Open source | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ❌ |
| No telemetry | ✅ | ❌ | ➖ | ❌ | 🟡 | ❌ | ❌ |
| Phone over your own network, no relay | ✅ | ✅ | ✅ | ➖ | ❌ | ➖ | ❌ |
| **Sessions** | | | | | | | |
| Claude Code and Codex | ✅ | ✅ | ✅ | ✅ | ❌ | ✅ | ❌ |
| Sessions you started in a terminal, live both ways | ✅ | 🟡 | 🟡 | ➖ | 🟡 | ➖ | 🟡 |
| A browser tab per project that shows when the agent is done | ✅ | ➖ | ➖ | ➖ | ❌ | ❌ | ❌ |
| Built-in terminals | ✅ | ✅ | ✅ | ✅ | ➖ | ✅ | 🟡 |
| **Files beside the agent** | | | | | | | |
| Code editor | ✅ | ✅ | ✅ | ➖ | 🟡 | ➖ | ➖ |
| PDF viewer | ✅ | ✅ | ➖ | ➖ | ➖ | ➖ | ➖ |
| LaTeX PDF with click-to-source (SyncTeX) | ✅ | ❌ | ➖ | ➖ | ➖ | ➖ | ❌ |
| Word and Excel, rendered | ✅ | 🟡 | ➖ | ➖ | ➖ | ➖ | ➖ |

✅ yes · 🟡 partly · ❌ no · ➖ not in their docs. We checked each
project's README, docs and latest release in December 2026. See a mistake?
Tell us in [Discussions](https://github.com/dakort-app/dakort/discussions)
and we will fix it.

## Also in Dakort

- **Your plan.** Each message runs your own `claude` or `codex`. It uses
  your own sign-in.
- **Per-session settings.** Pick the model, effort and permission mode.
  Permission requests show as Allow and Deny cards.
- **Code editor.** It has find. The explorer colours the files that changed.
- **Context meter.** See how full each session is. See how long its prompt
  cache stays warm. Dakort compacts big idle sessions before the cache
  expires.
- **Changes.** See each repository's branch, what is not pushed yet and the
  diff of every file.
- **Terminals.** They keep running when the panel is hidden or the page
  reloads.
- **Split view.** Show two sessions side by side, or a session and a file.
- **Composer.** Use slash commands and paste images. Queue messages while
  the agent works.
- **Light and dark themes.**

## How it works

- Dakort reads and watches the session files that Claude Code and Codex
  keep. That is how a terminal session shows up as it runs.
- Each message runs the CLI for one turn in the project folder. For Claude
  that is `claude -p --resume`. For Codex it is the app-server. Dakort
  streams the result to the page.
- It listens only on this computer and your Tailscale addresses. It has no
  telemetry and no account. It checks GitHub for a new release every six
  hours. Once a day it runs `claude update` and `codex update`, which ask
  Anthropic and OpenAI for new versions (`-auto-update=false` turns both
  off). When you run setup or press Update, it downloads the Claude and
  Codex installers from Anthropic and OpenAI. It makes no other requests
  of its own.

The agents run on your computer. Keep it on while you work from your
phone. On a phone Dakort is a web page, so it can't send push
notifications.

**How it's built:** We write Dakort with Claude Code and Codex, mostly
inside Dakort itself. Its two maintainers review and test every change.

**Status:** early and moving fast. A new release comes out every few days.
Dakort installs it by itself when no agent is running.

## Community

- **Questions, setups, ideas:** [Discussions](https://github.com/dakort-app/dakort/discussions)
- **Bugs:** [Issues](https://github.com/dakort-app/dakort/issues/new/choose)
- **Pull requests:** welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) first.

If Dakort saves you a few windows, star it. Stars help other people find it.

Dakort is an independent project. It has no tie to Anthropic or OpenAI.
Claude Code and Codex are their trademarks.

## License

[MIT](LICENSE)
