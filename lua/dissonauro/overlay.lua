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

-- Pressed again while one is open in the window, it focuses that one instead
-- of opening a second.
--
-- test is for the sandbox test only (setup's overlay_test): { program = path,
-- env = {...} } runs a given binary against a given server. The command runs
-- through the login shell, whose /etc/profile resets PATH, so the program is
-- given by path rather than through env.PATH. Left nil, the block runs
-- `dissonauro` from the login PATH with the server's own environment.
function O.open(ctx, bounds, test)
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
  return util.must(rex.session.new_layer({
    window_id = win.window_id,
    bounds = bounds,
    focus = true,
    layout = {
      block = {
        flavor = SHELL_FLAVOR,
        label = O.LABEL,
        options = {
          command = {
            test.program or "dissonauro", "overlay", "--target", ctx.block_id,
            "--launcher-version", O.VERSION,
          },
          env = test.env,
        },
      },
    },
  }))
end

return O
