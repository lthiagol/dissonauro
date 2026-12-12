# Layouts

A layout is a named session template in a file: its tabs (Rex windows) with
their splits, the command and working directory of each pane, and floats.
`s` `l` in the overlay starts a session from one; `s` `S` saves the current
session as one.

## The file

`${XDG_CONFIG_HOME:-~/.config}/dissonauro/layouts.json` on the server the
overlay runs on (`DZ_LAYOUTS` names another file; tests use it). A missing
file has no layouts. The overlay reads it when the picker opens, when a layout
is started and when a session is saved; it is not kept between those.

```json
{
  "layouts": [
    {
      "name": "dev",
      "tabs": [
        {
          "name": "code",
          "layout": {
            "split": "right", "ratio": 0.6,
            "a": { "command": ["nvim"], "cwd": "~/src/app" },
            "b": {
              "split": "down",
              "a": { "label": "server", "cwd": "~/src/app" },
              "b": { "cwd": "~/src/app" }
            }
          },
          "floats": [
            { "bounds": [0.1, 0.1, 0.8, 0.8], "layout": { "label": "notes" } }
          ]
        },
        { "name": "logs", "layout": { "command": ["tail", "-f", "/var/log/app.log"] } }
      ]
    }
  ]
}
```

- **layout**: `name` (required, unique) and `tabs` (at least one).
- **tab**: `name` (the window's label, optional), `layout` (required, a node)
  and `floats` (optional).
- **float**: `bounds` as `[x, y, w, h]`, fractions of the tab (required), and
  `layout` (required, a node).
- **node** is a pane or a split.
  - A pane has `command` (an argument list, run instead of a shell), `cwd`
    and `label`, all optional. `~` in `cwd` is the server's home.
  - A split has `split` (`"right"`: `a` left of `b`; `"down"`: `a` above `b`),
    `a` and `b`, and `ratio` (the share `a` gets, above 0 and below 1; left
    out means 0.5). A split has no command, cwd or label of its own.
- An unknown key, a missing part or a bad value is an error: the file is not
  used until it is fixed, and the message names the file.

## Start a session: `s` `l`

- The picker lists the layouts with their tab count; `/` filters them.
- `enter` on a layout asks the session's name, prefilled with the layout's
  name. `enter` again creates the session and has the app show it. `esc`
  goes back to the picker.
- The session is one `session.create` with its tabs; each float is then added
  with `session.new_layer`. If a float fails, the new session is destroyed
  again and the error is shown: a session is never left half built. If the
  destroy fails too, the error says the session could not be removed, so the
  user closes it.
- A pane with no `cwd` starts in Rex's default directory, not the directory
  of the pane the overlay was opened from.
- Showing the new session needs the app, as the other session actions do
  (docs/overlay.md, "Session switching needs the app").

## Save a session: `s` `S`

Asks the layout's name, prefilled with the session's label. A layout of that
name is replaced in place; otherwise it is added at the end. The other layouts
are kept, and the file is written in one step. A layouts file that is a
symlink is written through: the link stays and its target changes.

Saved per pane: the split structure and ratios, the working directory, and,
when the pane runs a program other than a shell, that program's name (no
arguments: Rex does not report them, so a pane running `tail -f x` is saved as
`tail`). Read from Rex best effort: a pane that cannot be read is saved as a
plain shell.

Saved per tab: its layout, and its name when the tab was given one (Rex's
`Window …` names are not kept). Floats: their bounds and panes, but not
whether they are minimized, and not the overlay's own float or the agent
alerts float (`dz:alert`). A tool float (`dz:scratch`, `dz:<tool>`) keeps its
label, so its toggle finds the float again.

Not saved: environment, scrollback, and a pane's label when it is the default
`shell` or one the overlay gave (`dz:…`), except the label of a tool float.

## Errors

A file that cannot be read or checked shows one line on the message line,
naming the file and the problem (`~/.config/dissonauro/layouts.json: …`), and
the overlay stays open. Saving does not write over a file that cannot be read.
