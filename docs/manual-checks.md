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
