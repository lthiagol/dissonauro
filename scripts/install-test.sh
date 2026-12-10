#!/usr/bin/env bash
# Serves a fake release (the host's binary as dissonauro-<os>-<arch> plus
# checksums.txt) over a local HTTP server and checks install.sh end to end:
# binary and Lua land in temp dirs, a pinned version works, a bad checksum and
# a missing release fail with one line. Then `dissonauro update` replaces that
# binary from a newer fake release. Last, on sandbox Rex servers: the launcher
# bootstraps a missing binary, and `update --all` visits every host.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
dir=$(mktemp -d)
# Rex sockets need a short path, so the sandboxes live under /run/user.
rdir=$(mktemp -d "/run/user/$(id -u)/dzi.XXXX")
# Guard: every rex command here must reach a sandbox in $rdir, never the
# user's live server.
export REX_SERVER="unix://$rdir/rt/rex/server.sock"
case "$REX_SERVER" in "unix://$rdir/"*.sock) ;; *) echo "guard: REX_SERVER is not a sandbox socket" >&2; rm -rf "$rdir"; exit 1 ;; esac
pid=
pids=()
# shellcheck disable=SC2329 # called by the trap
cleanup() {
  [ -n "$pid" ] && kill "$pid" 2>/dev/null
  for p in "${pids[@]}"; do kill "$p" 2>/dev/null; done
  wait 2>/dev/null; rm -rf "$dir" "$rdir"
}
trap cleanup EXIT

# Every run gets temp config and bin dirs, so a broken install.sh or update
# cannot write the real ~/.config/rex or ~/.local/bin.
unset REX_CONFIG
export XDG_CONFIG_HOME=$dir/unset-xdg DZ_CONFIG_DIR=$dir/unset-cfg DZ_BIN_DIR=$dir/unset-bin

fail=0
ok()  { printf '  ok   %s\n' "$1"; }
bad() { printf '  FAIL %s\n' "$1"; fail=1; }
check() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1: got '$2', want '$3'"; fi; }

os=$(go env GOOS) arch=$(go env GOARCH)
asset=dissonauro-$os-$arch

# release TAG builds the binary at TAG into the releases tree. GitHub's
# latest/download/X redirects to the newest tag; here it is a plain copy.
rel=$dir/www/releases
release() {
  local d=$rel/download/$1
  mkdir -p "$d"
  (cd "$root" && go build -ldflags "-X main.version=$1" -o "$d/$asset" ./cmd/dissonauro)
  (cd "$d" && sha256sum "$asset" > checksums.txt)
  cp "$root/install.sh" "$d/"
  rm -rf "$rel/latest"; mkdir -p "$rel/latest"; cp -R "$d" "$rel/latest/download"
  echo "$1" > "$rel/LATEST"
}
release v0.1.0

port=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')
# http.server has no redirects; a tiny handler answers /releases/latest with
# GitHub's 302 to /releases/tag/<newest tag>, which update reads.
cat > "$dir/serve.py" <<'PY'
import http.server, os, sys
root, port = sys.argv[1], int(sys.argv[2])
class H(http.server.SimpleHTTPRequestHandler):
    def __init__(self, *a, **k): super().__init__(*a, directory=root, **k)
    def log_message(self, *a): pass
    def do_GET(self):
        if self.path == "/releases/latest":
            tag = open(os.path.join(root, "releases", "LATEST")).read().strip()
            self.send_response(302); self.send_header("Location", "/releases/tag/" + tag); self.end_headers(); return
        super().do_GET()
http.server.ThreadingHTTPServer(("127.0.0.1", port), H).serve_forever()
PY
python3 -I "$dir/serve.py" "$dir/www" "$port" &
pid=$!
for _ in $(seq 50); do curl -fs -o /dev/null "http://127.0.0.1:$port/releases/LATEST" && break; sleep 0.1; done

export DZ_BASE_URL=http://127.0.0.1:$port/releases DZ_NO_RELOAD=1
bin=$dir/bin cfg=$dir/cfg

echo "install.sh"
out=$(DZ_BIN_DIR=$bin DZ_CONFIG_DIR=$cfg sh "$root/install.sh" 2>&1) || bad "latest: $out"
check "binary version" "$("$bin/dissonauro" version)" "v0.1.0"
check "binary mode" "$(stat -c %a "$bin/dissonauro")" "755"
check "lua landed" "$(test -f "$cfg/dissonauro/init.lua" && echo yes)" "yes"
check "version.lua" "$(grep -o 'v0.1.0' "$cfg/dissonauro/version.lua")" "v0.1.0"
check "require line" "$(grep -c -- '-- dissonauro$' "$cfg/init.lua")" "1"
check "PATH warning" "$(grep -c 'not on your login PATH' <<<"$out")" "1"

release v0.2.0
out=$(DZ_VERSION=v0.1.0 DZ_BIN_DIR=$bin DZ_CONFIG_DIR=$cfg sh "$root/install.sh" 2>&1) || bad "pinned: $out"
check "pinned version" "$("$bin/dissonauro" version)" "v0.1.0"
check "still one require line" "$(grep -c -- '-- dissonauro$' "$cfg/init.lua")" "1"

out=$(DZ_VERSION=v9.9.9 DZ_BIN_DIR=$dir/b2 sh "$root/install.sh" 2>&1) && bad "missing release succeeded"
check "missing release" "$(grep -c '^dissonauro install.sh: download failed' <<<"$out")" "1"

# A copy that dies halfway (disk full) leaves no partial file in the bin dir.
mkdir "$dir/fakecp"
cat > "$dir/fakecp/cp" <<'SH'
#!/bin/sh
head -c 100 "$1" > "$2"
exit 1
SH
chmod +x "$dir/fakecp/cp"
out=$(PATH="$dir/fakecp:$PATH" DZ_VERSION=v0.2.0 DZ_BIN_DIR=$dir/b4 sh "$root/install.sh" 2>&1) && bad "failed copy succeeded"
check "failed copy" "$(grep -c '^dissonauro install.sh: cannot write' <<<"$out")" "1"
check "no temp file after a failed copy" "$(ls -A "$dir/b4")" ""

cp -R "$rel/download/v0.2.0" "$rel/download/vbad"
echo junk >> "$rel/download/vbad/$asset"
out=$(DZ_VERSION=vbad DZ_BIN_DIR=$dir/b3 sh "$root/install.sh" 2>&1) && bad "bad checksum succeeded"
check "checksum mismatch" "$(grep -c '^dissonauro install.sh: checksum mismatch' <<<"$out")" "1"
check "nothing installed on mismatch" "$(test -e "$dir/b3/dissonauro" && echo yes || echo no)" "no"

echo "update"
out=$("$bin/dissonauro" update --check 2>&1) || bad "check: $out"
check "check" "$out" "update available: v0.1.0 → v0.2.0 (run dissonauro update)"
out=$("$bin/dissonauro" update --config-dir "$cfg" --no-reload 2>&1) || bad "update: $out"
check "updated line" "$(tail -n1 <<<"$out")" "updated v0.1.0 → v0.2.0"
check "binary updated" "$("$bin/dissonauro" version)" "v0.2.0"
check "lua followed" "$(grep -o 'v0.2.0' "$cfg/dissonauro/version.lua")" "v0.2.0"
out=$("$bin/dissonauro" update --config-dir "$cfg" --no-reload 2>&1)
check "already latest" "$out" "already at v0.2.0"

# iso HOME runs a command in an environment with nothing of the user's: rex
# finds "this machine's server" through REX_BLOCK and the XDG dirs, so all of
# them point into $rdir and the local server is $rdir/rt/rex/server.sock.
iso() {
  local h=$1; shift
  env -i PATH="$PATH" TERM=xterm-256color SHELL=/bin/sh HOME="$h" XDG_RUNTIME_DIR="$rdir/rt" \
    XDG_STATE_HOME="$h/.state" XDG_CONFIG_HOME="$h/.config" XDG_DATA_HOME="$h/.data" XDG_CACHE_HOME="$h/.cache" "$@"
}

# server NAME HOME CONFIG starts a sandbox Rex server at $rdir/NAME.sock whose
# terminals get HOME in an isolated environment, so no rex command in them can
# reach the user's live Rex.
server() {
  mkdir -p "$rdir/$1.state" "$2" "$rdir/rt/rex"
  iso "$2" rex server run --listen "unix://$rdir/$1.sock" --state-dir "$rdir/$1.state" --restore=false \
    --no-fs --config "$3" > "$rdir/$1.log" 2>&1 &
  pids+=($!)
  for _ in $(seq 50); do [ -S "$rdir/$1.sock" ] && break; sleep 0.1; done
}
wait_for() { # seconds command want
  local i; for i in $(seq $(($1 * 10))); do [ "$($2)" = "$3" ] && return 0; sleep 0.1; done; return 1
}

# launcher NAME VERSION starts a server whose launcher has VERSION ("dev":
# no version.lua) and bootstraps into $rdir/NAME.bin from the fake releases.
launcher() {
  local c=$rdir/$1.cfg
  mkdir -p "$c"
  cat > "$c/init.lua" <<EOF
require("dissonauro").setup({ overlay_test = { env = { REX_SERVER = "unix://$rdir/$1.sock", DZ_BASE_URL = "$DZ_BASE_URL", DZ_BIN_DIR = "$rdir/$1.bin", DZ_NO_RELOAD = "1" } } }) -- dissonauro
EOF
  "$bin/dissonauro" install --config-dir "$c" --no-reload >/dev/null
  if [ "$2" = dev ]; then rm "$c/dissonauro/version.lua"; else echo "return \"$2\"" > "$c/dissonauro/version.lua"; fi
  server "$1" "$rdir/$1.home" "$c/init.lua"
}

# press NAME presses the launcher in a new session and sets ob to its float.
press() {
  local X=(-S "unix://$rdir/$1.sock") sid shell i
  sid=$(rex "${X[@]}" new T --json | jq -r .session_id)
  shell=$(rex "${X[@]}" block ls -s "$sid" --json | jq -r '.blocks[0].block_id')
  rex "${X[@]}" do dz_overlay -s "$sid" -b "$shell" >/dev/null
  for i in $(seq 50); do
    ob=$(rex "${X[@]}" api call -s "$sid" session.view | jq -r '[.windows[0].layers[] | select(.kind != "tiled")
      | .blocks[] | select(.label == "dz:overlay") | .block_id] | first // ""')
    [ -n "$ob" ] && break; sleep 0.1
  done
}
fg_name() { rex -S "unix://$rdir/$1.sock" block call -b "$ob" process 2>/dev/null | jq -r '.foreground.name // .foreground.command // "" | tostring'; }
screen() { rex -S "unix://$rdir/$1.sock" block capture -b "$ob" --unwrap 2>/dev/null | tr '\n' ' ' | tr -s ' '; }

echo "bootstrap"
launcher boot v0.1.0
press boot
wait_for 20 "fg_name boot" dissonauro && ok "installs and opens the overlay" || bad "installs and opens the overlay: $(screen boot)"
check "installed the launcher's version" "$("$rdir/boot.bin/dissonauro" version 2>&1)" "v0.1.0"

launcher dev dev
press dev
shows_missing() { screen dev | grep -q 'dissonauro is not installed on this server. Install it with:' && echo yes; }
wait_for 5 shows_missing yes && ok "dev launcher says the binary is missing" || bad "dev launcher: $(screen dev)"
sleep 1
check "dev launcher waits for a key" "$(screen dev | grep -c 'press any key to close')" "1"
check "dev launcher installs nothing" "$(test -e "$rdir/dev.bin" && echo yes || echo no)" "no"

echo "update --all"
# local and bee share a HOME whose login PATH has a v0.1.0 binary; cee's HOME
# has none; dead is a host with no server. Rex in the sandbox terminals finds
# the local one through XDG_RUNTIME_DIR, as rex does on a real machine.
home=$rdir/home
mkdir -p "$home"
DZ_VERSION=v0.1.0 DZ_BIN_DIR=$home/bin DZ_CONFIG_DIR=$home/.config/rex sh "$root/install.sh" >/dev/null 2>&1 || bad "install v0.1.0"
echo "PATH=\"$home/bin:\$PATH\"" > "$home/.profile"
touch "$rdir/empty.lua"
server rt/rex/server "$home" "$rdir/empty.lua"
server bee "$home" "$rdir/empty.lua"
server cee "$rdir/cee.home" "$rdir/empty.lua"
# DZ_NO_RELOAD=1 goes to every host's update: the sandbox terminals' rex
# would otherwise reload whatever server it finds (it once reached the live
# one). REX_SERVER names the local server; the hosts come from a file, since the
# user's hosts list cannot be isolated and is never changed.
printf '%s\n' "bee unix://$rdir/bee.sock" "dead unix://$rdir/dead.sock" "cee unix://$rdir/cee.sock" > "$rdir/hosts"
H=(iso "$home" env REX_SERVER="$REX_SERVER" DZ_HOSTS_FILE="$rdir/hosts" DZ_NO_RELOAD=1 DZ_BASE_URL="$DZ_BASE_URL")
out=$("${H[@]}" "$home/bin/dissonauro" update --all 2>&1) || bad "update --all: $out"
check "local updated" "$(grep '^local: ' <<<"$out")" "local: updated to v0.2.0"
check "bee already there" "$(grep '^bee: ' <<<"$out")" "bee: already v0.2.0"
check "dead unreachable" "$(grep '^dead: ' <<<"$out")" "dead: unreachable"
check "cee not installed" "$(grep -c '^cee: not installed: run curl -fsSL .*install.sh | sh there$' <<<"$out")" "1"
check "one line per host" "$(wc -l <<<"$out")" "4"
check "binary updated" "$("$home/bin/dissonauro" version)" "v0.2.0"
left() { rex --autostart=false -S "unix://$rdir/$1.sock" ls --json | jq '.sessions | length'; }
check "no sessions left behind" "$(left rt/rex/server)$(left bee)$(left cee)" "000"

exit $fail
