#!/usr/bin/env bash
# Serves a fake release (the host's binary as dissonauro-<os>-<arch> plus
# checksums.txt) over a local HTTP server and checks install.sh end to end:
# binary and Lua land in temp dirs, a pinned version works, a bad checksum and
# a missing release fail with one line. Then `dissonauro update` replaces that
# binary from a newer fake release.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
dir=$(mktemp -d)
pid=
# shellcheck disable=SC2329 # called by the trap
cleanup() { [ -n "$pid" ] && kill "$pid" 2>/dev/null; wait 2>/dev/null; rm -rf "$dir"; }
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

exit $fail
