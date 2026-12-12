-- The overlay launcher: a float running `dissonauro overlay --target <pane>`
-- on the server holding the session (docs/overlay.md, "Launcher").

local util = require("dissonauro.util")

local O = {}

-- version.lua is written by `dissonauro install`; a checkout (make install)
-- has none, so the launcher is "dev" there and the overlay skips the check.
local ok, version = pcall(require, "dissonauro.version")
O.VERSION = ok and type(version) == "string" and version or "dev"

local SHELL_FLAVOR = "com.superlogical.terminal.shell"
O.LABEL = "dz:overlay"

-- bar_bounds are the bar's bounds for a bar h of the tab high (a fraction):
-- along the bottom of the tab (docs/overlay.md, "Bar style").
function O.bar_bounds(h)
  return { 0, 1 - h, 1, h }
end

-- The floating layer in `win` that holds a block labelled `label`.
local function find_layer(win, label)
  for _, layer in ipairs(win.layers or {}) do
    if layer.kind ~= "tiled" then
      for _, b in ipairs(layer.blocks or {}) do
        if b.label == label then
          return layer
        end
      end
    end
  end
end

-- The overlay's own block id in layer.
local function overlay_block(layer)
  for _, b in ipairs(layer.blocks or {}) do
    if b.label == O.LABEL then
      return b.block_id
    end
  end
end

-- sh_quote makes s one single-quoted word for sh.
local function sh_quote(s)
  return "'" .. tostring(s):gsub("'", "'\\''") .. "'"
end

-- script is what the float runs through the login shell (docs/distribution.md,
-- "Bootstrap"): the overlay if dz is found; else, for a released launcher,
-- the release's install.sh pinned to the launcher's version, then the
-- overlay. A dev launcher, or a failed bootstrap, says so and waits for a key.
-- DZ_BASE_URL points at another releases tree; only tests set it.
-- icons "plain" adds `--icons plain`; nerd, the binary's default, adds
-- nothing, so a newer launcher still runs an older binary. theme "terminal"
-- adds `--theme terminal`; macchiato, the binary's default, adds nothing.
function O.script(dz, block_id, version, icons, theme)
  local q = sh_quote
  local lines = {
    "dz=" .. q(dz),
    "wait_key() { printf '\\npress any key to close'; stty -icanon -echo; dd bs=1 count=1 >/dev/null 2>&1; exit 1; }",
    'if ! command -v "$dz" >/dev/null 2>&1; then',
  }
  if version == "dev" then
    table.insert(lines, "  echo 'dissonauro is not installed on this server. Install it with:'")
    table.insert(lines, "  echo '  curl -fsSL https://github.com/lthiagol/dissonauro/releases/latest/download/install.sh | sh'")
    table.insert(lines, "  wait_key")
  else
    table.insert(lines, "  echo " .. q("dissonauro is not installed on this server: installing " .. version))
    table.insert(lines, '  u="${DZ_BASE_URL:-https://github.com/lthiagol/dissonauro/releases}/download/"' .. q(version) .. "/install.sh")
    table.insert(lines, '  s=$(curl -fsSL "$u" 2>/dev/null || wget -qO- "$u") || { echo "cannot download $u"; wait_key; }')
    table.insert(lines, "  DZ_VERSION=" .. q(version) .. ' sh -c "$s" || wait_key')
    table.insert(lines, '  command -v "$dz" >/dev/null 2>&1 || dz="${DZ_BIN_DIR:-$HOME/.local/bin}/dissonauro"')
  end
  table.insert(lines, "fi")
  local exec = 'exec "$dz" overlay --target ' .. q(block_id) .. " --launcher-version " .. q(version)
  if icons == "plain" then
    exec = exec .. " --icons plain"
  end
  if theme == "terminal" then
    exec = exec .. " --theme terminal"
  end
  table.insert(lines, exec)
  return table.concat(lines, "\n")
end

-- KEYMAP_MAX is the largest keymap the launcher passes on (docs/overlay.md,
-- "Native keys"); a bigger one is left out.
local KEYMAP_MAX = 64 * 1024

-- named_actions are the actions of answer that the bindings name, as name,
-- title and category: the overlay needs no more, and a catalogue's
-- descriptions and schemas would only make the keymap too big. nil when no
-- binding names one, so the answer has no actions field.
local function named_actions(bindings, actions)
  if type(actions) ~= "table" then
    return nil
  end
  local named = {}
  for _, b in ipairs(bindings) do
    if type(b.action) == "string" then
      named[b.action] = true
    end
  end
  local out = {}
  for _, a in ipairs(actions) do
    if type(a) == "table" and named[a.name] then
      table.insert(out, { name = a.name, title = a.title, category = a.category })
    end
  end
  if #out == 0 then
    return nil
  end
  return out
end

-- app_keymap is the device app's own keymap as compact JSON, for DZ_KEYMAP:
-- the answer of client.keymap to this launcher, which runs inside the app, so
-- it can hold the app's own shortcuts. Its bindings, and the actions they name.
-- nil when the call fails, has no bindings, does not encode, or is over
-- KEYMAP_MAX. Nothing is said about it: the overlay works without it.
function O.app_keymap()
  local res, err = rex.call("client.keymap", {})
  if err ~= nil or type(res) ~= "table" or type(res.bindings) ~= "table" or #res.bindings == 0 then
    return nil
  end
  local keymap = { bindings = res.bindings, actions = named_actions(res.bindings, res.actions) }
  local ok, json = pcall(rex.json.encode, keymap)
  if not ok or type(json) ~= "string" or #json > KEYMAP_MAX then
    return nil
  end
  return json
end

-- env is the float's environment: the test's env, plus DZ_PASSTHROUGH=ctrl+a
-- when the leader is ctrl+a, so the overlay types a ctrl+a into the pane when
-- it is pressed in the overlay (docs/overlay.md, "Leader"), DZ_KEYMAP when
-- keymap (app_keymap) is given, and when style is "bar", DZ_STYLE=bar and
-- DZ_BAR_BOUNDS, the bar's bounds as x,y,w,h, which the binary goes back to
-- after the panel (panel, the binary's default, adds nothing). Env vars, not
-- flags, so an older binary that does not know them still starts: it ignores
-- them and draws the panel in the bar's bounds. nil when there is none.
function O.env(passthrough, test_env, keymap, style, bounds)
  local env = util.merge({}, test_env)
  if passthrough then
    env.DZ_PASSTHROUGH = "ctrl+a"
  end
  if keymap then
    env.DZ_KEYMAP = keymap
  end
  if style == "bar" then
    env.DZ_STYLE = "bar"
    env.DZ_BAR_BOUNDS = string.format("%g,%g,%g,%g", bounds[1], bounds[2], bounds[3], bounds[4])
  end
  if next(env) == nil then
    return nil
  end
  return env
end

-- The key press for ctrl+a, in the key shape of rex api describe client.key,
-- which block.event takes too (checked in the sandbox).
local CTRL_A_PRESS = {
  key = "key_a", mods = "ctrl", consumed_mods = "", text = "",
  unshifted_codepoint = 97, composing = false, action = "press",
}

-- A ctrl+a the client took before the overlay saw it (the overlay is focused,
-- so the leader fired from inside it): the key goes to the overlay's own block,
-- so the overlay handles it as a ctrl+a it reads itself. It types it into its
-- current target and closes (docs/overlay.md, "Leader"). If the event cannot
-- be sent, the overlay just closes.
local function pass_through(ctx, layer, own)
  local res, err = rex.call("block.event", {
    session_id = ctx.session_id,
    block_id = own,
    event = { type = "key", payload = CTRL_A_PRESS },
  })
  if err == nil then
    return res
  end
  return util.must(rex.session.close_layer({ layer_id = layer.layer_id }))
end

-- Pressed inside an open one, the leader focuses it, or with ctrl+a passes the
-- key through. Pressed from another pane, it closes the open one and opens one
-- over this pane, since the open one would type into the pane it was opened
-- over.
--
-- test is for the sandbox tests only (setup's overlay_test): { program = path,
-- env = {...} } runs a given binary against a given server. The command runs
-- through the login shell, whose /etc/profile resets PATH, so the program is
-- given by path rather than through env.PATH; env.DZ_BASE_URL and
-- env.DZ_BIN_DIR point a bootstrap at a fake release and a temp dir. Left nil, the block runs `dissonauro` from the login PATH
-- (installing it first if missing) with the server's own environment.
function O.open(ctx, bounds, icons, theme, style, passthrough, test)
  test = test or {}
  local view = util.must(rex.session.view({}))
  local win = util.window_of(view, ctx.block_id)
  if not win then
    error("no window has the focused pane", 0)
  end
  local layer = find_layer(win, O.LABEL)
  if layer then
    local own = overlay_block(layer)
    if ctx.block_id ~= own then
      util.must(rex.session.close_layer({ layer_id = layer.layer_id }))
    elseif passthrough then
      return pass_through(ctx, layer, own)
    else
      return util.must(rex.session.set_layer_state({ layer_id = layer.layer_id, state = "normal", focus = true }))
    end
  end
  local script = O.script(test.program or "dissonauro", ctx.block_id, O.VERSION, icons, theme)
  local keymap = O.app_keymap()
  return util.must(rex.session.new_layer({
    window_id = win.window_id,
    bounds = bounds,
    focus = true,
    layout = {
      block = {
        flavor = SHELL_FLAVOR,
        label = O.LABEL,
        options = {
          command = { "sh", "-c", script },
          env = O.env(passthrough, test.env, keymap, style, bounds),
        },
      },
    },
  }))
end

return O
