# TODO

## `dissonauro hosts sync`

Places (`j`) and agents (`a`) see only the servers in the `rex hosts` list of
the server the overlay runs on. Each server keeps its own list, so N servers
mean N lists to keep in step by hand.

`dissonauro hosts sync` copies the hosts list of the machine it runs on to
every server in that list:

- Reach each host by its endpoint (`rex -S <endpoint>`, as `update --all` does
  now), one line of outcome per host: synced / unreachable / failed: <message>.
- On each host, set its `rex hosts` to the source list minus its own entry
  (a server never lists itself).
- Run only when the user runs it: it writes the user's hosts lists. Tests use
  `DZ_HOSTS_FILE` and sandbox servers, never a real list.
- Endpoints must reach the same server from every machine (Tailscale names
  do).
- Option: read the source with rex hosts list (the merged home list), as places does.

Chosen over a "home server" that every overlay asks for the list: no single
point of failure and no extra network hop when the overlay opens. The cost is
running one command after adding a server.

## Zellij-style prefix and menu

The idea: one prefix key summons dissonauro, which shows the next keys for
every Rex element, so nothing has to be remembered.

- **Leader `ctrl+a` alone** (default; `setup{ leader }` still sets it). No
  other binding on the server uses `ctrl+a`. `ctrl+a` inside the overlay
  writes a literal `ctrl+a` to the target pane and closes, so shells (start
  of line) and nested tmux/screen keep it.
  Cost: the float opens and closes for an instant.
- **Deeper layers:** a breadcrumb (`dissonauro › panes › resize`), keys grouped
  by section with icon and description. A coverage pass over `rex api list`
  and the app's actions so every Rex element has a home: panes (move, detach,
  float/unfloat, swap), floats (raise/lower, minimize, size presets), tabs
  (move to a new window), sessions, hosts (connect/disconnect via the app),
  config reload.
- **Catppuccin Macchiato** instead of the terminal's ANSI palette: keys mauve
  `#c6a0f6`, headings blue `#8aadf4`, text `#cad3f5`, dimmed overlay
  `#6e738d`, float background base `#24273a`; agent states blocked red
  `#ed8796`, working yellow `#eed49f`, done green `#a6da95`, idle overlay.
  `setup{ theme = "macchiato" | "terminal" }`, Macchiato by default.

## Learn Rex while using it

- **Native shortcut beside each action:** `split right  ⌘D`, from `rex keymap
  --json` (server) and the app's bindings (`rex -C <app> actions`), so the
  overlay teaches Rex's own keys.
- **`?` cheat sheet:** every live Rex binding, filterable (managr had it).

## Fuzzy search

- **Places (`j`):** `/` becomes fzf-style fuzzy matching over server, session,
  tab, pane title, label and agent (app, msg). While a query is typed, the tree
  flattens into a ranked list with the matched characters highlighted; `enter`
  jumps; clearing the query brings the tree back.
- **Everything from the root:** `/` on the root searches every action in every
  layer and every place in one ranked list ("go to anything"): an action row
  runs, a place row jumps.

## Layouts

Named session templates in a file (zellij-style): tabs, splits with ratios,
command and cwd per pane, floats. The sessions layer gets "new session from
layout" (a picker), built on `session.create`, which already accepts windows
with their layouts. Maybe "save this session as a layout" too.

## Last location and scratch float

- **`ctrl+a` `tab`:** back to the previous pane/tab/session, across servers
  (tmux's last-window). The overlay records each jump/switch it makes; Rex
  focus changes made outside it come from `rex events` if cheap enough.
- **Scratch float:** one key toggles a per-tab terminal float that is hidden
  and shown, never closed (label `dz:scratch`), like zellij's floating panes.
- Possible replacement for `last.json`: Rex's `focus_history.reverse` (not used yet).

## Bar style and agent alerts

- **Bar:** `setup{ style = "panel" | "bar" }`. The bar is a thin float at the
  bottom showing the next keys, zellij's status bar, so the screen stays
  visible.
- **Agent alerts:** a watcher on the server following `rex events` that
  notifies (flash, bell, or a small float) when an agent turns blocked. Runs
  apart from the overlay; the largest item here.

## Later

- Tag `v0.1.0` (when the user says so).
