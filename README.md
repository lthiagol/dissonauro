# dissonauro

A managr-style overlay for [Rex](https://rex.dev), the idea of
[managr](../managr) on Rex's terms. The leader opens `dissonauro`, a TUI (Go)
in a float, that draws the layers (navigation, panes, sessions, tabs, floats)
and tools such as lazygit, and acts on the focused pane through the Rex API.

Everything lives in the binary on the server. The Lua module only launches
it, so the copy on each app machine rarely changes.

## Install

Two parts: the `dissonauro` binary on the server that holds your sessions,
and the tiny Lua launcher on each machine running the Rex app.

Key bindings come from the config of the machine running the **Rex app**: a
Mac reads its own `~/.config/rex/init.lua`, while an iPad or iPhone takes its
keys from the server's config. Actions in that config still act on the remote
session, because Rex sends their `rex.session` calls to the server that holds
it (`ctx.server`).

On each server, and on each Mac with the app (needs `~/.local/bin` on the
login PATH; the script warns when it is not):

```sh
curl -fsSL https://github.com/lthiagol/dissonauro/releases/latest/download/install.sh | sh
```

It downloads the release binary for the machine, checks its sha256, puts it
in `~/.local/bin` (`DZ_BIN_DIR` to choose another; `DZ_VERSION=vX.Y.Z` pins a
release) and runs `dissonauro install`. To update later:

```sh
dissonauro update            # replaces the binary with the latest release and re-runs install
dissonauro update --check    # only says whether a newer release exists
```

A `dev` build (from the checkout) is not updated unless `--force`. From the
checkout, `make install-bin` builds and installs the binary instead.

`dissonauro hosts sync` copies this server's stored hosts list (`hosts.list`)
to every server in it, so each lists the others; run it after adding a server.
It adds and updates entries and keeps extra ones unless `--prune` is given. It
prints one line per host (`synced (+1 ~0 -0)`, `already in sync`,
`unreachable`, `failed: …`); `--dry-run` shows what would change and writes
nothing. It writes other servers' lists, so it runs only when you run it
(`docs/distribution.md`).

`install` writes `dissonauro/*.lua` and a `version.lua` into Rex's config dir
(`--config-dir DIR` to choose another), adds
`require("dissonauro").setup({}) -- dissonauro` to `init.lua` unless a line
ends in `-- dissonauro`, and runs `rex config reload` (`--no-reload` to skip).
Where that fails (a Mac app), run "Reload Config" from the app's command
palette. Running it again updates the launcher. `dissonauro uninstall` removes
the launcher and the require line.

When the launcher and the binary are different versions, the overlay says so
on its message line.

For development, `make install` links `lua/dissonauro` from the checkout
instead (`install` then leaves that link alone); a launcher without
`version.lua` is `dev` and skips the version check.

Other targets:

```sh
make uninstall   # removes the link and the require line
make build       # builds ./bin/dissonauro
make test        # runs the launcher and the overlay in a throwaway Rex server,
                 # then install.sh and update against a local fake release
```

## Keys

| Key | Does |
| --- | --- |
| `ctrl+a` | open the overlay |
| `ctrl+a` `ctrl+a` | send a `ctrl+a` to the pane (start of line in a shell); `docs/overlay.md`, "Leader" |
| `?` (overlay root) | every key binding of the server's config and the app's, filterable; read only (`docs/overlay.md`, "Native keys") |
| `tab` (overlay root) | back to the place the last move left, on this server or another; `docs/overlay.md`, "Last place" |
| `` ` `` (overlay root) | toggle the tab's scratch shell float (`dz:scratch`); `docs/overlay.md`, "Scratch float" |
| command palette: "Managr" | the same, without a keyboard |

On touch devices, tap a row to run it (Rex passes taps as mouse events).

## Agent alerts

`dissonauro watch --start` runs a watcher on this server, in the background
(its output goes to `watch.log` in the state dir), that marks a pane's tab
unread in the app, and opens a small `dz:alert` float, when an agent turns
blocked; `--stop` ends it, `--status` says whether it runs and its pid. `--on blocked,done` alerts on more states. The overlay's
`w` row turns it on and off. Enter in the float goes to the pane (the float
stays on while more alerts wait), esc dismisses, and the float uses the
overlay's theme and icons (`docs/overlay.md`, "Agent alerts").

## Configure

```lua
require("dissonauro").setup({
  leader = "ctrl+a",                         -- opens the overlay
  overlay_bounds = { 0.15, 0.15, 0.7, 0.7 }, -- x, y, w, h as fractions of the tab
  icons = "nerd",                            -- Nerd Font icons; "plain" for UTF-8 symbols only
  theme = "macchiato",                       -- Catppuccin colours; "terminal" for the terminal's own
  style = "panel",                           -- framed panel; "bar" for a thin float along the bottom
  bar_height = 0.12,                         -- the bar's height as a fraction of the tab, 0.05 to 0.4
})
```

`style = "bar"` draws the overlay as a thin strip along the bottom of the tab,
with the screen's keys on its rows; navigatrs, prompts and the `?` sheet open
the panel (`docs/overlay.md`, "Bar style"). An older binary ignores it and draws
the framed panel in the bar's rows; `dissonauro update` brings the bar. The
bar is `bar_height` of the tab high.

The overlay draws Nerd Font icons by default. With a font that lacks them,
set `icons = "plain"` (the launcher then runs `dissonauro overlay --icons
plain`; `DZ_ICONS=plain` does the same when the flag is absent). The colours
are Catppuccin Macchiato by default; `theme = "terminal"` (or
`DZ_THEME=terminal`) uses the terminal's own colours instead.

## The overlay

`dissonauro overlay --target <block>` is a managr-style TUI that runs in a
float and acts on the target pane through the Rex API (`docs/overlay.md`).
The launcher (`dz_overlay`, on the leader) opens it with the target set to
the focused pane. If an overlay is open, the leader pressed in it focuses it (or
passes a `ctrl+a` through), and pressed from another pane it replaces it; its own
block comes from `$REX_BLOCK`. Run by hand, it needs a block id:

```sh
dissonauro overlay --target "$REX_BLOCK"
```

The root shows `session › tab › pane` of the target, then the `go to`,
`layers` and `tools` sections; a key opens a layer or runs an item. One-shot items close
the overlay (focusing the target), `↻` items keep it open. In every screen:
`esc` clears the filter, else goes back, else closes; `⌫` back; `ctrl+c`
close; `/` filter (`enter` keeps it, and in places, agents and search runs the row); `↑ ↓ pgup pgdn ctrl+d ctrl+u` or the
wheel scroll. On touch devices, tap a row to run it and tap the footer's
`esc back` or `ctrl+c close`. On the root, `/` searches every action and every
pane in one ranked list (`docs/overlay.md`, "Search").
`j` opens the places navigatr (`docs/navigatrs.md`): a tree of the sessions,
tabs and panes of this server and of every host in `rex hosts list` (or the
`DZ_HOSTS_FILE` lines), with each pane's agent state. `j` `k` move, `space`
`h` `l` `x` fold, `1`–`9` go to a session of this server, `enter` or a tap
jumps there, also on another server, through the app connected there under
the same label.
`a` opens the agents navigatr: every pane with an agent on those servers,
blocked first, then error, working, done, idle; `1`–`9` aim at a row, `enter`
or a tap jumps there. The `go to` rows hint the session count and the agents
by state (`◉1 ◐2`), read once when the overlay opens.
`s` opens the sessions layer: `h` creates a session on a host (the app's host
picker), `o` collapses the other sessions in the app's sidebar, and `[` `]`
(`{` `}` for tabs) move to the previous or next session (tab).
`s` `l` starts a session from a named layout in
`~/.config/dissonauro/layouts.json`, and `s` `S` saves this session as one
(`docs/layouts.md`).
Renames ask for the name (prefilled), closing a session asks y/n. Errors
show on the message line and the overlay stays open.

