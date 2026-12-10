-- The default layer tree.
--
-- Each layer becomes a Rex mode. Each item is one key in that mode:
--   client = "pane.split.right"   a Rex app action (args = {...} optional)
--   run    = function(ctx) end    Lua, runs on the server
--   layer  = "panes"              enter another layer
--   stay   = true                 keep the mode open after the action
--                                 (repeatable things: focus, resize, next tab)
-- Tools (floating TUIs) are added to the root by init.lua from opts.tools.

local L = {}

L.order = { "root", "panes", "tabs", "sessions", "floats" }

L.layers = {
  root = {
    title = "Managr",
    items = {
      { key = "p", title = "Panes…", layer = "panes" },
      { key = "t", title = "Tabs…", layer = "tabs" },
      { key = "s", title = "Sessions…", layer = "sessions" },
      { key = "f", title = "Floats…", layer = "floats" },
      { key = "j", title = "Go to Anything…", client = "pane.go_to" },
      { key = "a", title = "Activity…", client = "pane.view_activity" },
      { key = ":", title = "Command Palette…", client = "client.palette.toggle" },
    },
  },

  panes = {
    title = "Panes",
    items = {
      { key = "h", client = "pane.focus.left", stay = true },
      { key = "j", client = "pane.focus.down", stay = true },
      { key = "k", client = "pane.focus.up", stay = true },
      { key = "l", client = "pane.focus.right", stay = true },
      { key = "H", client = "pane.move.left", stay = true },
      { key = "J", client = "pane.move.down", stay = true },
      { key = "K", client = "pane.move.up", stay = true },
      { key = "L", client = "pane.move.right", stay = true },
      { key = "v", title = "Split Right", client = "pane.split.right" },
      { key = "s", title = "Split Down", client = "pane.split.down" },
      { key = "a", title = "Split Best Fit", client = "pane.split.auto" },
      { key = "z", title = "Zoom", client = "pane.zoom" },
      { key = "=", title = "Balance Splits", client = "pane.balance" },
      { key = "f", title = "Float This Pane", client = "pane.float" },
      { key = "T", title = "Move to New Tab", client = "pane.move_to_new_tab" },
      { key = "m", title = "Move to Tab…", client = "pane.move_to_tab" },
      { key = "r", title = "Rename Pane", client = "pane.rename" },
      { key = "x", title = "Close Pane", client = "pane.close" },
      { key = "o", title = "Close Other Panes", client = "pane.close_others" },
    },
  },

  tabs = {
    title = "Tabs",
    items = {
      { key = "n", title = "New Tab", client = "client.tab.new" },
      { key = "l", client = "client.tab.next", stay = true },
      { key = "h", client = "client.tab.previous", stay = true },
      { key = "L", client = "client.tab.move.forward", stay = true },
      { key = "H", client = "client.tab.move.backward", stay = true },
      { key = "r", title = "Rename Tab", client = "client.tab.rename" },
      { key = "x", title = "Close Tab", client = "client.tab.close" },
      { key = "o", title = "Close Other Tabs", client = "client.tab.close_others" },
      { key = "]", title = "Move to Next Session", client = "client.tab.move_to_next_session" },
      { key = "[", title = "Move to Previous Session", client = "client.tab.move_to_previous_session" },
      { key = "1", title = "Tab 1", client = "client.tab.goto", args = { index = 1 } },
      { key = "2", title = "Tab 2", client = "client.tab.goto", args = { index = 2 } },
      { key = "3", title = "Tab 3", client = "client.tab.goto", args = { index = 3 } },
      { key = "4", title = "Tab 4", client = "client.tab.goto", args = { index = 4 } },
      { key = "5", title = "Tab 5", client = "client.tab.goto", args = { index = 5 } },
      { key = "0", title = "Last Tab", client = "client.tab.goto", args = { index = -1 } },
    },
  },

  sessions = {
    title = "Sessions",
    items = {
      { key = "s", title = "Change Session…", client = "session.switch" },
      { key = "n", title = "New Session", client = "session.new" },
      { key = "l", client = "session.next", stay = true },
      { key = "h", client = "session.previous", stay = true },
      { key = "r", title = "Rename Session", client = "session.rename" },
      { key = "x", title = "Close Session", client = "session.close" },
      { key = "u", title = "Undo Close", client = "session.undo_close" },
    },
  },

  floats = {
    title = "Floats",
    items = {
      { key = "n", title = "New Floating Shell", client = "pane.new_floating" },
      { key = "f", title = "Float This Pane", client = "pane.float" },
      { key = "m", title = "Minimize Floating", client = "pane.minimize_floating" },
      { key = "M", title = "Minimize All Floating", client = "pane.minimize_all_floating" },
      -- "space" (pick a float to show) and the tools are added by init.lua.
    },
  },
}

return L
