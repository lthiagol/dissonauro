#!/usr/bin/env bash
# Runs the module in a throwaway Rex server (own socket, own state, no restore)
# and checks what can be checked without an app: the config loads cleanly, the
# modes exist, and the float toggle cycle opens, minimizes and restores.
# App-side behaviour (modes, key hints, pickers) needs the real app.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
dir=$(mktemp -d "${TMPDIR:-/tmp}/dz-sandbox.XXXXXX")
sock="$dir/rex.sock"
X=(-S "unix://$sock")
pid=
cleanup() { [ -n "$pid" ] && kill "$pid" 2>/dev/null; wait 2>/dev/null; rm -rf "$dir"; }
trap cleanup EXIT

ln -s "$root/lua/dissonauro" "$dir/dissonauro"
echo 'require("dissonauro").setup({})' > "$dir/init.lua"
mkdir "$dir/state"
rex server run --listen "unix://$sock" --state-dir "$dir/state" --restore=false \
  --no-fs --config "$dir/init.lua" > "$dir/server.log" 2>&1 &
pid=$!
for _ in $(seq 50); do [ -S "$sock" ] && break; sleep 0.1; done

fail=0
ok()  { printf '  ok   %s\n' "$1"; }
bad() { printf '  FAIL %s\n' "$1"; fail=1; }
check() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1: got '$2', want '$3'"; fi; }

echo "config"
km=$(rex "${X[@]}" keymap --json)
check "no diagnostics" "$(jq -c '.diagnostics // []' <<<"$km")" "[]"
check "modes" "$(jq -c '[.modes[].name]' <<<"$km")" '["dz","dz-floats","dz-panes","dz-sessions","dz-tabs"]'
check "leader" "$(jq -r '.bindings[] | select(.keys==["ctrl+a","space"]) | .action' <<<"$km")" "client.mode.enter"
check "modes exclusive" "$(jq -c '[.modes[].exclusive] | all' <<<"$km")" "true"

sid=$(rex "${X[@]}" new T --json | jq -r .session_id)
shell=$(rex "${X[@]}" block ls -s "$sid" --json | jq -r '.blocks[0].block_id')
rex "${X[@]}" send -b "$shell" "cd $root" >/dev/null
rex "${X[@]}" send-key -b "$shell" enter >/dev/null
sleep 0.5

view() { rex "${X[@]}" api call -s "$sid" session.view; }
float_state() { # label -> "none" | "normal" | "minimized"
  view | jq -r --arg l "$1" '[.windows[0].layers[] | select(.kind != "tiled")
    | select(any(.blocks[]; .label == $l)) | (.state // "normal")] | first // "none"'
}
focused() { view | jq -r '.windows[0].focused_block_id'; }
run() { rex "${X[@]}" do "$1" -s "$sid" -b "$2" >/dev/null 2>&1 || true; }

echo "float toggle (lazygit)"
if command -v lazygit >/dev/null; then
  run dz_root_g "$shell"
  check "opens" "$(float_state dz:lazygit)" "normal"
  fb=$(focused)
  [ "$fb" != "$shell" ] && ok "takes focus" || bad "takes focus"
  cwd=$(rex "${X[@]}" block call -b "$fb" process | jq -r '.foreground.cwd')
  check "opens in the pane's directory" "$cwd" "$root"
  run dz_root_g "$fb"
  check "minimizes from inside" "$(float_state dz:lazygit)" "minimized"
  check "focus returns" "$(focused)" "$shell"
  run dz_root_g "$shell"
  check "restores" "$(float_state dz:lazygit)" "normal"
  check "same block" "$(focused)" "$fb"
else
  echo "  skip lazygit not installed"
fi

echo "missing tool"
out=$(rex "${X[@]}" do dz_root_d -s "$sid" -b "$shell" 2>&1 || true)
if command -v lazydocker >/dev/null; then
  echo "  skip lazydocker is installed"
else
  case "$out" in *"not installed"*) ok "says not installed" ;; *) bad "says not installed: $out" ;; esac
  check "opens nothing" "$(float_state dz:lazydocker)" "none"
fi

exit $fail
