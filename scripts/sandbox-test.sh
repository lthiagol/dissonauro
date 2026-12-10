#!/usr/bin/env bash
# Runs the module in a throwaway Rex server (own socket, own state, no restore)
# and checks what can be checked without an app: the config loads cleanly, the
# modes exist, the float toggle cycle opens, minimizes and restores, and the
# leader opens the overlay binary, whose actions reach the sandbox.
# App-side behaviour (modes, key hints, pickers) needs the real app.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
# A unix socket path is short (~100 bytes): keep it out of a long $TMPDIR.
dir=$(mktemp -d "/run/user/$(id -u)/dzs.XXXX")
sock="$dir/rex.sock"
X=(-S "unix://$sock")
pid=
cleanup() { [ -n "$pid" ] && kill "$pid" 2>/dev/null; wait 2>/dev/null; rm -rf "$dir"; }
trap cleanup EXIT

ln -s "$root/lua/dissonauro" "$dir/dissonauro"
# The overlay block runs through the login shell, whose /etc/profile resets
# PATH; overlay_test (test-only) points it at the test binary and this server.
cat > "$dir/init.lua" <<EOF
require("dissonauro").setup({
  overlay_test = { program = "$dir/bin/dissonauro", env = { REX_SERVER = "unix://$sock" } },
})
EOF
mkdir "$dir/state" "$dir/bin"
(cd "$root" && go build -o "$dir/bin/dissonauro" ./cmd/dissonauro)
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
check "leader" "$(jq -r '.bindings[] | select(.keys==["ctrl+a","space"]) | .action' <<<"$km")" "dz_overlay"
check "modes leader" "$(jq -r '.bindings[] | select(.keys==["ctrl+a","a"]) | .action' <<<"$km")" "client.mode.enter"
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

echo "overlay"
overlays() { view | jq '[.windows[0].layers[] | select(.kind != "tiled")
  | select(any(.blocks[]; .label == "dz:overlay"))] | length'; }
overlay_block() { view | jq -r '[.windows[0].layers[] | select(.kind != "tiled")
  | .blocks[] | select(.label == "dz:overlay") | .block_id] | first // ""'; }
tiled() { view | jq '[.windows[0].layers[] | select(.kind == "tiled") | .. | objects
  | select(has("block_id") and has("flavor"))] | length'; }
wait_for() { # seconds command want
  local i; for i in $(seq $(($1 * 10))); do [ "$($2)" = "$3" ] && return 0; sleep 0.1; done; return 1
}
fg_name() { rex "${X[@]}" block call -b "$1" process 2>/dev/null | jq -r '.foreground.name // .foreground.command // "" | tostring'; }
open_overlay() { # -> overlay block id, once its program is drawing
  run dz_overlay "$shell"
  wait_for 5 overlays 1 || true
  ob=$(overlay_block)
  wait_for 5 "fg_name $ob" dissonauro || true
  sleep 0.5
}

open_overlay
check "opens one float" "$(overlays)" "1"
check "runs dissonauro" "$(fg_name "$ob")" "dissonauro"
run dz_overlay "$shell"
check "a second press opens no second one" "$(overlays)" "1"

before=$(tiled)
rex "${X[@]}" send -b "$ob" p >/dev/null; sleep 0.3
rex "${X[@]}" send -b "$ob" v >/dev/null
wait_for 5 overlays 0 && ok "closes after the split" || bad "closes after the split: $(overlays) left"
check "splits the target" "$(tiled)" "$((before + 1))"

open_overlay
check "opens again" "$(overlays)" "1"
rex "${X[@]}" send-key -b "$ob" ctrl+c >/dev/null
wait_for 5 overlays 0 && ok "ctrl+c closes it" || bad "ctrl+c closes it: $(overlays) left"

exit $fail
