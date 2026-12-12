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

-- Pressed again while one is open in the window, it focuses that one instead
-- of opening a second.
--
-- test is for the sandbox tests only (setup's overlay_test): { program = path,
-- env = {...} } runs a given binary against a given server. The command runs
-- through the login shell, whose /etc/profile resets PATH, so the program is
-- given by path rather than through env.PATH; env.DZ_BASE_URL and
-- env.DZ_BIN_DIR point a bootstrap at a fake release and a temp dir. Left nil, the block runs `dissonauro` from the login PATH
-- (installing it first if missing) with the server's own environment.
function O.open(ctx, bounds, icons, theme, test)
  test = test or {}
  local view = util.must(rex.session.view({}))
  local win = util.window_of(view, ctx.block_id)
  if not win then
    error("no window has the focused pane", 0)
  end
  local layer = find_layer(win, O.LABEL)
  if layer then
    return util.must(rex.session.set_layer_state({ layer_id = layer.layer_id, state = "normal", focus = true }))
  end
  local script = O.script(test.program or "dissonauro", ctx.block_id, O.VERSION, icons, theme)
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
          env = test.env,
        },
      },
    },
  }))
end

return O
