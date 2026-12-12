# TODO

Built (see docs/overlay.md, docs/navigatrs.md, docs/layouts.md,
docs/distribution.md): `ctrl+a` leader with pass-through, Macchiato theme,
breadcrumb and sections, Nerd icons, native key hints and the `?` sheet, the
Rex coverage pass, fuzzy search (places and go to anything), layouts, last
place and scratch float, `hosts sync`, bar style, agent alerts.

Device checks for all of it: docs/manual-checks.md.

## Open

- **Hosts sync source:** read the source with `rex hosts list` (the merged home
  list, as places does) instead of this server's stored `hosts.list`.
- **Endpoints in order:** reach a host by trying each of its endpoints in turn;
  today only the first is used.
- **Last place across servers:** `tab` works within the server whose overlay
  made the move. Rex's `focus_history.reverse` could replace `last.json` and
  also see focus changes made outside the overlay.
- **App key hints:** whether the Mac app's own shortcuts reach the overlay
  (`DZ_KEYMAP`) depends on what `client.keymap` returns in the app; see the
  u14 device check.

## Later

- Tag `v0.1.0` (when the user says so).
