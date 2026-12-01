# Contributing to Dakort

Thanks for taking a look. Bug reports, ideas and pull requests are all
welcome, and a small, focused change is the easiest one to say yes to.

## Before you start

- **Found a bug?** Open an [issue](https://github.com/dakort-app/dakort/issues/new/choose)
  with what you did, what you expected and what happened. Your OS, the
  Dakort version (`dakort -version`) and the Claude Code or Codex version
  help a lot.
- **Have an idea?** Start a [discussion](https://github.com/dakort-app/dakort/discussions)
  first, so we can agree on the shape before you write code.
- **Security issue?** Please don't open an issue. See [SECURITY.md](SECURITY.md).

## Building from source

You need Go (the version in `go.mod`) and Node 22.

```
cd web && npm ci && npm run build && cd ..
go build ./cmd/dakort
./dakort -addr 127.0.0.1:3003 -tailscale=false -data "$(mktemp -d)"
```

That runs a second Dakort beside your own, with its own data, so you can
try a change without touching your real one. For the UI, `cd web && npm
run dev` serves it with hot reload.

## Checks

```
go test ./...
cd web && npm test                 # unit tests
cd web && DAKORT_URL=http://127.0.0.1:3003 DAKORT_TOKEN=... npx playwright test
```

The browser checks drive a running test server. Its token is in the data
folder you passed with `-data` (the `token` file).

## Pull requests

- One change per pull request, with a line on why.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org):
  `fix(composer): keep the draft after a reload`.
- A UI change gets a screenshot or a short clip, on desktop and, if it
  touches the phone layout, on a phone.
- Keep it small. Dakort is one binary with no Electron and nothing else
  to install, and we want to keep it that light.

This repository gets one commit per release. We apply an accepted pull
request to our working tree, it ships in the next release, and you are
credited as a co-author of that commit.
