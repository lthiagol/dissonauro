-- Tools in floating layers, and a picker over the window's floats.
--
-- A tool's float is found again by its block label ("dz:lazygit"), so there is
-- no state to lose on a config reload: the session is the state.

local util = require("dissonauro.util")

local F = {}

local LABEL_PREFIX = "dz:"
local SHELL_FLAVOR = "com.superlogical.terminal.shell"

function F.label(tool)
  return LABEL_PREFIX .. tool.name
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

local function layer_has(layer, block_id)
  for _, b in ipairs(layer.blocks or {}) do
    if b.block_id == block_id then
      return true
    end
  end
  return false
end

local function block_options(tool, cwd)
  return { command = tool.cmd, cwd = cwd }
end

-- Fail with a readable message when the tool's program is not installed,
-- instead of opening a float that only says "command not found".
-- Looked up through the account's login shell, the way a Rex terminal finds
-- its program, since the server's own PATH may be shorter.
local LOOKUP = [[
s=${SHELL:-$(getent passwd "$(id -un)" | cut -d: -f7)}
exec "${s:-/bin/sh}" -lc 'command -v "$1" >/dev/null' sh "$1"
]]

-- rex.exec runs where the config is loaded (the Mac, for the app), while the
-- float runs on the server holding the session (ctx.server). Only check when
-- they are the same machine.
local function require_program(ctx, tool)
  if ctx.server then
    return
  end
  local prog = tool.cmd[1]
  local r = rex.exec({ "sh", "-c", LOOKUP, "sh", prog })
  if not r.ok then
    error(prog .. " is not installed (not on the server's PATH)", 0)
  end
end

-- Show the tool's float, opening it in the pane's directory the first time.
-- Pressed again while the float has focus, it minimizes it; the program keeps
-- running and the next press brings it back as it was.
function F.toggle(ctx, tool, bounds)
  local view = util.must(rex.session.view({}))
  local win = util.window_of(view, ctx.block_id)
  if not win then
    error("no window has the focused pane", 0)
  end
  local layer = find_layer(win, F.label(tool))

  if not layer then
    require_program(ctx, tool)
    return util.must(rex.session.new_layer({
      window_id = win.window_id,
      bounds = bounds,
      focus = true,
      layout = {
        block = {
          flavor = SHELL_FLAVOR,
          label = F.label(tool),
          options = block_options(tool, util.cwd(ctx, ctx.block_id)),
        },
      },
    }))
  end

  if layer.state ~= "minimized" and layer_has(layer, ctx.block_id) then
    return util.must(rex.session.set_layer_state({ layer_id = layer.layer_id, state = "minimized" }))
  end
  return util.must(rex.session.set_layer_state({ layer_id = layer.layer_id, state = "normal", focus = true }))
end

-- The tool in a split to the right of the pane, in its directory.
function F.split(ctx, tool)
  require_program(ctx, tool)
  return util.must(rex.session.new_split({
    anchor_id = ctx.block_id,
    direction = "horizontal",
    side = "after",
    focus = true,
    layout = {
      block = {
        flavor = SHELL_FLAVOR,
        label = tool.name,
        options = block_options(tool, util.cwd(ctx, ctx.block_id)),
      },
    },
  }))
end

-- The overlay: a float running `dissonauro overlay --target <pane>` on the
-- server holding the session. Pressed again while one is open in the window,
-- it focuses that one instead of opening a second.
F.OVERLAY_LABEL = "dz:overlay"

-- test is for the sandbox test only (setup's overlay_test): { program = path,
-- env = {...} } runs a given binary against a given server. The command runs
-- through the login shell, whose /etc/profile resets PATH, so the program is
-- given by path rather than through env.PATH. Left nil, the block runs
-- `dissonauro` from the login PATH with the server's own environment.
function F.overlay(ctx, bounds, test)
  test = test or {}
  local view = util.must(rex.session.view({}))
  local win = util.window_of(view, ctx.block_id)
  if not win then
    error("no window has the focused pane", 0)
  end
  local layer = find_layer(win, F.OVERLAY_LABEL)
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
        label = F.OVERLAY_LABEL,
        options = {
          command = { test.program or "dissonauro", "overlay", "--target", ctx.block_id },
          env = test.env,
        },
      },
    },
  }))
end

-- Pick one of the window's floats, minimized ones included, and show it.
function F.pick(ctx)
  local view = util.must(rex.session.view({}))
  local win = util.window_of(view, ctx.block_id)
  if not win then
    error("no window has the focused pane", 0)
  end
  local items = {}
  for _, layer in ipairs(win.layers or {}) do
    if layer.kind ~= "tiled" then
      local names = {}
      for _, b in ipairs(layer.blocks or {}) do
        names[#names + 1] = util.block_name(b)
      end
      items[#items + 1] = {
        id = layer.layer_id,
        title = table.concat(names, " · "),
        detail = layer.state == "minimized" and "minimized" or nil,
      }
    end
  end
  if #items == 0 then
    error("this tab has no floating panes", 0)
  end
  local id = util.picked(rex.ui.pick({ title = "Floats", items = items }))
  if id then
    util.must(rex.session.set_layer_state({ layer_id = id, state = "normal", focus = true }))
  end
end

return F
