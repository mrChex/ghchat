# ghchat

A Slack-like terminal chat built on top of GitHub Discussions.

Uses your existing `gh` CLI authentication — no tokens to configure, no new accounts. Your GitHub repository becomes the workspace: Discussion categories are channels, discussions are threads, comments are messages.

![ghchat screenshot placeholder](docs/screenshot.png)

## Features

- **Zero auth setup** — reads credentials from `gh` CLI
- **Org & repo picker** — browse your organizations and repositories on startup
- **3-panel layout** — categories → discussions → chat, navigate with keyboard
- **Inline avatars** — user avatars rendered via the [Kitty graphics protocol](https://sw.kovidgoyal.net/kitty/graphics-protocol/)
- **Markdown rendering** — full GitHub Flavored Markdown in messages (code blocks, tables, lists)
- **Live polling** — new messages appear automatically every 5 seconds
- **Post comments** — write and send messages from within the TUI
- **Threaded replies** — nested replies shown with visual indentation

## Requirements

| Dependency | Purpose |
|---|---|
| [Go 1.23+](https://go.dev/dl/) | Build |
| [gh CLI](https://cli.github.com/) | GitHub authentication |
| A [Kitty-compatible terminal](https://sw.kovidgoyal.net/kitty/#kitty-compatible) | Inline avatar images |

**Kitty-compatible terminals**: [Kitty](https://sw.kovidgoyal.net/kitty/), [WezTerm](https://wezfurlong.org/wezterm/), [Ghostty](https://ghostty.org/), [iTerm2](https://iterm2.com/) (partial).

You must be logged in to GitHub via `gh`:

```sh
gh auth login
```

## Installation

### From source

```sh
git clone https://github.com/mrchex/ghchat
cd ghchat
go install .
```

### Using `go install`

```sh
go install github.com/mrchex/ghchat@latest
```

## Usage

```sh
ghchat
```

On first launch you'll be prompted to select an organization (or your personal account) and a repository. The repository must have [GitHub Discussions enabled](https://docs.github.com/en/discussions/quickstart).

### Keybindings

| Key | Action |
|---|---|
| `Tab` / `Shift+Tab` | Move focus between panels |
| `↑` / `↓` | Navigate list items |
| `→` / `l` | Move focus to the right panel |
| `←` / `h` | Move focus to the left panel |
| `Enter` | Select item / send message |
| `Ctrl+C` | Quit |

When the chat panel is focused, typing goes directly into the message box. Press `Enter` to send, `Shift+Enter` for a newline.

## Architecture

```
internal/
├── github/
│   ├── client.go       ← Client interface (swap implementations freely)
│   ├── types.go        ← Shared domain types
│   └── ghcli/
│       └── client.go   ← Implementation: gh auth token + githubv4 GraphQL
├── kitty/
│   └── image.go        ← Kitty graphics protocol: download, resize, encode, cache
└── ui/
    ├── app.go          ← Root Bubble Tea model, startup flow state machine
    └── discussions/
        └── model.go    ← 3-panel discussions view
```

**Key design decision**: the `github.Client` interface is intentionally thin. The current implementation uses the local `gh` CLI only for authentication (`gh auth token`) and then talks to the GitHub GraphQL API directly via [`shurcooL/githubv4`](https://github.com/shurcooL/githubv4). Swapping to a different auth provider (PAT, GitHub App, OAuth flow) means only changing `ghcli/client.go`.

## Roadmap

- [ ] Pull requests tab
- [ ] Issues tab
- [ ] Reactions (👍 👎 🎉)
- [ ] Jump to unread
- [ ] Desktop notifications
- [ ] Multiple workspaces
- [ ] Direct message threads (via private discussions)

## Contributing

PRs and issues welcome. The codebase is intentionally small — the core TUI is a single Bubble Tea model per panel.

If you add a new GitHub data source (PR, issues), the pattern is:
1. Add methods to `github.Client` interface
2. Implement them in `ghcli/client.go` using typed GraphQL structs
3. Add a new tab/panel in `ui/`

## License

MIT
