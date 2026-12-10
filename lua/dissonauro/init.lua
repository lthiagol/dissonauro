-- dissonauro: the launcher of the overlay for Rex.
--
--   require("dissonauro").setup({ leader = "ctrl+a > space" })
--
-- The leader runs dz_overlay, which opens the overlay (the `dissonauro`
-- binary on the server) in a float. Everything else lives in that binary, so
-- this file rarely changes on the machines it is copied to. dz_overlay is
-- also in the command palette as "Managr", for touch devices.

local util = require("dissonauro.util")
local overlay = require("dissonauro.overlay")

local M = {}

function M.setup(user)
  local opts = util.merge({
    leader = "ctrl+a > space",
    overlay_bounds = { 0.15, 0.15, 0.7, 0.7 },
  }, user)

  rex.action({
    name = "dz_overlay", title = "Managr", category = "Managr",
    run = function(ctx) return overlay.open(ctx, opts.overlay_bounds, opts.overlay_test) end,
  })
  rex.bind(opts.leader, "dz_overlay")
end

return M
