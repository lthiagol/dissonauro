# Manual checks

What only a real Rex app on a device can show. One heading per unit; one line
per check: what to do, then what to expect.

## Leader ctrl+a (u13)

- Press `ctrl+a` alone on the Mac, iPad or iPhone: the overlay opens (no `space` needed).
- In a shell at a prompt, type a line, move the cursor away, then `ctrl+a` twice: the cursor jumps to the start of the line and the overlay does not stay open.
- Press `ctrl+a`, then `p`, then `ctrl+a`: a `^A` is typed into the pane and the overlay closes (docs/overlay.md, "Leader").

## Macchiato theme and breadcrumb (u12)

- Open the overlay on the Mac or iPad: the panel is dark blue-grey on every cell, keys mauve, headings blue.
- Over a light Rex theme the panel looks the same as over a dark one.
- Press `p`: the top border reads `dissonauro › panes`; `j` reads `dissonauro › places`; `a` reads `dissonauro › agents`; the root reads `dissonauro`.
- Make the float narrow: a long breadcrumb loses its left end to `…`, and the frame stays whole.
- In `panes`, the rows sit under the headings `split`, `move`, `size`, `pane`; `/` then `resize` leaves only `size`.
- In `a` (agents), a blocked agent's `◉` is red, working `◐` yellow, done `●` green, idle `○` grey.
- Tap a heading (`split`): nothing happens.
- With `setup{ theme = "terminal" }`, reload Rex config and reopen the overlay: the panel uses the terminal's own colours with no panel background.

## Native keys and the ? sheet (u14)

- Open the overlay and press `p`: `split right` ends with the key the server's config binds to split right (e.g. `⌘D` for `cmd+d`); `close pane` and `zoom / unzoom` end with theirs when bound; rows with no binding end with nothing.
- On the Mac, press `?` in the root: the app's own bindings read `(app)` after their keys (e.g. a Mac split right shows `⌘D  pane.split … (app)`). If no row reads `(app)`, the app's `client.keymap` answer has no bindings: say so (docs/overlay.md, "Native keys").
- On the Mac, `p` then `split right`: the row ends with the key the app binds to it (`⌘D`) when it has one; a row with no app binding and no server binding ends with nothing.
- Press `?` in the root: a list of every binding, under headings `Actions`, `Managr` and the other categories; the Managr row reads `⌃A  dz_overlay  Managr  (…/init.lua:…)`.
- In the `?` list, type `/` then `cmd`: only the `⌘` rows stay; `esc` clears the filter, `esc` again goes back to the root.
- Tap a row in the `?` list: nothing happens, and the list stays open.

## Coverage pass (u15)

Rows marked "app action, not checked in a sandbox" name app actions taken from the brief: their arguments are unverified until a device run.

- Panes `t` on a pane in a tab with other panes: the pane opens in a new tab and the old tab keeps the rest; the new tab holds that one pane, no empty shell.
- Panes `e` on a small pane beside a large one: the two swap places and the moved pane keeps focus. Press `e` on the large pane: nothing changes.
- Float a pane (panes `f`), then panes `u`: the pane returns to the tab, beside the largest pane.
- Floats `r` then `o` on a float: it moves up and down the stack, and the overlay stays on top after `r`.
- Floats `s`, then `c`, then `l` on a float: it becomes small, centered, then large.
- Floats `-` on a float: it minimizes; `f` then `1` brings it back.
- Floats `x` on a float: the float and its shell close.
- Floats `x` or `-` on a tiled pane: the message line says the pane is not in a float.
- Tabs `w`: the tab opens in a new window of the app (app action `client.tab.move_to_new_window`, no arguments assumed; an error line names what it wants).
- Hosts `c`: a picker lists the hosts, each as its label then its endpoint dimmed; type `/` and a part of a name, only that host stays; enter on a row: the app connects it and the overlay closes (app action `client.host.connect`).
- Hosts `c` with a tap on a row: the same as enter, the app connects that host.
- Hosts `d`, the same picker: the app disconnects the picked host (app action `client.host.disconnect`).
- Hosts `c` with no hosts in the list: the picker says `no hosts`; esc goes back to the hosts layer.
- Hosts `f`: the app asks which port to forward and the overlay closes (app action `client.host.forward_port`).
- Config `r` with a good config: the message line says `config reloaded` in green and the overlay stays open; any key clears it.
- Config `r` with a broken init.lua: the message line shows `config: …` in red and the overlay stays open.

## Fuzzy search (u16)

- Press `j`, then `/` and type `tl` (letters of a pane's name, not next to each other): the panes that match are one list, the top one under the cursor; the matched letters are in mauve, bold on Macchiato.
- Press `j`, `/` and type `zzz`: the message line is empty and the list says `nothing matches`; `esc` clears it and the tree is back with its folds.
- Press `/` on the root with nothing typed: the first row is `navigation › focus pane left`, then the other layers' items, the tools, then the panes; `esc` goes back to the root.
- Press `/`, type `split`, then `enter`: `split right` runs at once and the overlay closes with the target focused.
- Press `/`, type a pane's name, then `enter`: the overlay closes and the focus is on that pane (also on another device's server when its app is connected there).
- Press `/`, type `resize`, then `enter`: `resize left` (the top match) runs and the search stays open.
- Press `j`, `/`, type a pane's name, then `enter` with no second press: the overlay closes on that pane.
- Press `o`, `c`, `/`, type `wrk`: only `work` stays, its matched letters in mauve, bold; `enter` ends the typing, a second `enter` picks it.
- Press `p`, then `/` and type `pn`: `rename pane` is listed, `pn` matched in mauve bold; the section heading `pane` stays above it.
- Press `a` with a working and a blocked agent, then `/` and type the working one's title: it is the top row; `esc` clears the query and the blocked one is first again.
- With `setup{ theme = "terminal" }`: the matched letters use the terminal's own key colour, bold, with no panel background change.

## Last place and scratch float (u17)

- Press `ctrl+a`, `t`, `2` to go to tab 2, then `ctrl+a`, then `tab` in that tab: the overlay goes and the focus is back on the pane of tab 1 you came from.
- Press `ctrl+a` `tab` again: the focus is back on tab 2; each `tab` swaps the two places.
- Press `ctrl+a`, `j`, then pick a pane on the other server (its app connected there): the focus moves there. Then press `ctrl+a`, `tab` on that server: expect `no previous place`, since the move was recorded on the server the overlay ran on (docs/overlay.md, "Last place", limits).
- Press `ctrl+a`, then `` ` ``: a shell float opens over the tab, in the cwd of the pane you were on, and has focus.
- Press `ctrl+a`, then `` ` `` again with a pane outside the float as the target: the float disappears and that pane has focus; `ctrl+a` `` ` `` brings it back.
- The scratch float covers about 80% of the tab, centred.
- Close the shell in the scratch float with `exit`: the float goes with it; the next `` ` `` opens a new one.

## Layouts (u18)

- Put a layout in `~/.config/dissonauro/layouts.json` on the server (docs/layouts.md), open the overlay, press `s` then `l`: the picker lists its name with its tab count (`2 tabs`); `/` and a part of the name keeps only that row.
- Press `enter` on the layout: the session name asks, prefilled with the layout's name; `esc` goes back to the picker without creating anything.
- `enter` at the name: the app shows the new session with its tabs, splits, commands and floats, and the overlay closes.
- In the new session, the pane with a command runs it (`tail -f` shows its lines); a pane with a cwd starts in that directory.
- Press `s` then `S` in a session, type a name, `enter`: the message line says `saved layout <name>`, and the layout is in the picker on the next `s` `l`.
- Save the same name again: the layout is replaced in place, the other layouts stay.
- Break the file (a trailing comma), then `s` `l`: the message line names the file and the JSON error on one line, and the overlay stays open.
- The same picker and save work from the iPad and iPhone (taps pick a layout row; the name prompt takes keys).

## Hosts sync (u19)

- Run `dissonauro hosts sync` on a server with two others in its list: each line reads `synced` or `already in sync`, and the same servers appear under `j` in the overlay on the Mac or iPad.
- Press `s` then `h` in the overlay: the host picker lists the synced servers under their labels.
- Press `j` in the overlay on the device: each other server shows its sessions, not `unreachable` (the overlay reaches each by its endpoint).

## Bar style (u20)

- Put `style = "bar"` in `setup{ }`, reload the config, open the overlay on the iPhone: a thin strip along the bottom of the tab, a rule on top, the breadcrumb `dissonauro │` and keys under it, readable at phone width.
- On the root the keys fill the bar's rows; with `bar_height = 0.05` and reload the bar is short, its last row ends with `…  ? more`, and nothing is cut in the middle of a key.
- With `bar_height = 0.2` and reload the bar is about a fifth of the tab; press `j` then `esc`: the bar comes back at the same height, not the default.
- Tap `p panes` in the bar: the panes layer opens in the bar; tap `split right`: it runs and the overlay closes.
- Tap `? more` on a layer: the whole list shows in the panel; `esc` goes back to the bar on the same layer.
- Press `j`: the places navigatr opens in the panel, a framed float in the middle; `esc` gives the bar back.
- Tap `? more` on the root: the root's whole list shows in the panel (`go to`, `layers`, `tools`), footer `/ search`; `?` in it opens the keys sheet, `esc` gives the bar back.
- Press `s`, then `n`: the name prompt opens in the panel; `esc` cancels and the bar comes back.
- Config `r` with a broken init.lua: the message line shows in red across the whole strip; tap the strip: the message clears and the keys come back.
- Config `r` with a good init.lua: `config reloaded` shows across the strip; tap it: the note clears and nothing runs (no layer opens, no split under it).
- Put `style` back to `"panel"` (or remove it) and reload: the framed panel is back, at its own size.
- On the Mac the bar sits at the bottom of the tab and the panel in the middle, as on the iPhone.

## Agent alerts (u21)

- On the Mac, run `dissonauro watch --start` in a shell (or the overlay's `w` row): the root's `agent alerts` row reads `on`; `dissonauro watch --status` says `on (pid N)`.
- With an app showing the session, a pane whose agent turns blocked: its tab shows an unread mark in the app's tab bar.
- The same pane: a small float at the bottom right of the session's window reads `◉ <title> is blocked · enter go · esc dismiss`.
- Type in another pane while the float shows: the keys go to that pane, the float does not take the keyboard.
- Tap the float's line with one alert waiting: the app goes to the blocked pane, and the float closes.
- Two agents turn blocked while one float is open: the line reads `(+1)`; tapping it goes to the older pane, and the float stays open on the second alert (`◉ <title> is blocked`, no `(+N)`), not focused.
- Tap the float again: the app goes to the second pane, and the float closes.
- With `setup{ icons = "plain" }` the float's symbol is `◉`; with the default it is the Nerd Font glyph for blocked, as in the overlay's rows.
- With `setup{ theme = "terminal" }` the float has the terminal's own background; with the default it is painted in the Macchiato base colour across its whole width, as the overlay is.
- With the watcher running, the Rex app's session list on each device shows no watcher session: the watcher runs in the background, not as a session.
- Close the overlay (`ctrl+c`) with the watcher on: a pane that then turns blocked still opens the alert float.
- On a keyboard, press `esc` in the float: it closes, and a later alert opens a float again.
- In the overlay, tap the `agent alerts` row: the message line says `agent alerts off`, the row reads `off`; tap it again: `agent alerts on`.
- Turn the watcher off, block an agent: no float opens and no tab is marked.

## Fix A: typed query, bar root, root icons (review batch A)

- Press `/` on the root, type `split`, press `↓`: the cursor moves to the second row; `enter` runs that row (on the Mac, iPad and iPhone).
- Press `j`, `/`, type `e`, press `↓`, then `enter`: the second match is jumped to, not the first.
- Press `/` in a layer, type a letter, press `↓`: the list scrolls, as it did before; the cursor does not move (layers have none).
- With `style = "bar"`, tap `? more` on the root: the root fills the panel with `go to`, `layers` and `tools`, and the footer reads `/ search`; `?` shows the keys sheet; `esc` gives the bar back, and the overlay stays open.
- With the Nerd Font icons, the root's `tools` section shows a terminal glyph on `scratch` and a bell on `agent alerts`, and `go to` shows an arrow before `back`; with `setup{ icons = "plain" }` none of them shows.

## Review fixes B (fix-B)

- A layout with `cwd` `"~/…"` (docs/layouts.md): `s` `l` starts it; a pane's `pwd` is the folder under the server's home, not Rex's default directory.
- With this server listed in `rex hosts list` (under its own label): `j` shows this server once, as `local`; the hosts picker (`o` `c`) does not list this server.
- `dissonauro update --all` from the Mac: this server appears once in its output, as `local`.
- A session you named `dz-…` (not `dz-update-…`) is listed in `j` and in the `1`–`9` numbers of the sessions layer.
- Open the scratch float (`` ` ``), then `s` `S` to save the session as a layout; start that layout with `s` `l`: `` ` `` toggles the new session's scratch float.
- With the agent alerts float open when you save a layout, the saved layout has no float for it.

## Review fixes C (fix-C)

- On a server with no overlay moves yet: tap an alert float's line (the app goes to the blocked pane), then `ctrl+a` `tab` in the overlay: expect `no previous place`, not the float or the alert's pane.

## Review fixes D (fix-D)

- With `setup{ icons = "plain", theme = "terminal" }`, reload Rex config and reopen the overlay: plain symbols and the terminal's colours show, as before.
- Add a misspelt key, `setup{ lable = "x" }`, and run Reload Config: expect an error naming `lable` as an unknown setup option; remove it and reload to clear it.
