# The overlay

A managr-style overlay for Rex: the leader opens a floating pane running our own
TUI, which draws the layers and runs actions through the Rex server's API.
Everything lives in that binary on the server; the Lua module
(`lua/dissonauro`) is only the launcher, so the copy on each app machine rarely
changes. The overlay works by keys and by taps (see Mouse).

## Shape

```
Rex app (Mac) ── its ~/.config/rex/init.lua ── lua/dissonauro (launcher)
     │ leader key: Lua action dz_overlay
     ▼
server holding the session ── session.new_layer: a float running
     `dissonauro overlay --target <block>`   (binary on that server's PATH)
     │
     └─ overlay ── `rex api call -s <target> METHOD JSON` ──▶ same server
```

- **Launcher.** The Lua action `dz_overlay` calls `rex.session.new_layer` with
  bounds `{0.15, 0.15, 0.7, 0.7}`, `focus = true`, one block of flavor
  `com.superlogical.terminal.shell`, label `dz:overlay`, options
  `{ command = { "dissonauro", "overlay", "--target", ctx.block_id, "--launcher-version", V } }`
  (V from `version.lua`, else `dev`; docs/distribution.md "Version check"),
  plus the env `DZ_ICONS=plain` only when `setup{ icons = "plain" }` and
  `DZ_THEME=terminal` only when `setup{ theme = "terminal" }`: env, not flags, so
  an older binary that does not know them still starts (no `shell` option: Rex
  runs the command through the account's login shell, so the program is found
  on the PATH its startup files set).
  `rex.session` calls go to the server that holds the session (`ctx.server`),
  so this works from the Mac config. If a `dz:overlay` float already exists in
  the window, the leader pressed in it focuses it (or passes a `ctrl+a`
  through, see Leader); pressed from another pane, it closes that float and
  opens one over this pane. `setup{ leader,
  overlay_bounds, style }` binds the leader (default `ctrl+a`) to it; the
  action is titled "Managr" (category "Managr"), so the command palette opens
  the overlay on devices without the leader. `setup` refuses an unknown option
  and a bad value with a one-line error, which the config reload shows. The
  module has nothing else: no Rex modes, no Lua tools, no pickers.
- **Binary.** `dissonauro` (Go, `cmd/dissonauro`), installed on the server
  with `make install-bin` into `~/.local/bin`, which must be on the login PATH
  of the server's account.
- **Talking to Rex.** The overlay shells out to the `rex` CLI:
  `rex api call -s <target-block-id> <method> '<json>'`. Passing a block id as
  `-s` selects the session holding it. The CLI finds the server by itself; it
  honours `REX_SERVER` (tests set it to a sandbox socket). One call is ~17 ms.
  The overlay's own block id is `$REX_BLOCK`.
- **Closing.** When the overlay's program exits, Rex closes its block and the
  float, and focus returns to the layer used before. Before exiting after an
  action that should leave focus on the target, call `session.focus_block`
  with the target.

## Leader

The default leader is `ctrl+a` alone. No binding on the server uses `ctrl+a`,
and none may. A `ctrl+a` pressed in the overlay is not a command: the overlay
types a literal `ctrl+a` (0x01) into the target pane and closes with the target
focused, so a shell's start of line and a nested tmux keep it. The cost is that
the float opens and closes at once.

The launcher sets `DZ_PASSTHROUGH=ctrl+a` in the float's environment only when
the leader is exactly `ctrl+a`; any other leader gets no pass-through. It is an
environment variable, not a flag, so a binary too old to know it still starts.

Rex's client may run the leader binding before the focused overlay gets the
key. Then the overlay sees nothing, and the leader fires with the overlay as
the focused block. The launcher then sends a `ctrl+a` key press to the
overlay's own block (`block.event`), so the overlay handles it as one it read
itself: it types the `ctrl+a` into its current target and closes. If the event
cannot be sent, the launcher only closes the overlay. Either way a `ctrl+a`
pressed in the overlay gives the same result, also after navigation has moved
the target.

The palette's "Managr" action, run while the overlay is focused, takes the same
path: with the default leader it also sends the `ctrl+a` to the overlay, which
types it into the target and closes.

A leader pressed from another pane, while an overlay is open, closes that
overlay and opens one over the new pane.

## The focus model

The overlay holds the keyboard; the **target** is the pane it acts on: the pane
focused when the leader was pressed (`--target`). Most API methods take block
ids, so splits, zoom, close, rename act on the target without touching focus.

- **Moving focus** (navigation `h j k l`) is done by geometry, not
  `session.focus_direction` (that moves from the focused block, which is the
  overlay). Find the neighbour of the target in the window's **tiled** layer
  from the layout rects, make it the new target, `session.focus_block` it, then
  `session.focus_block` the overlay's own block (`$REX_BLOCK`) again, so the
  layout shows the move and the keyboard stays with the overlay. On close the
  target gets focus.
- **Swapping** (`H J K L`): `session.swap_blocks` target ↔ neighbour; the target
  stays the same block (it moved).
- **Resizing** (panes `h j k l`): find the innermost split around the target in
  that axis, call `session.resize_pane` with one block from each side and the
  split's ratio ±0.05 (clamped to 0.1–0.9). `h`/`k` move the border so the
  target shrinks/grows toward left/up the way tmux does: `l` grows the left
  side (ratio up), `h` ratio down; `j` ratio up, `k` ratio down.
- **Switching tab or session** hides the overlay's own tab, so those actions
  close the overlay (managr did the same: a popup must not stay where the user
  no longer is).

### Session switching needs the app

The server cannot change which session an app shows. Switching session (and
showing a newly created one) goes through the app: find the session's attached
clients with `session.list_clients`, take the first of kind `app`, and run
`rex -C <client_id> do session.select session_id=<id>`. That needs Remote
Control on in the app; on failure, show the CLI's error message in the
overlay's message line and stay open. `session.previous`, `session.next`,
`session.new.on_host` and `session.collapse_others` take the same route.

## Layers and keys

Managr's vocabulary, on Rex's terms (a Herdr *workspace* is a Rex
**session**, a *tab* is a Rex **window**). One-shot actions close the overlay;
**repeat** ones keep it open.

| layer | key | does | API | |
|---|---|---|---|---|
| root | `?` | every binding of Rex's keymap, filterable, read only (see Native keys) | `client.keymap` | |
| | `j` | places navigatr (`go to` section, above `layers`, hint `N sessions`): every server's sessions, tabs and panes; `enter` / tap jumps there | see docs/navigatrs.md | |
| | `a` | agents navigatr (`go to`, hint the agents by state, `◉1 ◐2`): every pane with an agent on every server, most urgent first; `enter` / tap jumps there | see docs/navigatrs.md | |
| | `/` | search: every action of every layer and tool, and every pane, in one ranked list; `enter` / tap runs an action or jumps to a pane | see Search | |
| | `tab` | last place: back to the pane the last move left, on any server (see Last place); also a `go to` row | `Jump`, as the navigatrs do | closes |
| | `` ` `` | scratch float: toggle the tab's shell float (see Scratch float); also a `tools` row | `new_layer`, `set_layer_state` | closes |
| | `w` | agent alerts, on or off (see Agent alerts); a `tools` row whose hint says which | `watch --start` / `--stop` (the watcher's background process) | repeat |
| | `l` `b` `y` `h` `d` | lazygit, btop, yazi, `hunk diff`, lazydocker as a toggled float | see Tools | |
| | `L` `B` `Y` `H` `D` | the same in a split to the right of the target | `session.new_split` | |
| | `n` | navigation layer | | |
| | `p` | panes layer | | |
| | `s` | sessions layer (managr's "workspaces") | | |
| | `t` | tabs layer | | |
| | `f` | floats layer | | |
| | `o` | hosts layer (connect, disconnect, forward a port) | app `client.host.*` via `rex -C … do` | |
| | `c` | config layer (reload config) | `server.config_reload` | |
| hosts | `c` | connect a host: pick it from the hosts list (see below) | app `client.host.connect host=` via `rex -C … do` | closes |
| | `d` | disconnect a host: pick it from the hosts list | app `client.host.disconnect host=` via `rex -C … do` | closes |
| | `f` | forward a port (the app asks) | app `client.host.forward_port` via `rex -C … do` | closes |
| config | `r` | reload the config file: a clean reload says so, a problem stays on the message line | `server.config_reload` | repeat |
| navigation | `h` `j` `k` `l` | focus pane left/down/up/right | geometry + `focus_block` | repeat |
| | `H` `J` `K` `L` | swap pane with the one left/down/up/right | `swap_blocks` | repeat |
| | `[` / `]` | previous / next session | app `session.previous` / `session.next` via `rex -C … do` | closes |
| | `{` / `}` | previous / next tab | `focus_previous_window` / `focus_next_window` | closes |
| panes | `v` | split right | `new_split` anchor target, horizontal, after, shell in target's cwd | |
| | `s` | split down | same, vertical | |
| | `x` | close pane | `block.close` | |
| | `z` | zoom / unzoom | `zoom_block` | |
| | `n` | rename pane (asks) | `set_block_label` | |
| | `c` | clear pane | `block.method` `clear` | |
| | `f` | float this pane, at the bounds new floats get | `float_block` | |
| | `t` | move to a new tab: the pane goes into a new window beside a shell, which then closes | `new_window`, `move_block`, `block.close` | |
| | `e` | swap with the largest pane (nothing when it is one of the largest) | `swap_blocks` | |
| | `u` | unfloat: move a float back into the tab beside the largest pane | `move_block` | |
| | `h` `j` `k` `l` | resize | `resize_pane` | repeat |
| sessions | `n` | new session (asks a name), then show it | `session.create` + app `session.select` | |
| | `h` | new session on a host (the app's host picker, which shows it) | app `session.new.on_host` via `rex -C … do` | closes |
| | `r` | rename session (asks) | `session.set_label` | |
| | `o` | collapse other sessions in the app's sidebar, this one stays open | app `session.collapse_others session_id=<this session>` via `rex -C … do` | closes |
| | `x` | close session (asks y/n) | `session.destroy` | |
| | `l` | new session from a layout: pick it, then its name (docs/layouts.md) | `session.create`, `session.new_layer` + app `session.select` via `rex -C … do` | closes |
| | `S` | save this session as a layout (asks the name, docs/layouts.md) | `session.view`, `block.method` `process`; writes the layouts file | |
| | `1`–`9` | show session N (in `session.list` order, update's `dz-update-…` sessions left out) | app `session.select` | |
| tabs | `n` | new tab, shell in target's cwd | `new_window` | |
| | `r` | rename tab (asks) | `set_window_label` | |
| | `x` | close tab | `close_window` | |
| | `<` / `>` | move tab back / forward | `move_window` | repeat |
| | `w` | move tab to a new app window | app `client.tab.move_to_new_window` via `rex -C … do` | closes |
| | `1`–`9` | go to tab N | `focus_window` | closes |
| floats | `n` | new floating shell in target's cwd | `new_layer` | |
| | `p` | float this pane, at the bounds new floats get | `float_block` | |
| | `r` | raise this float, the overlay stays on top | `raise_layer` | repeat |
| | `o` | lower this float | `lower_layer` | repeat |
| | `-` | minimize this float, or restore it when minimized | `set_layer_state` | |
| | `x` | close this float and every block in it | `close_layer` | |
| | `s` `c` `l` | size this float small (0.3, 0.3, 0.4, 0.4), centered (0.15, 0.15, 0.7, 0.7) or large (0.05, 0.05, 0.9, 0.9) | `resize_layer` | |
| | `m` | minimize every float of the tab (not the overlay) | `set_layer_state` | |
| | `1`–`9` | show float N of the tab (minimized ones too) | `set_layer_state` normal + focus | |

Every layer: `esc` clears the filter, else goes back, else closes; `⌫` back;
`ctrl+c` close; `/` filter (ranked, see Filters); `↑ ↓ pgup pgdn ctrl+d ctrl+u` scroll.

"This float" in the floats layer is the float holding the target; on a tiled
pane those actions say so and do nothing. Unfloat (panes `u`) and the float
actions never touch the overlay's own float.

Layouts: `s` `l` opens the layout picker over the layouts file, the same
picker as the hosts (`/` filters, `enter` or a tap picks, `esc` goes back);
the name the session gets is asked after the pick. docs/layouts.md has the file
format and what a save keeps.

Hosts: `c` and `d` open the host picker: the hosts the places navigatr reads
(`DZ_HOSTS_FILE`, else `rex hosts list`), read when it opens. A row is the
host's label, then its endpoint dimmed. `/` filters the hosts fuzzily, ranked
as the places are (Filters). `enter` or a tap picks the row (the app acts on
the label), `esc` goes back to the layer. Nothing runs until a row is picked.
No hosts says `no hosts`; a list that cannot be read shows its error on the
message line; an error from the app shows there too, with the picker open.
`f` asks the app for the port (the overlay closes).

Config reload (`c` `r`) calls `server.config_reload`, as `rex config reload`
does. A clean reload says `config reloaded` on the message line in the info
colour and the overlay stays open; the next key clears the note. A problem in
the config file is an error on the message line, the overlay stays open too.

Not in the table: detaching a pane (`session.detach_block`). A detached block
is in no window, so the overlay has no target to bring it back with; it stays
out of the layers until a way to pick it exists.

"The target's cwd" is `block.method` `process` → `foreground.cwd`
(fall back to `child.cwd`, then nothing). If that call fails, the action still
runs, in Rex's default directory, and the error is not shown: a split or new
tab is never refused over its cwd. This is the one error the overlay does not
report.

### Tools

A tool is a float labelled `dz:<name>`, found again by that label. Pressing its key: no float in the target's
window → `new_layer` (bounds `{0.05,0.05,0.9,0.9}`, focus, command the tool's
argv, cwd the target's) ; a minimized one → `set_layer_state` normal + focus;
a visible one → focus it. The overlay then exits without refocusing the target.
A tool whose program is not on the overlay's PATH (`exec.LookPath`) is not
listed (the overlay runs on the same machine as the tool).

### Last place

The overlay records each move it makes in `last.json`, in the state directory
of the server it runs on: `$DZ_STATE_DIR`, else `$XDG_STATE_HOME/dissonauro`,
else `~/.local/state/dissonauro`. The file holds two places, the one the move
left and the one it arrived at, each as `server` (label, `local` for this
server), `endpoint` (the `-S` value, empty for this server), `session_id`,
`block_id` and `time`. The file is replaced in one step (a temp file, renamed).

- Recorded: jumps (places, agents, search), focus moves (`h` `j` `k` `l`), tab
  switches (`{` `}` and `1`–`9` in tabs), session switches (`1`–`9`, a new
  session). Not recorded: `[` `]` (the app picks the session), new tabs,
  splits, floats and closes, a move to the pane already shown, and an alert
  float's jump (Agent alerts).
- `tab` (root) is a jump to the first of the two places, through the same
  `Jump` as the navigatrs, so it can land on another server. The move back is
  recorded as well, so a second `tab` goes forward again. The root's `go to`
  section has a `tab` row, `back`, whose hint is the name of that pane when the
  overlay has read it; a tap on the row does what `tab` does.
- No places yet: `no previous place`. The place has closed (its session or
  pane is gone): `previous place is gone`. Both stay open. A server that does
  not answer says so as usual.
- A state dir that cannot be written is checked at start: the message line
  then says `could not save the last place, so it is off for this run: …`, and
  the overlay runs with history off (`tab` says `no previous place`). A write
  that fails later turns history off for the rest of the run; the move still
  closes as it would have. A place that cannot be read after a move is not
  recorded, and the move still closes as it would have.
- Limits: each server keeps its own file, written by the overlay that makes
  the move. A jump to another server is recorded on the server it left, so
  `tab` works within the server whose overlay made the move (it may go back to
  another server's place); on the server it went to, `tab` has nothing from
  that move to go back to. Rex focus changes made outside the overlay are not
  tracked.

### Scratch float

`` ` `` (root) toggles a shell float of the target's tab, labelled `dz:scratch`,
in the target's cwd, at bounds `{0.1, 0.1, 0.8, 0.8}`:

- none: it opens and takes focus; the overlay goes.
- shown: it is minimized and the target takes focus back; the overlay goes.
  If the target is the float itself, it is minimized and nothing is focused:
  Rex picks what has focus.
- minimized: it is restored and takes focus; the overlay goes.

The root's `tools` section has a `` ` `` row, `scratch`, that does the same.

The overlay never closes it: a shell that exits is for the shell to close.

### Agent alerts

`dissonauro watch` on a server tells you when an agent turns blocked. A
watcher follows `rex events --all --json`; when a pane's program status (OSC
7501, the agents navigatr's state) changes into a watched state, it does two
things:

- **The tab is unread** in the app that shows the session: `rex -C <app> do
  client.tab.unread block_id=<pane>`. No app shows the session: nothing is
  marked, and that is not an error. A failed mark is logged on the watcher's
  session.
- **An alert float** `dz:alert` opens in the session's active window, small at
  the bottom right, not focused (the keyboard stays where it was; tap it to go
  to it). One line: `◉ <title> is blocked · enter go · esc dismiss`, the
  state's symbol from the overlay's icon set, the pane's title (else its app).
  `enter` jumps to the pane the way the navigatrs do (`Jump`) and takes that
  alert off the queue. The jump is not recorded in the last place, so `tab`
  in the overlay still goes back to the place the last overlay move left;
  `esc` dismisses every alert of the session and closes the float. An alert
  that arrives while the float is open joins its queue, shown as `(+N)`. A
  session has at most one alert float. When enter jumps with alerts still
  queued, the float stays open in its window on the next one and
  does not take the keyboard back; it closes when the queue is empty. The float
  draws with the overlay's palette, painted with its base colour as the overlay
  is.

The alerts are the changes, not the states: a pane alerts once when it turns
blocked, again only after it has turned into another state, and a repeat of
blocked alerts nothing. Only transitions after the watcher started alert, so a
pane already blocked when it starts is not announced. The watched states are
`blocked` by default; `dissonauro watch --on blocked,done` (any of blocked,
error, working, done, idle).

- **Running it.** `dissonauro watch --start` starts the watcher on this server
  as a background process in a session of its own, with no terminal, so it is
  not a Rex session and shows in no app. It keeps the server's `REX_SERVER`
  (idempotent: a watcher that runs is left alone). Its stdout and stderr are
  appended to `watch.log` in the state dir; a log over 1 MiB is emptied at the
  next start. `--stop` sends SIGTERM to the pid the lock file names, and only
  when that pid is a `dissonauro watch` (anything else is refused, never
  signalled), then waits up to 3 s for the lock to free. `--status` says `on (pid N)`
  or `off`. The root's `w` row starts and stops it and shows the
  state. `dissonauro watch` alone runs it in the foreground, for a terminal of
  your own; SIGTERM ends it, as it ends the `rex events` it follows.
- **Look.** The overlay starts the watcher with its own theme and icon set
  (`--theme T --icons I`, the names the overlay runs with), the watcher passes
  them to each alert float, and the float draws with them. `dissonauro watch`
  and `dissonauro alert` take the same flags (else `DZ_THEME`, `DZ_ICONS`, then
  macchiato and nerd).
- **Hidden.** Update's `dz-update-…` sessions are not listed by the navigatrs,
  the search, the session counts or the `1`–`9` numbers (docs/navigatrs.md,
  "Where the data comes from"). The watcher has no session to hide.
- **One per server.** The watcher holds a lock file (`watch.lock`) in the
  state dir (where `last.json` is), and writes its pid into it, so a second
  one exits with "already on". The row reads the lock too: a watcher that died
  leaves it `off`.
- **Queues.** Each session's queued alerts are one file in `alerts/` of the
  state dir. The watcher adds to it and the float takes from it; both hold a
  lock file beside it.
- **Other servers.** A watcher follows its own server's events only. Start one
  on each server whose agents should alert.
- **Rex.** The watcher's calls go to the server it runs on (`REX_SERVER` when
  set, the default otherwise). Each call gives up after 3 s, and every call
  ends at SIGTERM, so a server that stops answering does not hold the watcher
  up. If `rex events` stops (the server went away), it waits five seconds and
  follows again; each failure while the server stays away doubles the wait, up
  to a minute. The server is back once a run of `rex events` lasts five
  seconds. `watch.log` gets the first failure, the recovery, and one line an
  hour while the server is still away: not one line per try.

## Filters

Every `/` filter matches with `internal/fuzzy`, fzf-style: the query's
characters must occur in the text in order, not next to each other. Case is
ignored unless the query has a capital letter. A match scores higher for
characters that follow each other, for characters that start a word (after a
space, `/`, `-`, `_` or `›`) and for the text's first character; gaps cost.

- A layer: the rows that match keep their sections, and are ranked within
  each section. A heading is drawn only over the rows that match.
- The places navigatr and the agents navigatr: ranked as one list
  (docs/navigatrs.md, "Filters").
- The root: `/` is the search (below), not a filter of the root's sections.
- The host picker: ranked the same way, its rows the label then the endpoint
  (see Hosts). Its `enter` only ends the typing; a second `enter` picks.

In the places and agents rows the matched characters are drawn in the key
colour, bold.

## Search

`/` on the root opens one list: every action of every layer and of the tools,
each as `layer › description` with the keys of its Rex action dimmed (the
layer's icon), then every pane of every server, each as its name then
`server › session › tab` (the pane icon). The list is ranked by the query;
with no query it is in that order. The panes are the root's read of every
server, taken when the overlay opened (docs/navigatrs.md, "Root"): a server
that answers after `/` joins the list.

While the query is typed, `↑` `↓` (or `ctrl+p` `ctrl+n`) move the cursor to the
row above or below; `pgup` `pgdn` scroll. `enter`, while the query is typed or
after, runs the cursor's row, or a tap does: an action runs as its key does (an
item that asks, asks; a `↻` item keeps the search open), a pane jumps there as
in places.
`esc` clears the query, else goes back to the root.

## Native keys

Rex's own keys beside the overlay's actions. An item whose Rex action exists
names it (`Native` in `internal/layers`: `pane.split` with `direction` right or
down, `pane.close`, `pane.zoom`). Its row ends with the keys of the first
binding of that action in the keymap, top of the stack first, drawn as a Mac
draws them (`⌘D`, `⇧⌘D`, `⌃A`). A binding that only works in a mode does not
count. An item with no such binding, or no Rex action, shows nothing.

- The server's keymap is `client.keymap`, the answer of `rex keymap --json`. It
  is read once, in the background, when the overlay opens: rows show no key
  until it answers. It holds only the bindings of the server's init.lua, none
  of the Rex apps' own shortcuts, so most rows show no key today.
- The launcher adds the app's keymap. It runs inside the device's app, so when
  it opens the overlay it calls `client.keymap` itself, and passes its bindings
  and the actions they name (name, title, category only) as compact JSON in
  `DZ_KEYMAP`, when the answer has bindings and the JSON is at most 64 KiB. The overlay merges those bindings first, source `app`; a server
  binding with the same keys and action is left out. Without `DZ_KEYMAP`, or
  with JSON that is not a keymap, the overlay shows the server's keys and says
  nothing. Whether the app's own shortcuts are in that answer is unknown until
  a Mac test (docs/manual-checks.md, u14).
- `?` in the root opens the sheet: every binding of the keymap, grouped under
  its action's category (`Actions` when it has none), each row
  `keys  action  title  (source)`. `/` filters it (the keys as Rex spells them
  too, so `cmd` finds the `⌘` rows). Scrolling works. The sheet runs nothing:
  its keys do nothing but scroll, filter and go back (`esc`, `⌫`), and a tap
  does nothing. `ctrl+c` closes. A binding's source is `app` for the app's
  bindings, else where init.lua sets it (`init.lua:6`).
- A failed read leaves the rows without keys, and its error is shown when `?`
  opens. The app's keys still show then.

## Mouse

Rex passes touch to the terminal as mouse events, so on an iPad or iPhone a tap
is enough. The overlay turns on mouse reporting (cell motion: clicks and the
wheel).

- A left click, acted on at release, on a row does what the row's key does:
  on the root a layer row opens the layer, the `places` and `agents` rows open
  their navigatr, and a tool row toggles the tool's
  float (the split stays on the shifted key); in a layer it runs the item
  (asking first if the item asks); a row of the host picker picks that host.
- The wheel scrolls the list a row at a time.
- The footer's parts are clickable and do what their key does (`esc back` /
  `esc close`, `⌫ back`, `/ filter` (`/ search` on the root), `ctrl+c close`).
- Clicks on blank space, headings, the context line and the borders do
  nothing. In the input prompt and the y/n confirm, clicks do nothing: keys
  only.

Hit-testing uses the lines the renderer drew (same scroll offset, filter and
frame), so a tap hits what is on screen.

## The look

Managr's, as in `../managr/docs/screenshots/*.svg` and
`../managr/docs/design.md` ("The overlay and its keyspace", "Scroll and
filter", "The root's context line"): a rounded frame (`╭─╮│╰╯`) filling the
float. The top border carries the breadcrumb, the path of the screen:
`╭─ dissonauro › panes ──╮`; the root is `dissonauro`, the navigatrs
`dissonauro › places` and `dissonauro › agents`. A path too long for the frame
loses its left end to a `…`. On the root a context line `session › tab › pane`
of the target; then sections (`go to`, `layers`, `tools`) whose rows are
`key  label  hint` in aligned columns, the key in the accent colour, the hint
dimmed. In a layer the rows are `key  description`, repeatable ones marked
(e.g. `↻`), grouped under a heading per section (panes: `split`, `move`,
`size`, `pane`), the sections in the order their first item has in the table;
a heading is drawn only over rows that match the filter, and the rows that
match are ranked within it (Filters). A footer names the
keys that work on this screen (`esc back · / filter · ctrl+c close`); a
message line for errors; the position (`12/44`) in the bottom border when the
list scrolls.

Colours come from a palette (`internal/theme`), by role: key, accent (the
target's underline and the breadcrumb), heading, text, dim (hints and
footer), border (the frame), error (the message line), info (a note on the
message line, such as config reloaded), base (the float's
background), and the agent states (the state symbol: blocked, error, working,
done, idle). The UI asks a role, never a colour.

- **Macchiato** (the default): Catppuccin Macchiato. The float is painted
  with its base colour in every cell, frame and blank space included, so it
  looks the same over any terminal theme.
- **Terminal** (`--theme terminal`, else `$DZ_THEME`; the flag wins; another
  value is a one-line error): the terminal's own ANSI colours 0–15, so the Rex
  theme applies, and no background is painted. This is the look before
  palettes.

The launcher sets `DZ_THEME=terminal` only when `setup{ theme = "terminal" }`
(default `"macchiato"`; another value is a setup error). The root's agent tally
(`◉1 ◐2`) is dimmed; the states are coloured where a row names one.

## Bar style

`setup{ style = "bar" }` (default `"panel"`) draws the overlay as a thin float
along the bottom of the tab instead of the framed panel. The launcher passes
it as `DZ_STYLE=bar` in the float's environment, with `DZ_BAR_BOUNDS` (the
bar's bounds as `x,y,w,h`), so an older binary still starts: it ignores the
variables and draws the framed panel in the bar's bounds, a few rows high,
until `dissonauro update`. The binary's `--style panel|bar` (else `DZ_STYLE`)
is for running it by hand; without `DZ_BAR_BOUNDS` the bar is the bottom 0.12
of the tab.

- **Shape.** A rule across the top, then the breadcrumb and the screen's keys
  on the rows under it: `dissonauro › panes │ v split right · s split down …
  ? more`. Each key is one segment (`key label`); a segment never splits, and
  the ones that do not fit go to the next row. What does not fit on the last
  row ends it with `…  ? more`. The keys are the screen's own (the root's
  search, go to, layers and tools; a layer's items, narrowed by its `/`
  filter). Split variants of the tools are not on the bar; the `?` sheet has
  them. A tap on a segment does what its key does.
- **Rows.** The bar draws as many rows of keys as its float has: a rule and
  the keys, or with one row, the breadcrumb and keys with no rule. Zero rows
  draw nothing. The overlay does not resize the bar to fit its rows; the float
  is the launcher's bounds.
- **The panel instead.** A navigatr (places, agents, search), a prompt or
  confirm, the `?` sheet, and a layer's full list take the panel. On the root
  `?` (the `? more` mark) opens the root's whole list in the panel; in the
  panel `?` opens the keys sheet. On a layer `?` (the `? more` mark) opens the
  layer's whole list in the panel. `esc` goes back to the bar on the same
  screen (the root's panel too, not the overlay's close).
  The overlay resizes its own float (`session.resize_layer`) to the panel's
  bounds while the panel shows, and back to the bar's bounds (`DZ_BAR_BOUNDS`)
  when the screen returns.
- **Messages.** While a message is on the message line it takes the rows, in
  full width, in its colour; the breadcrumb and keys come back when it clears.
  A tap on the bar clears the message or note and runs nothing, so the keys
  under it are not run by accident. Keys still work while it shows.
- **Size.** `bar_height` (default `0.12`, from `0.05` to `0.4`) is the bar's
  height as a fraction of the tab. The launcher opens the float at the bottom
  at that height, and `overlay_bounds` does not apply. The binary gets the same
  bounds as `DZ_BAR_BOUNDS`, so the bar goes back to them after the panel.
  Rex rounds the float's rows, so the keys follow the rows the float has.

## Icons

The overlay draws Nerd Font icons by default (one cell wide, followed by one
space): root rows (places, agents and each layer), tools, places tree rows
(server, session, tab, pane, float pane) and agent states. `--icons plain`
(else `$DZ_ICONS`; the flag wins; any other value is a one-line error) draws
the plain set instead: agent state symbols only, no icon elsewhere, the look
before icons. The launcher sets `DZ_ICONS=plain` when
`setup{ icons = "plain" }` (default `"nerd"`; another value is a setup error).
Every symbol comes from `internal/icons`, one table with each glyph's nf- name.

## Code layout

```
cmd/dissonauro/main.go       subcommands: overlay --target B [--icons nerd|plain] [--theme macchiato|terminal] ; watch [--on …] [--theme T] [--icons I] [--start|--stop|--status] ; alert (the float) [--theme T] [--icons I] ; version
internal/rex/                Client interface + CLI implementation (exec `rex`)
internal/view/               session.view types, tree walk, geometry (neighbour, split around a block)
internal/actions/            one func per action, over rex.Client; returns what the UI does next
internal/ui/                 bubbletea model, rendering, filter, scroll, input prompt
internal/keys/               Rex's keymap (client.keymap): bindings, actions, Mac glyphs
internal/layers/             the layer and item table above (data, not code paths)
internal/fuzzy/              the matcher of every filter: fzf-style, scores and matched positions
internal/places/             reads every server into servers › sessions › tabs › panes (no UI)
internal/icons/              every symbol drawn, one table, two sets (Nerd, Plain)
internal/history/            the last two places the overlay moved between (tab), one file on the server
internal/layouts/            the layouts file: named session templates, read, checked and written
internal/watch/              agent alerts: follows rex events, the transitions, the queues, the lock, the watcher's session
internal/alert/              the alert float: one line for the oldest alert of its session
internal/theme/              every colour drawn, one table by role, two palettes (Macchiato, Terminal)
```

Go 1.27, `github.com/charmbracelet/bubbletea` v1, `lipgloss` v1, `bubbles` v1
(in the module cache: no network needed). Tests: `go test ./...` with a fake
`rex.Client` recording calls; geometry from real `session.view` JSON fixtures.
`go vet ./...` clean, `gofmt` clean.
