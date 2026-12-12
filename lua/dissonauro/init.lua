-- dissonauro: the launcher of the overlay for Rex.
--
--   require("dissonauro").setup({ leader = "ctrl+a", icons = "nerd", theme = "macchiato" })
--
-- icons is "nerd" (Nerd Font glyphs, the default) or "plain" (UTF-8 symbols,
-- for a font without them). theme is "macchiato" (Catppuccin, the default) or
-- "terminal" (the terminal's own colours).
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

function M.setup(user)
  local opts = util.merge({
    leader = "ctrl+a",
    overlay_bounds = { 0.15, 0.15, 0.7, 0.7 },
    icons = "nerd",
    theme = "macchiato",
  }, user)
  if opts.icons ~= "nerd" and opts.icons ~= "plain" then
    error('dissonauro: icons must be "nerd" or "plain", got ' .. tostring(opts.icons), 0)
  end
  if opts.theme ~= "macchiato" and opts.theme ~= "terminal" then
    error('dissonauro: theme must be "macchiato" or "terminal", got ' .. tostring(opts.theme), 0)
  end

  rex.action({
    name = "dz_overlay", title = "Managr", category = "Managr",
    run = function(ctx)
      return overlay.open(ctx, opts.overlay_bounds, opts.icons, opts.theme, opts.leader == "ctrl+a", opts.overlay_test)
    end,
  })
  rex.bind(opts.leader, "dz_overlay")
end

return M
