# Distribution and updates

dissonauro runs on every Rex server the user works on, and its launcher lives
in the config of every machine whose Rex app reads a local config. One binary
carries both parts, so one command sets up any machine and one updates it.

| machine | needs | why |
|---|---|---|
| each Rex server | the `dissonauro` binary on its login PATH | the overlay float runs on the server that holds the session |
| each Rex server | the Lua launcher in its `~/.config/rex` | iPad/iPhone take their keys from the server's config |
| each Mac with the app | the Lua launcher in its `~/.config/rex` | a Mac app reads its own config |

## The binary carries the Lua

- The launcher files (`lua/dissonauro/*.lua`) are embedded with `go:embed`
  (a small Go package next to them, e.g. `lua/embed.go`, package `lua`).
- `dissonauro install [--config-dir DIR] [--no-reload]` writes them into
  `DIR/dissonauro/` (DIR defaults to Rex's config dir: `$REX_CONFIG`'s
  directory, else `$XDG_CONFIG_HOME/rex`, else `~/.config/rex`), plus a
  `version.lua` holding the binary's version, adds the line
  `require("dissonauro").setup({}) -- dissonauro` to `DIR/init.lua` if no line
  ends in `-- dissonauro`, then runs `rex config reload` (on REX_SERVER when set) unless `--no-reload` or `DZ_NO_RELOAD=1`.
  A failed reload (no `rex`, no local server, a Mac app) is not an error: it
  prints one line saying to run "Reload Config" in the app. If `DIR/dissonauro`
  is a symlink (a developer's `make install`), it is left alone with a note.
  Install is idempotent.
- `dissonauro uninstall [--config-dir DIR] [--no-reload]` removes
  `DIR/dissonauro/` (not a symlink it did not make) and the marked line.
- `dissonauro version` prints the version (`-X main.version=` at build;
  `dev` otherwise).

## Version check

The launcher passes its version (`version.lua`) to the overlay:
`dissonauro overlay --target B --launcher-version V`. When V differs from the
binary's version (and neither is `dev`), the overlay works as usual and shows
on its message line `launcher V ≠ overlay W: run dissonauro update`, wrapped to
the frame's width so a narrow screen keeps every word.

## Releases

- `.github/workflows/release.yml`, on a pushed tag `v*`: `go test ./...`, then
  build `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64` with
  `CGO_ENABLED=0 -trimpath -ldflags "-s -w -X main.version=<tag>"`, attach
  `dissonauro-<os>-<arch>` and `checksums.txt` (sha256) and `install.sh` to a
  GitHub Release for the tag.
- `install.sh` (repo root, POSIX sh): detects `uname -s`/`uname -m`
  (`x86_64`→amd64, `aarch64|arm64`→arm64), downloads
  `https://github.com/lthiagol/dissonauro/releases/<latest/download | download/$DZ_VERSION>/dissonauro-<os>-<arch>`
  and `checksums.txt` with curl (or wget), verifies sha256, installs into
  `${DZ_BIN_DIR:-$HOME/.local/bin}`, runs `dissonauro install`, and warns when
  that dir is not on the login PATH. `DZ_VERSION` pins a tag.
- `dissonauro update [--check]`: reads the latest release tag
  (`https://github.com/lthiagol/dissonauro/releases/latest` redirect, no API
  token), does nothing when already there, else downloads the asset for its
  own GOOS/GOARCH and `checksums.txt`, verifies, replaces its own executable
  atomically (write next to it, rename over), then runs the new binary's
  `install` so the Lua follows.

## Bootstrap

The launcher starts the float through the login shell with a short script: if
`dissonauro` is not found, it prints what it is doing and runs the release's
`install.sh` pinned to the launcher's own version
(`.../releases/download/<V>/install.sh`, with `DZ_VERSION=<V>`), then opens the
overlay. With a `dev` launcher it does not bootstrap; it prints that the binary
is missing and how to install it, and waits for a key. A failed bootstrap
leaves the float open with the error and waits for a key.

## Updating every server

`dissonauro update --all`: for the local server (the one `REX_SERVER` names
when it is set, else this machine's default server, counted once) and each host
in `rex hosts list --json` (read only; entries are reached by their label with
`-S`), run `dissonauro update` there and print one line per host: updated to V
/ already V / not installed (bootstrap with install.sh) / unreachable / failed:
<message>. Hosts are visited in turn and are independent: one failing does not
stop the others.

On each host it runs `rex -S <host> new <label> --keep-open --json -- dissonauro
update`, a throwaway session no client shows, then `wait --json` on its block
for the exit status, `capture` for its screen, and `kill <label>`. The label is
unique per run (`dz-update-<pid>-<random>`), so the session is killed by it on
every path: success, failure, a lost reply from `new`, and an interrupt (the
rex children run in their own process group, so Ctrl-C reaches only
dissonauro, which kills the session and exits 130). A kill that fails is added
to the host's line (`; could not close session <label>: <error>`).

`--check` and `--force` go along to each host; `--no-reload` goes along as
`DZ_NO_RELOAD=1`; `--config-dir` is refused with `--all`. `--hosts-file FILE`
(or `DZ_HOSTS_FILE`) replaces `rex hosts list` with `label endpoint` lines;
tests use it, because the hosts list is the user's own.
