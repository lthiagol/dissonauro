#!/usr/bin/env bash
# Runs the module in a throwaway Rex server (own socket, own state, no restore)
# and checks what can be checked without an app: the config loads cleanly, the
# leader is bound to the launcher, the launcher opens the overlay binary,
# whose actions reach the sandbox, the overlay names both versions when
# the launcher's version differs from its own, the places navigatr lists
# a second sandbox server named in DZ_HOSTS_FILE (never `rex hosts`), and the
# agents navigatr lists a pane that reported a status.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
# A unix socket path is short (~100 bytes): keep it out of a long $TMPDIR.
dir=$(mktemp -d "/run/user/$(id -u)/dzs.XXXX")
sock="$dir/rex.sock"
X=(-S "unix://$sock")
# Guard: every rex command here must reach this sandbox, never the user's
# live server.
export REX_SERVER="unix://$sock"
case "$REX_SERVER" in "unix://$dir/"*.sock) ;; *) echo "guard: REX_SERVER is not a sandbox socket" >&2; rm -rf "$dir"; exit 1 ;; esac
# The second server, the navigatr's other host.
sockb="$dir/b.sock"
XB=(-S "unix://$sockb")
pid= pidb=
cleanup() { [ -n "$pid" ] && kill "$pid" 2>/dev/null; [ -n "$pidb" ] && kill "$pidb" 2>/dev/null; wait 2>/dev/null; rm -rf "$dir"; }
trap cleanup EXIT

# The overlay block runs through the login shell, whose /etc/profile resets
# PATH; overlay_test (test-only) points it at the test binary and this server.
# icons = "plain" makes the launcher pass --icons plain: the agent checks
# below look for the plain symbols.
# The line ends in the install mark, so install keeps it instead of adding one.
cat > "$dir/init.lua" <<EOF
require("dissonauro").setup({ icons = "plain", overlay_test = { program = "$dir/bin/dissonauro", env = { REX_SERVER = "unix://$sock", DZ_HOSTS_FILE = "$dir/hosts" } } }) -- dissonauro
EOF
echo "box unix://$sockb" > "$dir/hosts"
mkdir "$dir/state" "$dir/bin" "$dir/stateb"
: > "$dir/b.lua"
(cd "$root" && go build -ldflags "-X main.version=v0.0.0-test" -o "$dir/bin/dissonauro" ./cmd/dissonauro)
"$dir/bin/dissonauro" install --config-dir "$dir" --no-reload >/dev/null

fail=0
ok()  { printf '  ok   %s\n' "$1"; }
bad() { printf '  FAIL %s\n' "$1"; fail=1; }
check() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1: got '$2', want '$3'"; fi; }

echo "install"
check "version.lua" "$(grep -o 'v0.0.0-test' "$dir/dissonauro/version.lua")" "v0.0.0-test"
check "one require line" "$(grep -c -- '-- dissonauro$' "$dir/init.lua")" "1"

# The launcher reads version.lua when the server loads the config, so an older
# launcher version goes in before the server starts: the overlay must then
# name both versions.
echo 'return "v0.0.0-old"' > "$dir/dissonauro/version.lua"
rex server run --listen "unix://$sock" --state-dir "$dir/state" --restore=false \
  --no-fs --config "$dir/init.lua" > "$dir/server.log" 2>&1 &
pid=$!
rex server run --listen "unix://$sockb" --state-dir "$dir/stateb" --restore=false \
  --no-fs --config "$dir/b.lua" > "$dir/serverb.log" 2>&1 &
pidb=$!
for _ in $(seq 50); do [ -S "$sock" ] && [ -S "$sockb" ] && break; sleep 0.1; done

echo "config"
km=$(rex "${X[@]}" keymap --json)
check "no diagnostics" "$(jq -c '.diagnostics // []' <<<"$km")" "[]"
check "no modes" "$(jq -c '[.modes[]?.name]' <<<"$km")" '[]'
check "leader" "$(jq -r '.bindings[] | select(.keys==["ctrl+a","space"]) | .action' <<<"$km")" "dz_overlay"
check "no ctrl+a a" "$(jq -c '[.bindings[] | select(.keys==["ctrl+a","a"])]' <<<"$km")" "[]"

sid=$(rex "${X[@]}" new T --json | jq -r .session_id)
shell=$(rex "${X[@]}" block ls -s "$sid" --json | jq -r '.blocks[0].block_id')
rex "${X[@]}" send -b "$shell" "cd $root" >/dev/null
rex "${X[@]}" send-key -b "$shell" enter >/dev/null
sleep 0.5

view() { rex "${X[@]}" api call -s "$sid" session.view; }
run() { rex "${X[@]}" do "$1" -s "$sid" -b "$2" >/dev/null 2>&1 || true; }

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
# The default palette is Macchiato: the key cells carry its mauve (#c6a0f6).
mauve_p() { rex "${X[@]}" block capture -b "$ob" --format=html 2>/dev/null \
  | grep -q 'color: rgb(198, 160, 246);background-color: rgb(36, 39, 58);">p</div>' && echo yes || echo no; }
check "the p key is mauve on the base" "$(mauve_p)" yes
note="launcher v0.0.0-old ≠ overlay v0.0.0-test: run dissonauro update"
# The note wraps to the float's width, so the frame is taken out and the rows
# are joined before the look for the whole note.
shows_note() { rex "${X[@]}" block capture -b "$ob" --unwrap 2>/dev/null | sed 's/│//g' | tr '\n' ' ' | tr -s ' ' | grep -qF "$note" && echo yes || echo no; }
wait_for 5 shows_note yes && ok "names both versions on a mismatch" || bad "names both versions on a mismatch: no '$note' on screen"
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

echo "places navigatr (j), two servers"
rex "${XB[@]}" new farsess --json >/dev/null
open_overlay
rex "${X[@]}" send -b "$ob" j >/dev/null
screen() { rex "${X[@]}" block capture -b "$ob" --unwrap 2>/dev/null; }
shows() { screen | grep -qF -- "$1" && echo yes || echo no; }
wait_for 5 "shows farsess" yes && ok "lists the other server's session" || bad "lists the other server's session: $(screen)"
check "lists this server's session" "$(shows ' T ')" yes
check "names both servers" "$(shows local)$(shows box)" yesyes
rex "${X[@]}" send-key -b "$ob" ctrl+c >/dev/null
wait_for 5 overlays 0 && ok "ctrl+c closes the navigatr" || bad "ctrl+c closes the navigatr"

echo "agents navigatr (a)"
# A pane reports a status with OSC 7501; Rex keeps it while the reporting
# program runs, so the script sleeps after the report.
printf '#!/bin/sh\nprintf "\\033]7501;state=blocked:app=dzdemo\\007" >/dev/tty\nsleep 60\n' > "$dir/status.sh"
chmod +x "$dir/status.sh"
rex "${X[@]}" send -b "$shell" "$dir/status.sh" >/dev/null
rex "${X[@]}" send-key -b "$shell" enter >/dev/null
reported() { rex "${X[@]}" block call -b "$shell" program_status 2>/dev/null | jq -r '.records[0].app // ""'; }
wait_for 5 reported dzdemo || bad "the pane reports a status: $(reported)"
open_overlay
wait_for 5 "shows ◉1" yes && ok "root hints the agents" || bad "root hints the agents: $(screen)"
rex "${X[@]}" send -b "$ob" a >/dev/null
shows_agent() { screen | grep -qF -- "◉ dzdemo" && echo yes || echo no; }
wait_for 5 shows_agent yes && ok "lists the agent" || bad "lists the agent: $(screen)"
check "says where" "$(shows 'local › T')" yes
rex "${X[@]}" send-key -b "$ob" ctrl+c >/dev/null
wait_for 5 overlays 0 && ok "ctrl+c closes the agents navigatr" || bad "ctrl+c closes the agents navigatr"

echo "launcher icons (lua)"
# The launcher passes --icons plain only when plain is set, and setup
# refuses another value; checked in plain Lua with rex stubbed out.
if command -v luajit >/dev/null; then
  lua_check() { (cd "$root/lua" && luajit -e "package.path='./?.lua;./?/init.lua;'..package.path
rex = { action = function() end, bind = function() end }
$1"); }
  check "no --icons by default" "$(lua_check 'print((require("dissonauro.overlay").script("dz", "b", "v1"):find("--icons", 1, true)) ~= nil)')" false
  check "no --icons for nerd" "$(lua_check 'print((require("dissonauro.overlay").script("dz", "b", "v1", "nerd"):find("--icons", 1, true)) ~= nil)')" false
  check "--icons plain for plain" "$(lua_check 'print((require("dissonauro.overlay").script("dz", "b", "v1", "plain"):find(" --icons plain", 1, true)) ~= nil)')" true
  check "setup refuses a bad icons" "$(lua_check 'print(pcall(require("dissonauro").setup, { icons = "emoji" }))')" 'false	dissonauro: icons must be "nerd" or "plain", got emoji'
  check "setup takes plain" "$(lua_check 'print(pcall(require("dissonauro").setup, { icons = "plain" }))')" true
  check "no --theme by default" "$(lua_check 'print((require("dissonauro.overlay").script("dz", "b", "v1"):find("--theme", 1, true)) ~= nil)')" false
  check "no --theme for macchiato" "$(lua_check 'print((require("dissonauro.overlay").script("dz", "b", "v1", "nerd", "macchiato"):find("--theme", 1, true)) ~= nil)')" false
  check "--theme terminal for terminal" "$(lua_check 'print((require("dissonauro.overlay").script("dz", "b", "v1", "nerd", "terminal"):find(" --theme terminal", 1, true)) ~= nil)')" true
  check "setup refuses a bad theme" "$(lua_check 'print(pcall(require("dissonauro").setup, { theme = "neon" }))')" 'false	dissonauro: theme must be "macchiato" or "terminal", got neon'
  check "setup takes terminal" "$(lua_check 'print(pcall(require("dissonauro").setup, { theme = "terminal" }))')" true
else
  echo "  skip luajit not installed"
fi

echo "overlay tool (lazygit)"
if command -v lazygit >/dev/null; then
  open_overlay
  rex "${X[@]}" send -b "$ob" l >/dev/null
  wait_for 5 overlays 0 && ok "closes after the tool" || bad "closes after the tool: $(overlays) left"
  lg() { view | jq '[.windows[0].layers[] | select(.kind != "tiled")
    | select(any(.blocks[]; .label == "dz:lazygit"))] | length'; }
  wait_for 5 lg 1 && ok "one dz:lazygit float" || bad "one dz:lazygit float: $(lg)"
else
  echo "  skip lazygit not installed"
fi

exit $fail
