-- dissonauro: the launcher of the overlay for Rex.
--
--   require("dissonauro").setup({ leader = "ctrl+a", icons = "nerd", theme = "macchiato" })
--
-- icons is "nerd" (Nerd Font glyphs, the default) or "plain" (UTF-8 symbols,
-- for a font without them). theme is "macchiato" (Catppuccin, the default) or
-- "terminal" (the terminal's own colours). style is "panel" (the default, a
-- framed float at overlay_bounds) or "bar" (a thin float along the bottom of
-- the tab, which overlay_bounds does not apply to; docs/overlay.md, "Bar style").
-- bar_height is the bar's height as a fraction of the tab, from 0.05 to 0.4
-- (default 0.12).
--
-- The leader runs dz_overlay, which opens the overlay (the `dissonauro`
-- binary on the server) in a float. With the leader ctrl+a, a ctrl+a pressed
-- in the overlay goes to the pane instead (docs/overlay.md, "Leader").
-- Everything else lives in that binary, so this file rarely changes on the
-- machines it is copied to. dz_overlay is also in the command palette as
-- "Managr", for touch devices.

local util = require("dissonauro.util")
local overlay = require("dissonauro.overlay")

local M = {}

-- The options setup takes. overlay_test is the sandbox tests' hook (docs/overlay.md,
-- "Launcher"); any other key is refused, so a typo does not pass silently.
local OPTIONS = {
  leader = true, overlay_bounds = true, icons = true, theme = true,
  style = true, bar_height = true, overlay_test = true,
}

-- check_options refuses an unknown key, naming the first in order.
local function check_options(user)
  local unknown = {}
  for k in pairs(user or {}) do
    if not OPTIONS[k] then
      table.insert(unknown, tostring(k))
    end
  end
  table.sort(unknown)
  if #unknown > 0 then
    error('dissonauro: unknown setup option "' .. unknown[1] .. '"', 0)
  end
end

-- bounds_ok: overlay_bounds is {x, y, w, h}, fractions of the tab from 0 to 1,
-- with a width and a height above 0. (NaN fails every comparison, so it is refused.)
local function bounds_ok(b)
  if type(b) ~= "table" or #b ~= 4 then
    return false
  end
  for i = 1, 4 do
    if not (type(b[i]) == "number" and b[i] >= 0 and b[i] <= 1) then
      return false
    end
  end
  return b[3] > 0 and b[4] > 0
end

function M.setup(user)
  check_options(user)
  local opts = util.merge({
    leader = "ctrl+a",
    overlay_bounds = { 0.15, 0.15, 0.7, 0.7 },
    icons = "nerd",
    theme = "macchiato",
    style = "panel",
    bar_height = 0.12,
  }, user)
  if type(opts.leader) ~= "string" or opts.leader == "" then
    error('dissonauro: leader must be a key name such as "ctrl+a"', 0)
  end
  if not bounds_ok(opts.overlay_bounds) then
    error("dissonauro: overlay_bounds must be {x, y, w, h} as fractions of the tab, from 0 to 1, with w and h above 0", 0)
  end
  if opts.icons ~= "nerd" and opts.icons ~= "plain" then
    error('dissonauro: icons must be "nerd" or "plain", got ' .. tostring(opts.icons), 0)
  end
  if opts.theme ~= "macchiato" and opts.theme ~= "terminal" then
    error('dissonauro: theme must be "macchiato" or "terminal", got ' .. tostring(opts.theme), 0)
  end
  if opts.style ~= "panel" and opts.style ~= "bar" then
    error('dissonauro: style must be "panel" or "bar", got ' .. tostring(opts.style), 0)
  end
  local h = opts.bar_height
  if type(h) ~= "number" or not (h >= 0.05 and h <= 0.4) then
    error("dissonauro: bar_height must be a number from 0.05 to 0.4, got " .. tostring(h), 0)
  end
  local bounds = opts.overlay_bounds
  if opts.style == "bar" then
    bounds = overlay.bar_bounds(h)
  end

  rex.action({
    name = "dz_overlay", title = "Managr", category = "Managr",
    run = function(ctx)
      return overlay.open(ctx, bounds, opts.icons, opts.theme, opts.style, opts.leader == "ctrl+a", opts.overlay_test)
    end,
  })
  rex.bind(opts.leader, "dz_overlay")
end

return M
