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

The repo has no GitHub remote yet, so the server is the clone source over ssh
(a GitHub remote will replace it later).

On the server, in its checkout `~/coding/dissonauro` (needs `~/.local/bin` on
the login PATH):

```sh
make install-bin   # builds ./bin/dissonauro and installs it into ~/.local/bin
make install       # the launcher in the server's config, for iPad/iPhone
```

On each Mac with the app:

```sh
git clone agent@raphael:/home/agent/coding/dissonauro && cd dissonauro
make install       # links lua/dissonauro into ~/.config/rex and adds the require line
```

Then run "Reload Config" from the app's command palette: `make install` does
not reload the app's keys. To update a Mac, `git pull` in that clone and run
"Reload Config" again; the link means no reinstall.

Other targets:

```sh
make uninstall   # removes the link and the require line
make build       # builds ./bin/dissonauro
make test        # runs the launcher and the overlay in a throwaway Rex server
```

## Keys

| Key | Does |
| --- | --- |
| `ctrl+a` `space` | open the overlay |
| command palette: "Managr" | the same, without a keyboard |

On touch devices, tap a row to run it (Rex passes taps as mouse events).

## Configure

```lua
require("dissonauro").setup({
  leader = "ctrl+a > space",                 -- opens the overlay
  overlay_bounds = { 0.15, 0.15, 0.7, 0.7 }, -- x, y, w, h as fractions of the tab
})
```

## The overlay

`dissonauro overlay --target <block>` is a managr-style TUI that runs in a
float and acts on the target pane through the Rex API (`docs/overlay.md`).
The launcher (`dz_overlay`, on the leader) opens it with the target set to
the focused pane, or focuses the window's overlay if one is open; its own block
comes from `$REX_BLOCK`. Run by hand, it needs a block id:

```sh
dissonauro overlay --target "$REX_BLOCK"
```

The root shows `session › tab › pane` of the target, then the `layers` and
`tools` sections; a key opens a layer or runs an item. One-shot items close
the overlay (focusing the target), `↻` items keep it open. In every screen:
`esc` clears the filter, else goes back, else closes; `⌫` back; `ctrl+c`
close; `/` filter (`enter` keeps it); `↑ ↓ pgup pgdn ctrl+d ctrl+u` or the
wheel scroll. On touch devices, tap a row to run it and tap the footer's
`esc back` or `ctrl+c close`.
Renames ask for the name (prefilled), closing a session asks y/n. Errors
show on the message line and the overlay stays open.

