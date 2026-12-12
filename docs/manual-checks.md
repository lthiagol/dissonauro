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
