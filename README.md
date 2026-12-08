<p align="center">
  <img src="docs/brand/banner.png" width="860" alt="Dakort">
</p>

<h3 align="center">Claude Code and Codex in your browser.</h3>

<p align="center">
  The sessions you already have, in the browser you already have open.<br>
  Written in Go: a 6 MB download that starts in half a second and idles around 60 MB.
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
  <img src="docs/hero.png" width="860" alt="Dakort on a laptop, half light and half dark: a Claude Code session with the file it changed open beside it, and the same session on two phones, dark and light">
</p>

<p align="center"><strong>No account. No telemetry. MIT.</strong></p>

We usually have four projects open with three or four agent sessions each.
In a terminal that's a dozen windows, and none of them says which agent
just finished. Dakort puts them in the browser instead.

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
`dakort setup` starts Dakort when you log in and opens it in your browser,
already logged in. The [install guide](docs/install.md) covers each system,
your phone, updates and uninstalling.

## Why Dakort

### Written in Go, so it's tiny

Dakort is one Go binary with the whole web UI inside. Download 6 MB, start
it, and it's ready in about half a second. On our machine it serves 16
projects and 459 sessions in about 60 MB of memory. Nothing else to
install on macOS, Windows or Linux.

| Download size | |
|:--|--:|
| **Dakort** (Go) | **6 MB** |
| opcode (Tauri) | 13 MB |
| Vibe Kanban (Rust, run with Node.js) | 47 MB + Node.js |
| T3 Code (Electron) | 132 to 171 MB |
| Emdash (Electron) | 173 to 227 MB |
| Paradev, formerly Superset (Electron) | 239 to 275 MB |
| Codex app (Electron) | 497 MB |

Give a project a browser tab of its own and the tab's icon turns green
when an agent there finishes, so the tab strip tells you which one to look
at.

<p align="center">
  <img src="docs/demo-tabs.gif" width="860" alt="Three projects open in browser tabs: a prompt in the site project, a switch to another tab, then the site tab's icon turns green when Claude finishes">
</p>

### The sessions you already have, live

Dakort reads the session files Claude Code and Codex already write. Your
past sessions are there on day one, a session you start in a terminal
appears while it runs, and one started in Dakort picks up in the terminal
with `claude --resume`. Uninstall Dakort and every session stays where the
CLI left it.

<p align="center">
  <img src="docs/demo-terminal.gif" width="860" alt="claude -p runs in the terminal panel; its session opens as a new tab and streams the edit to wordfreq.py">
</p>

### Your phone, over your own network

Scan a QR code and your phone is logged in over
[Tailscale](https://tailscale.com). It's the same page, so a prompt sent
from the phone runs on your computer while the laptop shows it streaming.
There is no Dakort account or server in between. Add the page to your home
screen and it opens like an app.

<p align="center">
  <img src="docs/demo-phone.gif" width="860" alt="Dakort added to an iPhone Home Screen from Safari, opened from its icon, and a prompt sent from it; the reply streams on the phone and on the laptop beside it">
</p>

### PDFs, Word and Excel beside the agent

Any file the agent writes can sit beside the chat and re-render as it
changes: code, PDF, Word, Excel, CSV, images and video. For LaTeX, the PDF
updates on every recompile and SyncTeX works both ways. ⌘-click the PDF
(Ctrl+click on Windows and Linux) and the source opens at that line.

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

✅ yes · 🟡 partly · ❌ no · ➖ not in their docs. Checked December 2026
against each project's README, docs and latest release. Something wrong? Tell us in
[Discussions](https://github.com/dakort-app/dakort/discussions) and we'll fix it.

## Also in Dakort

- **Your plan.** Each message runs your own `claude` or `codex` for one
  turn, signed in as you.
- **Model, effort and permission mode** per session, and permission
  requests as Allow and Deny cards.
- **A code editor** with find, and an explorer that colours changed files.
- **Context and cache.** A meter shows how full each session is and how
  long its prompt cache stays warm. Big idle sessions are compacted before
  the cache expires.
- **Changes.** Each repository's branch, what isn't pushed yet, and every
  file's diff, read only.
- **Terminals** in a panel that keeps them running while it's hidden or the
  page reloads.
- **Split view** for two sessions, or a session and a file.
- **The composer** takes slash commands and pasted images, and queues
  messages while the agent works.
- **Light and dark themes.**

## How it works

- Dakort reads the session files Claude Code and Codex keep, and watches
  them, so a terminal session shows as it goes.
- Each message runs the CLI for one turn in the project's folder
  (`claude -p --resume`, or Codex's app-server) and streams the result.
- It listens only on this computer and your Tailscale addresses. It has
  no telemetry and no account. Its own outward requests are a check of
  GitHub releases every six hours and, when you run setup or press
  Update, the Claude and Codex installers from Anthropic and OpenAI.

The agents run on your computer, so it has to stay on while you work from
your phone. Dakort supports Claude Code and Codex. On a phone it's a web
page, so there are no push notifications.

**How it's built:** Dakort is written with Claude Code and Codex, mostly
inside Dakort itself. Its two maintainers review and test every change.

**Status:** early and moving fast. A new release lands every few days, and
Dakort installs it by itself once nothing is running.

## Community

- **Questions, setups, ideas:** [Discussions](https://github.com/dakort-app/dakort/discussions)
- **Bugs:** [Issues](https://github.com/dakort-app/dakort/issues/new/choose)
- **Pull requests:** welcome, see [CONTRIBUTING.md](CONTRIBUTING.md)

If Dakort saves you a few windows, a star helps other people find it.

Dakort is an independent project, not affiliated with Anthropic or OpenAI.
Claude Code and Codex are their trademarks.

## License

[MIT](LICENSE)
