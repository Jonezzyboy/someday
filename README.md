# Someday

macOS inbox for future app ideas, code snippets and bugs. Go + Wails v2, vanilla TS frontend.

## Using it

- **Capture from anywhere**: ⌥Space (or New Idea… in the menu bar) opens a small floating panel without bringing up the app. ↵ saves, ⇥ moves to notes, ⌘1–3 picks app/code/bug, esc or clicking away closes it and keeps the draft.
- **Workflow**: inbox → someday → doing → shipped / dropped. Ideas untouched for 90 days show as *stale* and collect under **Review**.
- **Keyboard**: ⌘K command palette, ⌘F search, ⌘N new. In the list: `j`/`k` move, `↵`/`e` edit, `x` ship, `d` drop, `s` cycle status, `p` pin, `0`–`3` priority, `o` open link, `g` GitHub issue, `t` Jira ticket, `⌫⌫` delete.
- **Notes** are Markdown with highlighted code fences. Pasting a screenshot attaches it; pasting a stack trace fences it.
- **Links** can be a URL, a local path (`~/code/repo`) or a Jira key. GitHub issues use the `gh` CLI's login; Jira uses an API token kept in the Keychain (Settings).
- **Sync**: Settings → Data folder → pick an iCloud Drive / Dropbox / git folder. Changes from other machines load when the window regains focus.
- **Export / Import**: File menu, as Markdown (readable, round-trips) or JSON.
- **Command line** (for scripts and agents): `Someday.app/Contents/MacOS/Someday <command>` works on the same store and prints JSON. A running app shows changes once its window regains focus. `-h` on any command lists its flags.
  - `add [-kind -notes -tags -priority -link -status -pinned] <title…>`, e.g. `add -kind bug -tags go,cli -priority 2 flaky test`
  - `list [-kind a,b] [-status a,b] [-tag a,b] [-q text] [-min-priority n] [-pinned] [-limit n]`: kinds and statuses match any, tags must all match, `-q` searches title, notes and link
  - `get <id>`, `delete <id>`
  - `update <id> [-title …] [add's flags]`: only the flags given change; `-tags` replaces the list

Settings live in `~/Library/Application Support/someday/settings.json`; ideas default to `ideas.json` beside it.

## Develop

```sh
wails dev     # hot reload
wails build   # build/bin/Someday.app
go test ./...
```

The app icon and menu bar glyph are drawn in `build/appicon.svg` and `build/trayicon.svg`; re-render the PNGs after editing.
