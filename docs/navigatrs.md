# The navigatrs

Two lists in the overlay for moving around, as in managr (`../managr/README.md`
"Places" and "Agents", `../managr/docs/design.md` "The navigatrs"), on Rex's
terms: they span **every server** the overlay can reach, not only the one it
runs on.

## Where the data comes from

The overlay runs on the server that holds the target. It reads:

- **Servers.** This server (no `-S`), then each host in this server's
  `rex hosts list --json` (read only), reached with `rex -S <label>`.
  `DZ_HOSTS_FILE` (`label endpoint` lines, `-S <endpoint>`) replaces that
  list, as for `update --all`; reuse that code. Tests use it: the hosts list is
  the user's own and is never written.
- **Per server:** `session.list` → for each session `session.view` (windows,
  their labels and order, layers, blocks, `active_window_id`,
  `focused_block_id`) → for each block in it, two `block.method` calls:
  `program_status` (`records[]`: `state` working/blocked/done/idle/error,
  `app`, `msg`) and `title` (`title`). The first record is the pane's agent;
  no records means no agent.
- Calls run in parallel (at most 8 at a time per server) with a 3 s timeout
  per call. A server that does not answer `session.list` within the timeout is
  shown as one row `<label>  unreachable` (dimmed) and the others still show.
  A failed `program_status` or `title` just leaves that field empty.
- Each server is read in its own bubbletea command, so the list draws this
  server first and the others as they arrive (a `loading…` row per server
  until then). The cursor never jumps because a server arrived.
- The overlay's own block (`$REX_BLOCK`, label `dz:overlay`) is never listed.
  Tool floats (`dz:<tool>`) and other floats are, under their tab, marked as
  floats.

The data is read every time a navigatr opens (and on the root, see Root), never
cached across opens.

## Places: `j`

A tree: server › session › tab › pane.

- The server level is drawn only when there is more than one server; this
  server is drawn as `local`.
- A pane row: its title (else its block label), the agent's state symbol (in
  the state's colour) and app when it has one (`claude-code`), dimmed. A tab with one pane shares that
  pane's row (`tab · title`). A session with one tab is drawn without the tab
  row.
- The target pane's name is underlined in the accent colour, and the cursor
  starts on it.
- A session counts its agents by state, urgent first (`◉1 ◐2`: one blocked,
  two working). A folded tab or server does the same.

| key | does |
|---|---|
| `j` `k`, `↑` `↓` | move between panes; an open server/session/tab is a heading the cursor skips, a folded one is a stop |
| `1`–`9` | go to session N of this server (its active pane), numbered in `session.list` order whatever is folded or filtered; a session that could not be read says `could not read session N: <error>` |
| `enter` / tap | jump there; on a session or tab heading, jump to its active pane (in the target's window, the target); a session with no pane says `could not read session <label> on <server>: <error>` or `session <label> has no panes`; on a server row, fold or open it |
| `space` | fold or open what the cursor is in |
| `x` | fold every session, or open everything when all are folded |
| `h` `←` / `l` `→` | fold what the cursor is in / open a folded row |
| `/` | filter (title, label, app, session, tab, server); every fold opens while filtering |

Common keys as in every screen (`esc`, `⌫`, `ctrl+c`, scroll, footer taps).
Rearranging (managr's `r`) is not part of this step.

### Jumping

To pane P in session S on server H:

1. Find the device the user is on: the app client attached to the overlay's
   own session (`session.list_clients`, the first of kind `app`; existing
   code). On another server H, also find its app there first: `rex -S H api
   call client.list`, the client of kind `app` with `connection_state`
   `connected` whose `info.label` equals the device's `info.label`. This
   comes before any focus, so a failure changes nothing.
   - No app on H with that label: show `<device> is not connected to <H>:
     connect it in the app` on the message line and stay open.
   - The device has no label: same message with `this app`.
2. `session.focus_block` P on H. That makes P's window active and focuses it.
3. Show S on the device: on this server `rex -C <id> do session.select
   session_id=S` (existing code), skipped when S is the target's own session;
   on H `rex -S H -C <that id> do session.select session_id=S`.
4. Close the overlay without refocusing the target, when P is not in the
   target's window. When P is in the target's window, focus P and close.

## Agents: `a`

Every pane with an agent, across all servers, sorted by state: blocked, error,
working, done, idle, then by server, session, tab order. A row: the state
symbol, the title (else the app), and dimmed `server › session › tab` (no
server part when there is one server). `msg` (when set) is shown dimmed after
the title.

`1`–`9` aim at row N (move the cursor), `enter` or a tap jumps (as above), `/`
filters by title, app, msg, session, tab, server. No agents: one dimmed line
`no agents`.

## Root

The root gets a `go to` section above `layers`:

```
go to
  j  places     3 sessions
  a  agents     ◉1 ◐2
```

The hints come from one read of all servers started when the overlay opens
(the same reader); until it arrives they are empty. Opening a navigatr reads
again.

## State symbols

Plain set: blocked `◉`, error `✕`, working `◐`, done `●`, idle `○` (and an
unknown state). The Nerd Font set, the default, has a glyph for each (nf-fa-
exclamation_circle, times_circle, spinner, check_circle, circle_o) and also
puts a one-cell icon before server, session, tab and pane rows (a float pane
gets its own). One table in the code (`internal/icons`), never literals in the
UI; docs/overlay.md "Icons" says how the set is chosen.
