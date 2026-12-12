#!/usr/bin/env bash
# Runs the module in a throwaway Rex server (own socket, own state, no restore)
# and checks what can be checked without an app: the config loads cleanly, the
# leader is bound to the launcher, the launcher opens the overlay binary,
# whose actions reach the sandbox, the overlay names both versions when
# the launcher's version differs from its own, the places navigatr lists
# a second sandbox server named in DZ_HOSTS_FILE (never `rex hosts`) and a
# fuzzy query in it finds that server's session, and the
# agents navigatr lists a pane that reported a status, a ctrl+a pressed in
# the overlay reaches the pane beside the shell, and a ctrl+a the
# client takes before the overlay does (the leader run from the overlay) does
# too, a session starts from a layout of the layouts file and is saved as
# one, and hosts sync copies the hosts list to two other servers, from a hosts
# file and from this server's own list (which names itself), and the bar style
# opens along the bottom of the tab, its navigatr moves it to the panel and back,
# and agent alerts: a watcher started from the command line runs once, a pane that
# turns blocked opens the alert float (esc dismisses it), and the overlay's w row
# stops and starts it.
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
# The third one, for hosts sync.
sockc="$dir/c.sock"
XC=(-S "unix://$sockc")
pid= pidb= pidc=
# The watcher runs outside Rex, so the trap stops it itself: --stop signals only
# the pid its lock names, and only when that is a dissonauro watch.
cleanup() { [ -x "$dir/bin/dissonauro" ] && DZ_STATE_DIR="$dir/last" "$dir/bin/dissonauro" watch --stop >/dev/null 2>&1; [ -n "$pid" ] && kill "$pid" 2>/dev/null; [ -n "$pidb" ] && kill "$pidb" 2>/dev/null; [ -n "$pidc" ] && kill "$pidc" 2>/dev/null; wait 2>/dev/null; rm -rf "$dir"; }
trap cleanup EXIT

# The overlay block runs through the login shell, whose /etc/profile resets
# PATH; overlay_test (test-only) points it at the test binary and this server.
# icons = "plain" makes the launcher set DZ_ICONS=plain: the agent checks
# below look for the plain symbols.
# cmd+d is bound to Rex's split right, so the overlay's split right row ends
# with its key (the native keys check below).
# The line ends in the install mark, so install keeps it instead of adding one.
cat > "$dir/init.lua" <<EOF
rex.bind("cmd+d", "pane.split", { direction = "right" })
require("dissonauro").setup({ icons = "plain", overlay_test = { program = "$dir/bin/dissonauro", env = { REX_SERVER = "unix://$sock", DZ_HOSTS_FILE = "$dir/hosts", DZ_STATE_DIR = "$dir/last", DZ_LAYOUTS = "$dir/layouts.json" } } }) -- dissonauro
EOF
echo "box unix://$sockb" > "$dir/hosts"
mkdir "$dir/state" "$dir/bin" "$dir/stateb" "$dir/statec"
: > "$dir/b.lua"
: > "$dir/c.lua"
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
rex server run --listen "unix://$sockc" --state-dir "$dir/statec" --restore=false \
  --no-fs --config "$dir/c.lua" > "$dir/serverc.log" 2>&1 &
pidc=$!
for _ in $(seq 50); do [ -S "$sock" ] && [ -S "$sockb" ] && [ -S "$sockc" ] && break; sleep 0.1; done

echo "config"
km=$(rex "${X[@]}" keymap --json)
check "no diagnostics" "$(jq -c '.diagnostics // []' <<<"$km")" "[]"
check "no modes" "$(jq -c '[.modes[]?.name]' <<<"$km")" '[]'
check "leader" "$(jq -r '.bindings[] | select(.keys==["ctrl+a"]) | .action' <<<"$km")" "dz_overlay"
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
# Pressed from the shell, not from the overlay, so the open overlay was replaced
# by one over the shell: the keys below go to the new one.
ob=$(overlay_block)
wait_for 5 "fg_name $ob" dissonauro || true
sleep 0.5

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
# A fuzzy query finds the other server's session: fsess is not a substring of farsess.
# The check waits for the flat row's own text (server › session), which the
# tree never draws, so it cannot pass on the tree still showing farsess.
flat_row() { shows "box › farsess"; }
rex "${X[@]}" send -b "$ob" / >/dev/null
rex "${X[@]}" send -b "$ob" fsess >/dev/null
wait_for 5 flat_row yes && ok "a fuzzy query finds the other server's session" || bad "a fuzzy query finds the other server's session: $(screen)"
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

echo "native keys and the ? sheet"
open_overlay
rex "${X[@]}" send -b "$ob" p >/dev/null
split_key() { screen | grep 'split right' | grep -q '⌘D' && echo yes || echo no; }
wait_for 5 split_key yes && ok "the split right row ends with its key" || bad "the split right row ends with its key: $(screen)"
rex "${X[@]}" send-key -b "$ob" esc >/dev/null
rex "${X[@]}" send -b "$ob" '?' >/dev/null
sheet_key() { screen | grep 'dz_overlay' | grep -q '⌃A' && echo yes || echo no; }
wait_for 5 sheet_key yes && ok "? lists the overlay's own key" || bad "? lists the overlay's own key: $(screen)"
check "? shows the split key too" "$(shows '⌘D')" yes
# The launcher runs inside the server here, so the server's own answer is the
# app's keymap too: every binding comes back as an app one.
check "the app's bindings are marked" "$(shows '(app)')" yes
rex "${X[@]}" send -b "$ob" '/' >/dev/null
rex "${X[@]}" send -b "$ob" split >/dev/null
sheet_split() { screen | grep -q 'pane.split' && ! screen | grep -q 'dz_overlay' && echo yes || echo no; }
wait_for 5 sheet_split yes && ok "the sheet filters" || bad "the sheet filters: $(screen)"
rex "${X[@]}" send-key -b "$ob" ctrl+c >/dev/null
wait_for 5 overlays 0 && ok "ctrl+c closes the sheet's overlay" || bad "ctrl+c closes the sheet's overlay: $(overlays) left"

echo "floats: size preset and close"
# A float of its own, made with the API so its block is known; the overlay opened
# over it sizes it, then closes it.
fb=$(rex "${X[@]}" api call -s "$sid" session.new_layer '{"bounds":[0.05,0.05,0.9,0.9],"focus":false,"layout":{"block":{"flavor":"com.superlogical.terminal.shell","label":"dz:sized"}}}' | jq -r '.block_ids[0]')
fbounds() { view | jq -c --arg b "$fb" '[.windows[0].layers[] | select(any(.blocks[]; .block_id == $b)) | .bounds]'; }
has_block() { view | jq --arg b "$fb" '[.windows[].layers[].blocks[] | select(.block_id == $b)] | length'; }
run dz_overlay "$fb"
wait_for 5 overlays 1 || true
ob=$(overlay_block)
wait_for 5 "fg_name $ob" dissonauro || true
sleep 0.5
rex "${X[@]}" send -b "$ob" f >/dev/null; sleep 0.3
rex "${X[@]}" send -b "$ob" s >/dev/null
wait_for 5 overlays 0 && ok "small closes the overlay" || bad "small closes the overlay: $(overlays) left"
check "small sets the float to 0.3 0.3 0.4 0.4" "$(fbounds)" '[[0.3,0.3,0.4,0.4]]'
run dz_overlay "$fb"
wait_for 5 overlays 1 || true
ob=$(overlay_block)
wait_for 5 "fg_name $ob" dissonauro || true
sleep 0.5
rex "${X[@]}" send -b "$ob" f >/dev/null; sleep 0.3
rex "${X[@]}" send -b "$ob" x >/dev/null
wait_for 5 has_block 0 && ok "x closes the float and its block" || bad "x closes the float: $(has_block) block(s) left"
wait_for 5 overlays 0 || bad "x leaves the overlay open: $(overlays) left"

echo "panes: float this pane"
# A pane beside the shell is floated from the overlay's panes layer (p, f): the
# pane's block ends up in a float at the overlay's float bounds, and the overlay
# goes. Without bounds the API refuses the call.
pf=$(rex "${X[@]}" run -s "$sid" -b "$shell" --split=right --json -- sh -c 'cat' | jq -r '.block_ids[0]')
sleep 0.5
floated() { view | jq -r --arg b "$pf" '[.windows[0].layers[] | select(.kind != "tiled") | .blocks[] | select(.block_id == $b)] | length'; }
pf_bounds() { view | jq -c --arg b "$pf" '[.windows[0].layers[] | select(any(.blocks[]; .block_id == $b)) | .bounds]'; }
check "the pane starts tiled" "$(floated)" "0"
run dz_overlay "$pf"
wait_for 5 overlays 1 || true
ob=$(overlay_block)
wait_for 5 "fg_name $ob" dissonauro || true
sleep 0.5
rex "${X[@]}" send -b "$ob" p >/dev/null; sleep 0.3
rex "${X[@]}" send -b "$ob" f >/dev/null
wait_for 5 overlays 0 && ok "f closes the overlay" || bad "f closes the overlay: $(overlays) left"
wait_for 5 floated 1 && ok "f floats the pane" || bad "f floats the pane: $(floated) float(s) hold it"
check "f puts the float at the overlay's float bounds" "$(pf_bounds)" '[[0.05,0.05,0.9,0.9]]'

# The bar (docs/overlay.md, "Bar style"): the config is set to the bar for these
# checks, then set back. The overlay's own float is along the bottom, at the
# default bar_height of 0.12; a navigatr moves it to the panel's bounds and esc
# gives the bar back.
echo "bar style"
sed -i 's/setup({ icons = "plain"/setup({ style = "bar", icons = "plain"/' "$dir/init.lua"
rex "${X[@]}" config reload >/dev/null 2>&1
own_bounds() { view | jq -c --arg b "$(overlay_block)" '[.windows[0].layers[] | select(.kind != "tiled") | select(any(.blocks[]; .block_id == $b)) | .bounds] | first // []'; }
bar_ok() { own_bounds | jq -r 'if length == 4 and .[0] == 0 and .[2] == 1 and ((.[1] + .[3]) - 1 | fabs) < 0.000001 and .[3] > 0 and .[3] < 0.2 then "yes" else "no" end'; }
# The bar's rule on the first row, and the breadcrumb with a key on the row under
# it: one full keys row. The capture is the terminal's grid, not clipped to the
# float, so this shows the bar's rows, not the float's height (the Go tests cover
# the row counts).
bar_rows() { screen | sed -n '1,2p' | awk 'NR == 1 && /^─/ { r = 1 } NR == 2 && /dissonauro › panes │ v split right/ { k = 1 } END { print (r && k) ? "yes" : "no" }'; }
run dz_overlay "$shell"
wait_for 5 overlays 1 || true
ob=$(overlay_block)
wait_for 5 "fg_name $ob" dissonauro || true
sleep 0.5
wait_for 5 bar_ok yes && ok "the bar is along the bottom, a few rows high" || bad "the bar is along the bottom: $(own_bounds)"
# The version note of the old launcher takes the bar's lines until a layer opens.
rex "${X[@]}" send -b "$ob" p >/dev/null; sleep 0.3
wait_for 5 bar_rows yes && ok "the bar draws its rule, then the breadcrumb and a key" || bad "the bar draws its rule, then the breadcrumb and a key: $(screen)"
rex "${X[@]}" send-key -b "$ob" esc >/dev/null; sleep 0.3
rex "${X[@]}" send-key -b "$ob" j >/dev/null; sleep 0.3
wait_for 5 own_bounds '[0.15,0.15,0.7,0.7]' || true
check "j moves the float to the panel's bounds" "$(own_bounds)" '[0.15,0.15,0.7,0.7]'
rex "${X[@]}" send-key -b "$ob" esc >/dev/null; sleep 0.3
wait_for 5 bar_ok yes && ok "esc gives the bar back" || bad "esc gives the bar back: $(own_bounds)"
rex "${X[@]}" send-key -b "$ob" ctrl+c >/dev/null
wait_for 5 overlays 0 && ok "ctrl+c closes the bar" || bad "ctrl+c closes the bar: $(overlays) left"
# A bar_height of 0.2 is the bar's height on the return from the panel too: the
# launcher passes its bounds to the binary as DZ_BAR_BOUNDS.
sed -i 's/setup({ style = "bar", icons = "plain"/setup({ style = "bar", bar_height = 0.2, icons = "plain"/' "$dir/init.lua"
rex "${X[@]}" config reload >/dev/null 2>&1
bar_20() { own_bounds | jq -r 'if length == 4 and .[0] == 0 and .[2] == 1 and ((.[1] + .[3]) - 1 | fabs) < 0.000001 and ((.[3] - 0.2) | fabs) < 0.000001 then "yes" else "no" end'; }
run dz_overlay "$shell"
wait_for 5 overlays 1 || true
ob=$(overlay_block)
wait_for 5 "fg_name $ob" dissonauro || true
sleep 0.5
wait_for 5 bar_20 yes && ok "bar_height 0.2 opens the bar at 0.2 of the tab" || bad "bar_height 0.2 opens the bar at 0.2 of the tab: $(own_bounds)"
rex "${X[@]}" send-key -b "$ob" j >/dev/null; sleep 0.3
rex "${X[@]}" send-key -b "$ob" esc >/dev/null; sleep 0.3
wait_for 5 bar_20 yes && ok "esc gives the bar back at 0.2" || bad "esc gives the bar back at 0.2: $(own_bounds)"
rex "${X[@]}" send-key -b "$ob" ctrl+c >/dev/null
wait_for 5 overlays 0 && ok "ctrl+c closes the bar at 0.2" || bad "ctrl+c closes the bar at 0.2: $(overlays) left"
sed -i 's/setup({ style = "bar", bar_height = 0.2, icons = "plain"/setup({ icons = "plain"/' "$dir/init.lua"
rex "${X[@]}" config reload >/dev/null 2>&1

echo "launcher icons (lua)"
# The launcher sets DZ_ICONS=plain only when plain is set, and setup
# refuses another value; checked in plain Lua with rex stubbed out.
if command -v luajit >/dev/null; then
  lua_check() { (cd "$root/lua" && luajit -e "package.path='./?.lua;./?/init.lua;'..package.path
rex = { action = function() end, bind = function() end }
$1"); }
  # The icons and the theme go in the float's env, not as flags: an older binary
  # ignores DZ_ICONS and DZ_THEME and starts, where --icons or --theme would stop it.
  check "no --icons flag in the launcher" "$(lua_check 'print((require("dissonauro.overlay").script("dz", "b", "v1"):find("--icons", 1, true)) ~= nil)')" false
  check "no --theme flag in the launcher" "$(lua_check 'print((require("dissonauro.overlay").script("dz", "b", "v1"):find("--theme", 1, true)) ~= nil)')" false
  check "no DZ_ICONS by default" "$(lua_check 'print(require("dissonauro.overlay").env(false, nil, nil, nil, nil, nil, nil) or "none")')" none
  check "no DZ_ICONS for nerd" "$(lua_check 'print(require("dissonauro.overlay").env(false, nil, nil, nil, nil, "nerd") or "none")')" none
  check "DZ_ICONS=plain for plain" "$(lua_check 'print(require("dissonauro.overlay").env(false, nil, nil, nil, nil, "plain").DZ_ICONS)')" plain
  check "no DZ_THEME for macchiato" "$(lua_check 'print(require("dissonauro.overlay").env(false, nil, nil, nil, nil, nil, "macchiato") or "none")')" none
  check "DZ_THEME=terminal for terminal" "$(lua_check 'print(require("dissonauro.overlay").env(false, nil, nil, nil, nil, nil, "terminal").DZ_THEME)')" terminal
  check "the float's env carries the icons and theme" "$(lua_check 'local act, req
rex = { action = function(a) act = a end, bind = function() end,
  call = function() return nil, "no app" end,
  session = { view = function() return { active_window_id = "w", windows = { { window_id = "w", layers = {} } } } end,
    new_layer = function(a) req = a return { block_ids = { "ov" } } end } }
require("dissonauro").setup({ icons = "plain", theme = "terminal" })
act.run({ block_id = "b" })
local e = req.layout.block.options.env
print(e.DZ_ICONS .. " " .. e.DZ_THEME .. " " .. tostring(req.layout.block.options.command[3]:find("--icons", 1, true)))')" "plain terminal nil"
  check "setup refuses a bad icons" "$(lua_check 'print(pcall(require("dissonauro").setup, { icons = "emoji" }))')" 'false	dissonauro: icons must be "nerd" or "plain", got emoji'
  check "setup takes plain" "$(lua_check 'print(pcall(require("dissonauro").setup, { icons = "plain" }))')" true
  check "setup refuses a bad theme" "$(lua_check 'print(pcall(require("dissonauro").setup, { theme = "neon" }))')" 'false	dissonauro: theme must be "macchiato" or "terminal", got neon'
  check "setup takes terminal" "$(lua_check 'print(pcall(require("dissonauro").setup, { theme = "terminal" }))')" true
  # setup refuses an unknown key (a typo would pass silently otherwise), a leader
  # that is not a key name, and overlay_bounds that is not four fractions of the tab.
  check "setup refuses an unknown option" "$(lua_check 'print(pcall(require("dissonauro").setup, { lable = "ctrl+a" }))')" 'false	dissonauro: unknown setup option "lable"'
  check "setup takes overlay_test" "$(lua_check 'print(pcall(require("dissonauro").setup, { overlay_test = { program = "/x" } }))')" true
  check "setup refuses an empty leader" "$(lua_check 'print(pcall(require("dissonauro").setup, { leader = "" }))')" 'false	dissonauro: leader must be a key name such as "ctrl+a"'
  check "setup refuses a leader that is not text" "$(lua_check 'print(pcall(require("dissonauro").setup, { leader = 5 }))')" 'false	dissonauro: leader must be a key name such as "ctrl+a"'
  check "setup takes a leader" "$(lua_check 'print(pcall(require("dissonauro").setup, { leader = "f1" }))')" true
  bounds_err='false	dissonauro: overlay_bounds must be {x, y, w, h} as fractions of the tab, from 0 to 1, with w and h above 0'
  check "setup refuses overlay_bounds of three" "$(lua_check 'print(pcall(require("dissonauro").setup, { overlay_bounds = { 0.1, 0.1, 0.5 } }))')" "$bounds_err"
  check "setup refuses overlay_bounds over 1" "$(lua_check 'print(pcall(require("dissonauro").setup, { overlay_bounds = { 0.1, 0.1, 1.2, 0.5 } }))')" "$bounds_err"
  check "setup refuses overlay_bounds with no width" "$(lua_check 'print(pcall(require("dissonauro").setup, { overlay_bounds = { 0.1, 0.1, 0, 0.5 } }))')" "$bounds_err"
  check "setup refuses text overlay_bounds" "$(lua_check 'print(pcall(require("dissonauro").setup, { overlay_bounds = "all" }))')" "$bounds_err"
  check "setup takes overlay_bounds" "$(lua_check 'print(pcall(require("dissonauro").setup, { overlay_bounds = { 0, 0, 1, 1 } }))')" true
  # The style goes in the float's env, not a flag: an older binary ignores
  # DZ_STYLE and starts (as a panel in the bar's bounds), where --style would stop it.
  check "no --style in the launcher" "$(lua_check 'print((require("dissonauro.overlay").script("dz", "b", "v1", "nerd", "macchiato"):find("--style", 1, true)) ~= nil)')" false
  check "no DZ_STYLE by default" "$(lua_check 'print(require("dissonauro.overlay").env(false, nil, nil, nil) or "none")')" none
  check "no DZ_STYLE for panel" "$(lua_check 'print(require("dissonauro.overlay").env(false, nil, nil, "panel") or "none")')" none
  check "DZ_STYLE=bar for bar" "$(lua_check 'print(require("dissonauro.overlay").env(false, nil, nil, "bar", {0, 0.88, 1, 0.12}).DZ_STYLE)')" bar
  check "DZ_BAR_BOUNDS for bar" "$(lua_check 'print(require("dissonauro.overlay").env(false, nil, nil, "bar", {0, 0.8, 1, 0.2}).DZ_BAR_BOUNDS)')" "0,0.8,1,0.2"
  check "setup refuses a bad style" "$(lua_check 'print(pcall(require("dissonauro").setup, { style = "strip" }))')" 'false	dissonauro: style must be "panel" or "bar", got strip'
  check "setup takes bar" "$(lua_check 'print(pcall(require("dissonauro").setup, { style = "bar" }))')" true
  check "setup refuses a bar_height over 0.4" "$(lua_check 'print(pcall(require("dissonauro").setup, { style = "bar", bar_height = 0.5 }))')" 'false	dissonauro: bar_height must be a number from 0.05 to 0.4, got 0.5'
  check "setup refuses a bar_height under 0.05" "$(lua_check 'print(pcall(require("dissonauro").setup, { bar_height = 0.04 }))')" 'false	dissonauro: bar_height must be a number from 0.05 to 0.4, got 0.04'
  check "setup refuses a text bar_height" "$(lua_check 'print(pcall(require("dissonauro").setup, { bar_height = "tall" }))')" 'false	dissonauro: bar_height must be a number from 0.05 to 0.4, got tall'
  check "setup takes bar_height 0.4" "$(lua_check 'print(pcall(require("dissonauro").setup, { bar_height = 0.4 }))')" true
  # The bar's float opens along the bottom of the tab, whatever overlay_bounds says.
  bar_float() { # setup argument -> the float's bounds
    lua_check 'local act, req
rex = { action = function(a) act = a end, bind = function() end,
  call = function() return nil, "no app" end,
  session = { view = function() return { active_window_id = "w", windows = { { window_id = "w", layers = {} } } } end,
    new_layer = function(a) req = a return { block_ids = { "ov" } } end } }
require("dissonauro").setup('"$1"')
act.run({ block_id = "b" })
print(table.concat(req.bounds, " "))'
  }
  check "the panel float keeps overlay_bounds" "$(bar_float '{}')" "0.15 0.15 0.7 0.7"
  check "the bar float is along the bottom" "$(bar_float '{ style = "bar" }')" "0 0.88 1 0.12"
  check "the bar ignores overlay_bounds" "$(bar_float '{ style = "bar", overlay_bounds = { 0.1, 0.1, 0.5, 0.5 } }')" "0 0.88 1 0.12"
  check "bar_height sets the bar float" "$(bar_float '{ style = "bar", bar_height = 0.2 }')" "0 0.8 1 0.2"
  check "the bar float's env carries its bounds" "$(lua_check 'local act, req
rex = { action = function(a) act = a end, bind = function() end,
  call = function() return nil, "no app" end,
  session = { view = function() return { active_window_id = "w", windows = { { window_id = "w", layers = {} } } } end,
    new_layer = function(a) req = a return { block_ids = { "ov" } } end } }
require("dissonauro").setup({ style = "bar", bar_height = 0.2 })
act.run({ block_id = "b" })
print(req.layout.block.options.env.DZ_BAR_BOUNDS)')" "0,0.8,1,0.2"
  # The leader's float with rex stubbed out: the leader is bound, and the
  # float gets DZ_PASSTHROUGH only when the leader is ctrl+a.
  float_env() { # setup argument -> "<leader> <DZ_PASSTHROUGH, or none>"
    lua_check 'local act, bound, req
rex = { action = function(a) act = a end, bind = function(k, n) bound = { k, n } end,
  call = function() return nil, "no app" end,
  session = { view = function() return { active_window_id = "w", windows = { { window_id = "w", layers = {} } } } end,
    new_layer = function(a) req = a return { block_ids = { "ov" } } end } }
require("dissonauro").setup('"$1"')
act.run({ block_id = "b" })
local e = req.layout.block.options.env
print(bound[1] .. " " .. tostring(e and e.DZ_PASSTHROUGH or "none"))'
  }
  check "default leader is ctrl+a, its float passes it through" "$(float_env '{}')" "ctrl+a ctrl+a"
  check "a custom leader gets no passthrough" "$(float_env '{ leader = "f1" }')" "f1 none"
  # The app's keymap: the launcher passes client.keymap's bindings to the float
  # as DZ_KEYMAP when the app has any, and nothing when it has none, fails,
  # does not encode, or is over 64 KiB. The stub encodes by counting bindings.
  keymap_env() { # rex.call and json.encode bodies -> the DZ_KEYMAP the float gets, or none
    lua_check 'local act, req
rex = { action = function(a) act = a end, bind = function() end,
  call = function(m) assert(m == "client.keymap") '"$1"' end,
  json = { encode = '"$2"' },
  session = { view = function() return { active_window_id = "w", windows = { { window_id = "w", layers = {} } } } end,
    new_layer = function(a) req = a return { block_ids = { "ov" } } end } }
require("dissonauro").setup({})
act.run({ block_id = "b" })
local e = req.layout.block.options.env
print(e and e.DZ_KEYMAP or "none")'
  }
  one='{ bindings = { { keys = { "cmd+d" }, action = "pane.split" } } }'
  check "the float gets the app's keymap as DZ_KEYMAP" "$(keymap_env "return $one, nil" 'function(t) return "{\"bindings\":" .. #t.bindings .. "}" end')" '{"bindings":1}'
  check "no app keymap, no DZ_KEYMAP" "$(keymap_env 'return { bindings = {} }, nil' 'function(t) return "{}" end')" none
  check "a failed call, no DZ_KEYMAP" "$(keymap_env 'return nil, "no answer"' 'function(t) return "{}" end')" none
  check "an unencodable keymap, no DZ_KEYMAP" "$(keymap_env "return $one, nil" 'function(t) return nil, "bad" end')" none
  check "a keymap over 64 KiB, no DZ_KEYMAP" "$(keymap_env "return $one, nil" 'function(t) return string.rep("x", 65537) end')" none
  check "a keymap of 64 KiB is passed" "$(keymap_env "return $one, nil" 'function(t) return string.rep("x", 65536) end' | wc -c)" 65537
  # The app's actions are only those the bindings name, as name, title and
  # category: a catalogue's descriptions and schemas do not count against the
  # 64 KiB, and an empty actions list is left out, not sent as {}.
  two_actions='return { bindings = { { keys = { "cmd+d" }, action = "pane.split" } }, actions = { { name = "pane.split", title = "Split", category = "Pane", description = string.rep("d", 70000), args = { direction = "string" } }, { name = "other.action", title = "Other" } } }, nil'
  summary='function(t) local s = "bindings=" .. #t.bindings .. " actions=" .. tostring(t.actions and #t.actions) for _, a in ipairs(t.actions or {}) do s = s .. " " .. a.name .. "/" .. tostring(a.title) .. "/" .. tostring(a.category) .. "/" .. tostring(a.description) end return s end'
  check "the app's named actions go with their title and category" "$(keymap_env "$two_actions" "$summary")" 'bindings=1 actions=1 pane.split/Split/Pane/nil'
  check "a large action description still gives DZ_KEYMAP" "$(keymap_env "$two_actions" 'function(t) local s = "bindings=" .. #t.bindings for _, a in ipairs(t.actions or {}) do s = s .. (a.description or "") end return s end')" 'bindings=1'
  check "no named action, no actions field" "$(keymap_env 'return { bindings = { { keys = { "cmd+d" }, action = "pane.split" } }, actions = { { name = "other.action" } } }, nil' "$summary")" 'bindings=1 actions=nil'
  check "no actions in the answer, no actions field" "$(keymap_env "return $one, nil" "$summary")" 'bindings=1 actions=nil'
  check "ctrl+a > space gets no passthrough" "$(float_env '{ leader = "ctrl+a > space" }')" "ctrl+a > space none"
  # The leader with a fake Rex that keeps layers and logs each call: "new <target>"
  # per overlay opened, "close <layer>", "focus <layer>", "block.event <block> ctrl+a"
  # for the ctrl+a key press sent to a block. event_err makes that call fail.
  overlay_fake=$(cat <<'LUA'
local act, layers, log, seq, event_err = nil, {}, {}, 0, nil
rex = { action = function(a) act = a end, bind = function() end,
  call = function(m, a)
    if m == "client.keymap" then return {} end
    local p = a.event.payload
    local key = (p.key == "key_a" and p.mods == "ctrl" and p.action == "press") and "ctrl+a" or "?"
    log[#log + 1] = m .. " " .. a.block_id .. " " .. key
    if event_err then return nil, event_err end
    return {}
  end,
  session = {
    view = function() return { active_window_id = "w", windows = { { window_id = "w", layers = layers } } } end,
    new_layer = function(a)
      seq = seq + 1
      local ov = "ov" .. seq
      layers[#layers + 1] = { layer_id = "L" .. seq, kind = "floating", blocks = { { block_id = ov, label = "dz:overlay" } } }
      log[#log + 1] = "new " .. a.layout.block.options.command[3]:match("%-%-target '([^']*)'")
      return { layer_id = "L" .. seq, block_ids = { ov } }
    end,
    set_layer_state = function(a) log[#log + 1] = "focus " .. a.layer_id return {} end,
    focus_block = function(a) log[#log + 1] = "focus_block " .. a.block_id return {} end,
    close_layer = function(a)
      log[#log + 1] = "close " .. a.layer_id
      for i, l in ipairs(layers) do
        if l.layer_id == a.layer_id then table.remove(layers, i) break end
      end
      return {}
    end,
  } }
LUA
)
  check "a leader from another pane replaces the overlay" "$(lua_check "$overlay_fake"'
require("dissonauro").setup({})
act.run({ session_id = "s", block_id = "a" })
act.run({ session_id = "s", block_id = "b" })
print(table.concat(log, " | "))')" "new a | close L1 | new b"
  check "a ctrl+a from inside the overlay goes to the overlay, which passes it on" "$(lua_check "$overlay_fake"'
require("dissonauro").setup({})
act.run({ session_id = "s", block_id = "a" })
act.run({ session_id = "s", block_id = "ov1" })
print(table.concat(log, " | "))')" "new a | block.event ov1 ctrl+a"
  check "a ctrl+a the overlay cannot be sent to closes it" "$(lua_check "$overlay_fake"'
require("dissonauro").setup({})
act.run({ session_id = "s", block_id = "a" })
event_err = "bad_request"
act.run({ session_id = "s", block_id = "ov1" })
print(table.concat(log, " | "))')" "new a | block.event ov1 ctrl+a | close L1"
  check "a ctrl+a from the overlay with a custom leader only focuses it" "$(lua_check "$overlay_fake"'
require("dissonauro").setup({ leader = "f1" })
act.run({ session_id = "s", block_id = "a" })
act.run({ session_id = "s", block_id = "ov1" })
print(table.concat(log, " | "))')" "new a | focus L1"
  check "a ctrl+a after a config reload still reaches the overlay" "$(lua_check "$overlay_fake"'
require("dissonauro").setup({})
act.run({ session_id = "s", block_id = "a" })
package.loaded["dissonauro"] = nil
package.loaded["dissonauro.overlay"] = nil
require("dissonauro").setup({})
act.run({ session_id = "s", block_id = "ov1" })
print(table.concat(log, " | "))')" "new a | block.event ov1 ctrl+a"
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

echo "leader ctrl+a passes through"
# A pane beside the shell runs cat -v in raw mode, so a ctrl+a that reaches it
# shows as ^A (raw mode also stops the terminal echoing it). It is split in the
# shell's window, where overlays() looks.
pt=$(rex "${X[@]}" run -s "$sid" -b "$shell" --split=right --json -- sh -c 'stty raw -echo; cat -v' | jq -r '.block_ids[0]')
sleep 0.5
run dz_overlay "$pt"
wait_for 5 overlays 1 || true
check "opens over the pane" "$(overlays)" "1"
ob=$(overlay_block)
rex "${X[@]}" send-key -b "$ob" ctrl+a >/dev/null
wait_for 5 overlays 0 && ok "ctrl+a closes the overlay" || bad "ctrl+a closes the overlay: $(overlays) left"
pane_has_ctrl_a() { rex "${X[@]}" block capture -b "$pt" 2>/dev/null | grep -qF '^A' && echo yes || echo no; }
wait_for 5 pane_has_ctrl_a yes && ok "the pane gets a ctrl+a" || bad "the pane gets a ctrl+a: $(rex "${X[@]}" block capture -b "$pt" 2>/dev/null)"

echo "leader ctrl+a taken by the client (rex do dz_overlay in the overlay)"
# The client runs the leader before the overlay sees the key, so the action
# runs with the overlay focused and the launcher sends the ctrl+a to the
# overlay, which types it into its target.
ctrl_a_count() { rex "${X[@]}" block capture -b "$pt" 2>/dev/null | grep -o '\^A' | wc -l | tr -d ' '; }
before=$(ctrl_a_count)
run dz_overlay "$pt"
wait_for 5 overlays 1 || true
ob=$(overlay_block)
wait_for 5 "fg_name $ob" dissonauro || true
sleep 0.5
run dz_overlay "$ob"
wait_for 5 overlays 0 && ok "the leader closes the overlay" || bad "the leader closes the overlay: $(overlays) left"
wait_for 5 ctrl_a_count $((before + 1)) && ok "the pane gets a ctrl+a from the leader" || bad "the pane gets a ctrl+a from the leader: $(ctrl_a_count) ^A"

echo "leader ctrl+a taken by the client after the target moved"
# The overlay opens over pa, moves its target right to pt with a navigation key,
# then the client takes the leader. The ctrl+a goes to pt, the current target,
# and not to pa, the pane the overlay opened over.
pa=$(rex "${X[@]}" run -s "$sid" -b "$shell" --split=below --json -- sh -c 'stty raw -echo; cat -v' | jq -r '.block_ids[0]')
sleep 0.5
pa_count() { rex "${X[@]}" block capture -b "$pa" 2>/dev/null | grep -o '\^A' | wc -l | tr -d ' '; }
before=$(ctrl_a_count)
run dz_overlay "$pa"
wait_for 5 overlays 1 || true
ob=$(overlay_block)
wait_for 5 "fg_name $ob" dissonauro || true
sleep 0.5
rex "${X[@]}" send -b "$ob" n >/dev/null; sleep 0.3
rex "${X[@]}" send -b "$ob" l >/dev/null; sleep 0.3
run dz_overlay "$ob"
wait_for 5 overlays 0 && ok "the leader closes the overlay after a move" || bad "the leader closes the overlay after a move: $(overlays) left"
wait_for 5 ctrl_a_count $((before + 1)) && ok "the pane moved to gets the ctrl+a" || bad "the pane moved to gets the ctrl+a: $(ctrl_a_count) ^A"
check "the pane the overlay opened over gets none" "$(pa_count)" "0"

echo "last place (tab) and scratch float"
# The shell's tab is the first; a second tab is made, the overlay goes to it
# with t 2, and tab from there must return to the shell in the first tab.
w1=$(view | jq -r '.active_window_id')
w2b=$(rex "${X[@]}" api call -s "$sid" session.new_window '{"layout":{"block":{"flavor":"com.superlogical.terminal.shell"}}}' | jq -r '.block_ids[0]')
rex "${X[@]}" api call -s "$sid" session.focus_block "{\"block_id\":\"$shell\"}" >/dev/null
check "the shell's tab is active again" "$(view | jq -r '.active_window_id')" "$w1"
open_overlay
rex "${X[@]}" send -b "$ob" t >/dev/null; sleep 0.3
rex "${X[@]}" send -b "$ob" 2 >/dev/null
wait_for 5 overlays 0 && ok "the overlay goes when a tab is picked" || bad "the overlay goes when a tab is picked: $(overlays) left"
check "tab 2 is active" "$(view | jq -r '.active_window_id')" "$(view | jq -r '.windows[1].window_id')"
run dz_overlay "$w2b"
overlay_any() { view | jq '[.windows[].layers[] | select(.kind != "tiled") | select(any(.blocks[]; .label == "dz:overlay"))] | length'; }
wait_for 5 overlay_any 1 || true
ob2=$(view | jq -r '[.windows[].layers[] | select(.kind != "tiled") | .blocks[] | select(.label == "dz:overlay") | .block_id] | first // ""')
wait_for 5 "fg_name $ob2" dissonauro || true
sleep 0.5
rex "${X[@]}" send-key -b "$ob2" tab >/dev/null
wait_for 5 overlay_any 0 && ok "tab closes the overlay" || bad "tab closes the overlay: $(overlay_any) left"
check "tab goes back to the shell's tab" "$(view | jq -r '.active_window_id')" "$w1"
check "the history holds the two places" "$(jq -r '.[0].block_id' "$dir/last/last.json" 2>/dev/null)" "$w2b"

# The scratch float: ` opens one in the shell's tab and focuses it; from the
# shell again ` minimizes it; once more restores it. The overlay never closes it.
scratch_floats() { view | jq '[.windows[0].layers[] | select(.kind != "tiled") | select(any(.blocks[]; .label == "dz:scratch"))] | length'; }
scratch_state() { view | jq -r '[.windows[0].layers[] | select(any(.blocks[]; .label == "dz:scratch")) | .state // "normal"] | first // "none"'; }
open_overlay
rex "${X[@]}" send -b "$ob" '`' >/dev/null
wait_for 5 scratch_floats 1 && ok "the scratch key opens the float" || bad "the scratch key opens the float: $(scratch_floats) float(s)"
wait_for 5 overlays 0 && ok "opening it closes the overlay" || bad "opening it closes the overlay: $(overlays) left"
check "the scratch float is shown" "$(scratch_state)" normal
open_overlay
rex "${X[@]}" send -b "$ob" '`' >/dev/null
wait_for 5 scratch_state minimized && ok "from the shell, the scratch key minimizes it" || bad "from the shell, the scratch key minimizes it: $(scratch_state)"
wait_for 5 overlays 0 && ok "minimizing closes the overlay" || bad "minimizing closes the overlay: $(overlays) left"
open_overlay
rex "${X[@]}" send -b "$ob" '`' >/dev/null
wait_for 5 scratch_state normal && ok "the scratch key restores it" || bad "the scratch key restores it: $(scratch_state)"
check "the scratch float is never closed" "$(scratch_floats)" "1"
wait_for 5 overlays 0 || bad "the overlay is still open: $(overlays) left"

echo "layouts: a session from a layout (s l), and this session saved as one (s S)"
# Two tabs, a split with a command in one pane, and a float. The panes' cwd is
# the sandbox dir, so it is a real directory on the server.
cat > "$dir/layouts.json" <<JSON
{"layouts":[{"name":"two-tabs","tabs":[
  {"name":"code","layout":{"split":"right","ratio":0.6,"a":{"cwd":"$dir"},"b":{"label":"logs","command":["sleep","300"]}},
   "floats":[{"bounds":[0.1,0.1,0.8,0.8],"layout":{"label":"dz:scratch"}}]},
  {"name":"more","layout":{"cwd":"$dir"}}
]}]}
JSON
open_overlay
rex "${X[@]}" send -b "$ob" s >/dev/null
rex "${X[@]}" send -b "$ob" l >/dev/null
wait_for 5 "shows two-tabs" yes && ok "the picker lists the layout" || bad "the picker lists the layout: $(screen)"
# enter picks it and asks the name, prefilled; enter again starts the session.
rex "${X[@]}" send-key -b "$ob" enter >/dev/null
rex "${X[@]}" send-key -b "$ob" enter >/dev/null
layout_session() { rex "${X[@]}" api call session.list | jq -r '[.sessions[] | select(.label == "two-tabs") | .session_id] | first // ""'; }
has_layout_session() { [ -n "$(layout_session)" ] && echo yes || echo no; }
wait_for 5 has_layout_session yes || bad "no session named two-tabs was made"
nsid=$(layout_session)
nview() { rex "${X[@]}" api call -s "$nsid" session.view; }
check "the session has the layout's tabs" "$(nview | jq -c '[.windows[].label]')" '["code","more"]'
check "the first tab splits right, 0.6 to the left" \
  "$(nview | jq -c '[.windows[0].layers[] | select(.kind == "tiled") | .layout.split | [.direction, .ratio]][0]')" '["horizontal",0.6]'
check "the float is in the first tab" \
  "$(nview | jq '[.windows[0].layers[] | select(.kind != "tiled") | .blocks[] | select(.label == "dz:scratch")] | length')" "1"
lb=$(nview | jq -r '[.windows[0].layers[].blocks[] | select(.label == "logs") | .block_id] | first // ""')
wait_for 5 "fg_name $lb" sleep && ok "the pane runs its command" || bad "the pane runs its command: $(fg_name "$lb")"
rex "${X[@]}" send-key -b "$ob" ctrl+c >/dev/null 2>&1 || true
wait_for 5 overlays 0 && ok "the overlay closes" || bad "the overlay closes: $(overlays) left"

# Save this session (the shell's, in the first session) as a layout: the name
# is typed over the prefilled label.
open_overlay
rex "${X[@]}" send -b "$ob" s >/dev/null
rex "${X[@]}" send -b "$ob" S >/dev/null
rex "${X[@]}" send-key -b "$ob" ctrl+u >/dev/null
rex "${X[@]}" send -b "$ob" saved >/dev/null
rex "${X[@]}" send-key -b "$ob" enter >/dev/null
saved_msg() { screen | grep -qF "saved layout saved" && echo yes || echo no; }
wait_for 5 saved_msg yes && ok "saves the session as a layout" || bad "saves the session as a layout: $(screen)"
check "the file is valid JSON" "$(jq -e . "$dir/layouts.json" >/dev/null && echo yes)" yes
check "the saved layout has this session's tabs" \
  "$(jq -r '.layouts[] | select(.name == "saved") | .tabs | length' "$dir/layouts.json")" "$(view | jq '.windows | length')"
check "the other layout is kept" "$(jq -r '.layouts | map(.name) | join(",")' "$dir/layouts.json")" "two-tabs,saved"
rex "${X[@]}" send-key -b "$ob" ctrl+c >/dev/null
wait_for 5 overlays 0 || bad "the overlay is still open: $(overlays) left"

echo "hosts sync: this server's hosts list copied to B and C"
# The source is a hosts file naming B and C by their sockets: a label would be
# resolved by DNS, and a real machine could have that name.
cat > "$dir/sync-hosts" <<EOF
box unix://$sockb
c unix://$sockc
EOF
# B starts with a stale host: a sync keeps it, and only --prune removes it.
rex "${XB[@]}" api call hosts.put "{\"host\":{\"label\":\"stale\",\"endpoints\":[\"unix://$dir/gone.sock\"]}}" >/dev/null
hosts_of() { rex "$@" api call hosts.list | jq -r '[.hosts[]?.label] | sort | join(",")'; }
check "a dry run names what would change" \
  "$("$dir/bin/dissonauro" hosts sync --dry-run --hosts-file "$dir/sync-hosts" | paste -sd'|' -)" \
  "box: would sync (+1 ~0 -0)|  + c unix://$sockc|c: would sync (+1 ~0 -0)|  + box unix://$sockb"
check "a dry run with --prune names the stale host too" \
  "$("$dir/bin/dissonauro" hosts sync --dry-run --prune --hosts-file "$dir/sync-hosts" | paste -sd'|' -)" \
  "box: would sync (+1 ~0 -1)|  + c unix://$sockc|  - stale unix://$dir/gone.sock|c: would sync (+1 ~0 -0)|  + box unix://$sockb"
check "a dry run writes nothing" "$(hosts_of "${XB[@]}")" "stale"
check "a sync prints one line per host" \
  "$("$dir/bin/dissonauro" hosts sync --hosts-file "$dir/sync-hosts" | paste -sd'|' -)" \
  "box: synced (+1 ~0 -0)|c: synced (+1 ~0 -0)"
check "B lists C and keeps the stale host" "$(hosts_of "${XB[@]}")" "c,stale"
check "C lists B" "$(hosts_of "${XC[@]}")" "box"
check "B's entry for C reaches C" \
  "$(rex "${XB[@]}" api call hosts.list | jq -r '.hosts[] | select(.label == "c") | .endpoints[0]')" "unix://$sockc"
check "a sync with --prune removes the stale host" \
  "$("$dir/bin/dissonauro" hosts sync --prune --hosts-file "$dir/sync-hosts" | paste -sd'|' -)" \
  "box: synced (+0 ~0 -1)|c: already in sync"
check "B lists only C after the prune" "$(hosts_of "${XB[@]}")" "c"
check "a second sync is already in sync" \
  "$("$dir/bin/dissonauro" hosts sync --hosts-file "$dir/sync-hosts" | paste -sd'|' -)" \
  "box: already in sync|c: already in sync"

echo "hosts sync from this server's own list: it names itself and is never written"
# This server's list (A, REX_SERVER) names B and C, and itself by its host_id.
# No hosts file: the source is A's hosts.list, as on a real server.
hostid=$(rex "${X[@]}" api call server.status | jq -r .host_id)
rex "${X[@]}" api call hosts.put "{\"host\":{\"label\":\"box\",\"endpoints\":[\"unix://$sockb\"]}}" >/dev/null
rex "${X[@]}" api call hosts.put "{\"host\":{\"label\":\"c\",\"endpoints\":[\"unix://$sockc\"]}}" >/dev/null
rex "${X[@]}" api call hosts.put "{\"host\":{\"label\":\"self\",\"endpoints\":[\"unix://$sock\"],\"host_id\":\"$hostid\"}}" >/dev/null
check "a sync from this server's list names itself and syncs the others" \
  "$("$dir/bin/dissonauro" hosts sync | paste -sd'|' -)" \
  "box: synced (+1 ~0 -0)|c: synced (+1 ~0 -0)|self: this server"
check "this server keeps its own list" "$(hosts_of "${X[@]}")" "box,c,self"
check "B lists this server and C" "$(hosts_of "${XB[@]}")" "c,self"
check "C lists this server and B" "$(hosts_of "${XC[@]}")" "box,self"
check "B's entry for this server reaches it" \
  "$(rex -S "$(rex "${XB[@]}" api call hosts.list | jq -r '.hosts[] | select(.label == "self") | .endpoints[0]')" api call server.status | jq -r .host_id)" \
  "$hostid"
check "a second sync from this server's list is already in sync" \
  "$("$dir/bin/dissonauro" hosts sync | paste -sd'|' -)" \
  "box: already in sync|c: already in sync|self: this server"

echo "agent alerts: the watcher, its alert float, and the overlay's w row"
# The watcher shares the overlay's state dir here (DZ_STATE_DIR=$dir/last), as
# it does on a real server, so the w row sees the watcher started from the shell.
export DZ_STATE_DIR="$dir/last"
alerts_state() { "$dir/bin/dissonauro" watch --status | awk '{print $1}'; }
# The watcher is a background process, found by its command line.
watchers() { pgrep -f "dissonauro watch --state-dir $dir/last" | wc -l | tr -d ' '; }
check "the watcher is off at the start" "$(alerts_state)" "off"
check "watch --start turns it on" "$("$dir/bin/dissonauro" watch --start --icons plain)" "agent alerts on"
check "a second watch --start leaves it on" "$("$dir/bin/dissonauro" watch --start)" "agent alerts on"
check "exactly one watcher process" "$(watchers)" "1"
check "the status names that process, as the lock does" \
  "$("$dir/bin/dissonauro" watch --status)" "on (pid $(pgrep -f "dissonauro watch --state-dir $dir/last"))"
check "the watcher is not a Rex session" "$(rex "${X[@]}" session ls | awk '$1 == "dz-watch"' | wc -l | tr -d ' ')" "0"
check "its log says it is on" "$(grep -qF 'agent alerts on' "$dir/last/watch.log" && echo yes || echo no)" "yes"
al=$(rex "${X[@]}" new alerted --json | jq -r .session_id)
alb=$(rex "${X[@]}" block ls -s "$al" --json | jq -r '.blocks[0].block_id')
# Working, then blocked: the change into blocked is what alerts.
printf '#!/bin/sh\nprintf "\\033]7501;state=working:app=dzdemo\\007"\nsleep 1\nprintf "\\033]7501;state=blocked:app=dzdemo\\007"\nsleep 60\n' > "$dir/alert.sh"
chmod +x "$dir/alert.sh"
rex "${X[@]}" send -b "$alb" "$dir/alert.sh" >/dev/null
rex "${X[@]}" send-key -b "$alb" enter >/dev/null
alert_block() { rex "${X[@]}" api call -s "$al" session.view | jq -r '[.windows[].layers[] | select(.kind != "tiled") | .blocks[] | select(.label == "dz:alert") | .block_id] | first // ""'; }
alert_floats() { rex "${X[@]}" api call -s "$al" session.view | jq '[.windows[].layers[] | select(.kind != "tiled") | .blocks[] | select(.label == "dz:alert")] | length'; }
wait_for 10 alert_floats 1 && ok "a pane that turns blocked opens the alert float" || bad "no alert float: $(alert_floats)"
check "the alert float is in the session's active window" \
  "$(rex "${X[@]}" api call -s "$al" session.view | jq -r '.active_window_id as $a | [.windows[] | select(any(.layers[]; .kind != "tiled" and any(.blocks[]; .label == "dz:alert"))) | .window_id == $a] | first')" "true"
ab=$(alert_block)
# The pane has no title, so the float names it by its app.
shows_alert() { rex "${X[@]}" block capture -b "$ab" --unwrap 2>/dev/null | grep -qF "dzdemo is blocked" && echo yes || echo no; }
wait_for 5 shows_alert yes && ok "the float names the blocked pane" || bad "the float: $(rex "${X[@]}" block capture -b "$ab" --unwrap 2>/dev/null)"
# The watcher was started with --icons plain, so the float draws the plain symbol.
shows_plain() { rex "${X[@]}" block capture -b "$ab" --unwrap 2>/dev/null | grep -qF "◉ dzdemo is blocked" && echo yes || echo no; }
check "the float draws with the icons the watcher was started with" "$(shows_plain)" yes
check "its queue holds the pane" "$(jq -r '.[0].state' "$dir/last/alerts/"session_*.json)" "blocked"
rex "${X[@]}" send-key -b "$ab" esc >/dev/null
wait_for 5 alert_floats 0 && ok "esc closes the alert float" || bad "esc leaves the float: $(alert_floats)"
check "esc empties the queue" "$(ls "$dir/last/alerts/" | grep -c 'json$' || true)" "0"

# The w row of the root: it stops the watcher and starts it again, and says so.
open_overlay
rex "${X[@]}" send -b "$ob" w >/dev/null
wait_for 5 alerts_state off && ok "w turns the watcher off" || bad "w leaves the watcher on"
off_note() { screen | grep -qF 'agent alerts off' && echo yes || echo no; }
wait_for 5 off_note yes && ok "w says so on the message line" || bad "w says nothing: $(screen)"
rex "${X[@]}" send -b "$ob" w >/dev/null
wait_for 5 alerts_state on && ok "w turns it on again" || bad "w leaves the watcher off"
rex "${X[@]}" send -b "$ob" j >/dev/null
places_alerted() { shows alerted; }
wait_for 5 places_alerted yes && ok "places lists the session beside the watcher" || bad "places does not list it: $(screen)"
rex "${X[@]}" send-key -b "$ob" esc >/dev/null
rex "${X[@]}" send-key -b "$ob" ctrl+c >/dev/null
wait_for 5 overlays 0 || bad "ctrl+c leaves the overlay open"
check "watch --stop turns it off" "$("$dir/bin/dissonauro" watch --stop)" "agent alerts off"
wait_for 5 watchers 0 && ok "and the watcher process is gone" || bad "the watcher still runs: $(watchers)"
unset DZ_STATE_DIR

exit $fail
