<p align="center">
  <img src="build/appicon.png" width="96" alt="Someday app icon">
</p>

<h1 align="center">Someday</h1>

<p align="center">
  A fast macOS inbox for the app ideas, code snippets and bugs you'll get to <em>someday</em>.<br>
  Capture in a keystroke, triage with the keyboard, and let scripts and AI agents use it too.
</p>

<p align="center">
  <img src="docs/screenshots/inbox.png" alt="Someday inbox with ideas, bugs and code snippets">
</p>

## Why

Good ideas show up at bad times: mid-debug, mid-meeting, mid-commute. Someday gives them one place to land in under a second, then helps you sort them out later. You can promote them, ship them, drop them, or turn them into GitHub issues and Jira tickets.

It's a native-feeling menu bar app built with Go and [Wails](https://wails.io). Your ideas stay in a single readable JSON file that you own.

## Features

- **Capture from anywhere.** Press <kbd>⌥ Space</kbd> in any app to open a small floating panel. Type, press <kbd>↵</kbd>, and you're back where you were. Drafts survive an accidental <kbd>esc</kbd>.
- **A simple workflow.** Ideas move through **Inbox → Someday → Doing → Shipped / Dropped**. Anything untouched for 90 days is marked *stale* and gathered under **Review**, so the backlog doesn't rot quietly.
- **Three kinds:** `app` ideas, `code` snippets and `bug`s, plus tags, a priority from 0 to 3, and pinning.
- **Markdown notes** with syntax-highlighted code fences. Paste a screenshot to attach it, and paste a stack trace to have it fenced for you.
- **Links that open properly.** A link can be a URL, a local repo path (`~/code/my-app`) or a Jira key.
- **One-key handoff.** Turn an idea into a **GitHub issue** (via your `gh` login) or a **Jira ticket** (with the API token kept in the macOS Keychain).
- **Sync without a server.** Point the data folder at iCloud Drive, Dropbox or a git repo. Changes from your other Macs load when the window regains focus, and edits that would clash with a newer copy are refused instead of overwritten.
- **Import and export** as Markdown (readable, and it round-trips) or JSON.
- **Light and dark mode** that follow the system.

<p align="center">
  <img src="docs/screenshots/palette.png" width="49%" alt="Command palette">
  <img src="docs/screenshots/dark.png" width="49%" alt="All open ideas in dark mode">
</p>

## Use cases

- **The side-project backlog.** Dump every "wouldn't it be cool if…" into the inbox. Triage once a week: move the keepers to *Someday*, pin the one you're building, and drop the rest without guilt.
- **Bugs you notice but can't fix right now.** Spot a flaky test while you're working on something else? <kbd>⌥ Space</kbd>, paste the stack trace, tag it `#ci`, and get back to work. When you have time, press <kbd>g</kbd> to turn it into a GitHub issue.
- **A personal snippet library.** Save that clever generic helper or CSS trick as a `code` idea. Fenced, highlighted and searchable with <kbd>⌘F</kbd>.
- **A shared memory for AI agents.** Coding agents can log the bugs and follow-ups they find during a session through the CLI, then list and update them later. You review everything in one place.
- **Inbox zero for ideas.** The Review view surfaces anything that hasn't moved in 90 days, so you can decide whether it's still worth keeping.

## Keyboard

| Anywhere | | In the list | |
|---|---|---|---|
| <kbd>⌥ Space</kbd> | Quick capture | <kbd>j</kbd> / <kbd>k</kbd> | Move down / up |
| <kbd>⌘ K</kbd> | Command palette | <kbd>↵</kbd> / <kbd>e</kbd> | Edit |
| <kbd>⌘ F</kbd> | Search | <kbd>s</kbd> | Cycle status |
| <kbd>⌘ N</kbd> | New idea | <kbd>x</kbd> / <kbd>d</kbd> | Ship / drop |
| <kbd>⌘ ,</kbd> | Settings | <kbd>p</kbd> | Pin |
| <kbd>⌘ ⇧ E</kbd> | Export | <kbd>0</kbd>–<kbd>3</kbd> | Priority |
| | | <kbd>o</kbd> | Open link |
| | | <kbd>g</kbd> / <kbd>t</kbd> | GitHub issue / Jira ticket |
| | | <kbd>⌫</kbd> <kbd>⌫</kbd> | Delete |

In the quick-capture panel, <kbd>↵</kbd> saves, <kbd>⇥</kbd> jumps to notes, and <kbd>⌘ 1</kbd>–<kbd>3</kbd> picks app, code or bug.

## Command line

The app binary is also a CLI that works on the same store and prints JSON, so shell scripts and AI agents can read and write your ideas. A running app picks up the changes when its window regains focus.

```sh
alias someday=/Applications/Someday.app/Contents/MacOS/Someday

someday add -kind bug -tags go,ci -priority 2 -notes "Fails 1 in 20 runs" Flaky TestStoreReload
someday list -status inbox,someday -tag go -q flaky -limit 10
someday get 3f2a9c1d8e7b6a50
someday update 3f2a9c1d8e7b6a50 -status doing -pinned
someday delete 3f2a9c1d8e7b6a50
```

| Command | Flags |
|---|---|
| `add <title…>` | `-kind app\|code\|bug` `-notes` `-tags a,b` `-priority 0-3` `-link` `-status` `-pinned` |
| `list` | `-kind a,b` and `-status a,b` (match any), `-tag a,b` (must have all), `-q text` (searches title, notes and link), `-min-priority n`, `-pinned`, `-limit n` |
| `get <id>` | |
| `update <id>` | `-title` plus any `add` flag. Only the flags you pass change, and `-tags` replaces the list. |
| `delete <id>` | Prints the removed idea. |

Run any command with `-h` to see its flags.

## Install

Someday needs macOS. Download `Someday.app` from the [latest release](https://github.com/Jonezzyboy/someday/releases/latest) (Apple Silicon and Intel). It isn't notarized, so right-click it and choose **Open** the first time.

Or build it from source:

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@latest
git clone https://github.com/Jonezzyboy/someday.git && cd someday
wails build
open build/bin/Someday.app   # or drag it into /Applications
```

## Where your data lives

- Settings: `~/Library/Application Support/someday/settings.json`
- Ideas: `ideas.json` in the data folder (by default the same directory), with pasted images in `attachments/` beside it.

Choose a different data folder under **Settings → Data folder**. If a folder already has an `ideas.json`, for example one synced from another Mac, Someday uses it. Otherwise your current ideas are copied there.

## Develop

```sh
wails dev                       # run with hot reload
wails build                     # build/bin/Someday.app
go test ./...                   # Go tests
(cd frontend && npm test)       # frontend tests
```

The app is Go and Wails v2 with a vanilla TypeScript frontend. The app icon and menu bar glyph are drawn in `build/appicon.svg` and `build/trayicon.svg`. Re-render the PNGs after you edit them.

## License

[MIT](LICENSE)
