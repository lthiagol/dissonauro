# The navigatrs

Two lists in the overlay for moving around, as in managr (`../managr/README.md`
"Places" and "Agents", `../managr/docs/design.md` "The navigatrs"), on Rex's
terms: they span **every server** the overlay can reach, not only the one it
runs on.

## Where the data comes from

The overlay runs on the server that holds the target. It reads:

- **Servers.** This server (no `-S`), then each host in this server's
  `rex hosts list --json` (read only), reached with `rex -S <endpoint>`: its
  first endpoint, never its label (a label is looked up in the list and then
  resolved by DNS). A host with no endpoint is shown as `no endpoint` and not
  called. `DZ_HOSTS_FILE` (`label endpoint` lines, `-S <endpoint>`) replaces
  that list, as for `update --all`; reuse that code. Tests use it: the hosts
  list is the user's own and is never written. A listed host that is this
  server (its `host_id` is the one `server.status` reports here, or its
  endpoint is `REX_SERVER`: the test `hosts sync` uses; with `REX_SERVER`
  unset, its `this_machine` mark) is left out, so this server is drawn once,
  as `local`.
- **Per server:** `session.list` (sessions labelled `dz-update-…` are update's
  own and are not listed: not in places, agents, the search, the session
  counts or the `1`–`9` numbers; other `dz-…` sessions are listed) →
  for each session `session.view` (windows,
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
| `1`–`9` | go to session N of this server (its active pane), numbered in `session.list` order without update's `dz-update-…` sessions, whatever is folded or filtered; a session that could not be read says `could not read session N: <error>` |
| `enter` / tap | jump there; on a session or tab heading, jump to its active pane (in the target's window, the target); a session with no pane says `could not read session <label> on <server>: <error>` or `session <label> has no panes`; on a server row, fold or open it |
| `space` | fold or open what the cursor is in |
| `x` | fold every session, or open everything when all are folded |
| `h` `←` / `l` `→` | fold what the cursor is in / open a folded row |
| `/` | filter: a ranked list of panes while a query is typed (Filters); clearing it brings the tree back |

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

### Filters

A query (`/`, then the typed text) turns the places into one flat list of
panes, ranked by how well the query matches (`internal/fuzzy`, overlay.md
"Filters"). A row is the pane's name, then `server › session › tab` dimmed;
the server is left out when there is one server. The row's agent state symbol
goes before the name. The query is matched against the drawn row (the name,
two spaces, `server › session › tab`) as one text, so a match may take runes
from the name and the location together. The pane's label, the server's name,
the session's, the tab's, and the agent's app and msg are each matched on
their own, never joined with the drawn row. The matched characters are drawn
in the key colour, bold.

- The cursor goes to the best match as the query changes. `↑` `↓` (or `ctrl+p`
  `ctrl+n`) move it to the next match while the query is typed. `enter` runs
  the cursor's row at once, as it does on a pane row: it jumps while the query
  is typed.
- Servers that are still loading or unreachable are not listed while filtering.
- Clearing the query (`esc`) brings the tree back with its folds.

## Agents: `a`

Every pane with an agent, across all servers, sorted by state: blocked, error,
working, done, idle, then by server, session, tab order. A row: the state
symbol, the title (else the app), and dimmed `server › session › tab` (no
server part when there is one server). `msg` (when set) is shown dimmed after
the title.

`1`–`9` aim at row N (move the cursor), `enter` or a tap jumps (as above), `/`
ranks the agents by how well their title, app, msg, session, tab or server
match (the same matcher as the places; the state order comes back when the
query is cleared). While filtering, the loading and unreachable servers are not
listed. No agents: one dimmed line `no agents`.

## Root

The root gets a `go to` section above `layers`:

```
go to
  j  places     3 sessions
  a  agents     ◉1 ◐2
  tab  back     logs
```

`tab  back` is the last place (overlay.md, "Last place"): its hint is the name
of the pane tab goes back to, empty when there is none or its server has not
been read. The `tools` section starts with `` `  scratch `` (overlay.md, "Scratch
float"). A tap on either row runs its key.

`/` on the root opens the search (overlay.md, "Search"): every action and every
pane, in one ranked list. Its panes are this read, so the search does not read
the servers again; a server that answers after `/` joins the list.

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
