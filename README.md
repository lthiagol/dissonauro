# dissonauro

A layered keymap for [Rex](https://rex.dev), the idea of
[managr](../managr) adapted to what Rex has natively. Each layer is a Rex
**mode** and each item is one key. Tools such as lazygit open in **floating
panes** that you can toggle and that keep running when hidden.

The leader opens the overlay, a managr-style TUI (`dissonauro`, Go) in a
float; the Lua modes stay as a fast path on their own key.

## Install

Two parts: the `dissonauro` binary on the server that holds your sessions,
and the Lua module on the machine running the Rex app.

On the server, from the repo (needs `~/.local/bin` on the login PATH):

```sh
make install-bin   # builds ./bin/dissonauro and installs it into ~/.local/bin
```

Key bindings come from the config of the machine running the **Rex app**, not
from the server you are connected to. The app reads its own
`~/.config/rex/init.lua` even when the session is on a remote server. Actions
in that config still act on the remote session, because Rex sends their
`rex.session` and `rex.call` calls to the server that holds it (`ctx.server`).
So install on the machine with the app.

From a Mac whose app connects to a server where this repo lives, run this
again after every change, then run "Reload Config" in the app:

```sh
mkdir -p ~/.config/rex
rsync -a --delete agent@raphael:/home/agent/coding/dissonauro/lua/dissonauro/ ~/.config/rex/dissonauro/
grep -q -- '-- dissonauro$' ~/.config/rex/init.lua 2>/dev/null \
  || echo 'require("dissonauro").setup({}) -- dissonauro' >> ~/.config/rex/init.lua
```

On the machine with the repo:

```sh
make install     # links lua/dissonauro into ~/.config/rex and adds the require line (local app only)
make uninstall   # removes both
make build       # builds ./bin/dissonauro
make test        # runs the module and the overlay in a throwaway Rex server
```

## Keys

| Key | Does |
| --- | --- |
| `ctrl+a` `space` | open the overlay (see "The overlay") |
| `ctrl+a` `a` | enter the modes' root (below) |

In every layer of the modes:

| Key | Does |
| --- | --- |
| `esc` | go back one layer (at the root: close) |
| `ctrl+c` | close |
| `?` | show Rex's key hints for the layer |
| `space` | pick from the layer's items (at the root: from every layer) |

The root has these keys:

| Key | Does |
| --- | --- |
| `p` `t` `s` `f` | open the panes, tabs, sessions or floats layer |
| `j` | Go to Anything… |
| `a` | Activity… |
| `:` | Command Palette… |
| `g` `b` `y` `h` `d` | lazygit, btop, yazi, hunk or lazydocker in a floating pane, in the pane's directory |
| `G` `B` `Y` `H` `D` | the same tool in a split to the right |

Pressing a tool's key again while its float has focus minimizes it. The
program keeps running, and the next press brings it back as it was. In the
floats layer, `p` picks any float in the tab, minimized ones included.

Actions that repeat, such as moving focus, switching tabs or moving panes,
keep the layer open. One-shot actions such as split or close close it. Every
action is also in the command palette, under "Managr".

## Configure

```lua
require("dissonauro").setup({
  leader = "ctrl+a > space",                 -- opens the overlay
  modes_leader = "ctrl+a > a",              -- enters the modes' root
  overlay_bounds = { 0.15, 0.15, 0.7, 0.7 },
  float_bounds = { 0.05, 0.05, 0.9, 0.9 },   -- x, y, w, h as fractions of the tab
  extra_tools = {
    { key = "u", name = "gitui", cmd = { "gitui" } },
  },
  layers = {
    panes = { items = { { key = "c", title = "Clear", client = "com.superlogical.terminal.clear" } } },
    mine  = { key = "m", title = "Mine", items = {
      { key = "e", title = "Edit init.lua", run = function(ctx) --[[ ... ]] end },
    } },
  },
})
```

An item does one of these:

- `client = "action"`: runs a Rex app action (`rex -C <app> actions` lists them), with optional `args`.
- `run = function(ctx) end`: runs Lua on the server.
- `layer = "name"`: opens another layer.

Add `stay = true` to keep the layer open after the item runs. To turn a
default tool off, pass your own `tools` list.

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
close; `/` filter (`enter` keeps it); `↑ ↓ pgup pgdn ctrl+d ctrl+u` scroll.
Renames ask for the name (prefilled), closing a session asks y/n. Errors
show on the message line and the overlay stays open.

## How it maps to Rex

| managr (Herdr) | dissonauro (Rex) |
| --- | --- |
| A popup TUI that draws the layers | Rex modes (`rex.mode`, `exclusive`), with Rex's own key hints |
| Herdr chord shown next to each item | Key hints show the app action's own title |
| Places / agents navigatrs | For now, Rex's Go to Anything… and Activity… (`j`, `a`) |
| lazygit etc. in a popup that dies on close | Floating panes found again by label (`dz:<tool>`), so they survive a config reload |
| Inline value prompts | `rex.ui.pick` and `rex.ui.input`, drawn by the app |
