-- dissonauro: a layered keymap for Rex, built on Rex modes.
--
--   require("dissonauro").setup({ leader = "ctrl+a > space", modes_leader = "ctrl+a > a" })
--
-- The leader opens the overlay (dz_overlay). Every layer is also a Rex mode
-- (dz, dz-panes, ...); modes_leader enters the root.
-- In every layer:  esc back (root: close) · ctrl+c close · ? key hints ·
-- space a picker of the layer's items (the root's lists every layer).

local util = require("dissonauro.util")
local floats = require("dissonauro.floats")
local defaults = require("dissonauro.layers")

local M = {}

M.tools = {
  { key = "g", name = "lazygit", cmd = { "lazygit" } },
  { key = "b", name = "btop", cmd = { "btop" } },
  { key = "y", name = "yazi", cmd = { "yazi" } },
  { key = "h", name = "hunk", cmd = { "hunk", "diff" } },
  { key = "d", name = "lazydocker", cmd = { "lazydocker" } },
}

local CATEGORY = "Managr"
local RESERVED = { esc = true, ["ctrl+c"] = true, ["shift+/"] = true, space = true }

local function mode_name(layer)
  return layer == "root" and "dz" or ("dz-" .. layer)
end

local function queue(name, args)
  if args then
    rex.client.queue(name, args)
  else
    rex.client.queue(name)
  end
end

-- Only a key press comes from inside a mode. From the palette, a picker or
-- the API there is no mode to leave, and the app refuses exit_all then, which
-- cancels every action queued after it.
local function close_modes(ctx)
  if ctx and ctx.origin == "key" then
    rex.client.queue("client.mode.exit_all")
  end
end

local function enter(layer, ctx)
  close_modes(ctx)
  rex.client.queue("client.mode.enter", { name = mode_name(layer) })
end

-- "pane.focus.left" -> "Focus Left": the picker's fallback title. Key hints
-- show the app's own title for a client action.
local function derive_title(item)
  if item.title then
    return item.title
  end
  local parts = {}
  for p in (item.client or "?"):gmatch("[^%.]+") do
    parts[#parts + 1] = p
  end
  local s = table.concat(parts, " ", math.max(2, #parts - 1)):gsub("_", " ")
  return (s:gsub("(%a)(%w*)", function(a, b)
    return a:upper() .. b
  end))
end

-- Do what an item does. ctx is the action's context.
local function perform(item, ctx)
  if item.layer then
    return enter(item.layer, ctx)
  end
  if not item.stay then
    close_modes(ctx)
  end
  if item.client then
    return queue(item.client, item.args)
  end
  if item.run then
    return item.run(ctx)
  end
end

local function build(opts)
  local layers = {}
  for name, def in pairs(defaults.layers) do
    layers[name] = { title = def.title, items = {} }
    for _, it in ipairs(def.items) do
      layers[name].items[#layers[name].items + 1] = it
    end
  end
  local order = {}
  for _, n in ipairs(defaults.order) do
    order[#order + 1] = n
  end

  -- Tools: key toggles the float, shifted key opens it in a split.
  local bounds = opts.float_bounds
  for _, tool in ipairs(opts.tools) do
    if tool.enabled ~= false then
      local t = tool
      local root = layers.root.items
      root[#root + 1] = {
        key = t.key, title = t.name, group = "tools",
        run = function(ctx) return floats.toggle(ctx, t, bounds) end,
      }
      root[#root + 1] = {
        key = t.key:upper(), title = t.name .. " in a split", group = "tools",
        run = function(ctx) return floats.split(ctx, t) end,
      }
    end
  end
  local fl = layers.floats.items
  fl[#fl + 1] = { key = "p", title = "Show a Float…", run = floats.pick }

  -- The user's own layers and items: opts.layers = { name = { title, items } }.
  -- Items of an existing layer are appended; a new layer is added to the root
  -- only if the user gives it a key (opts.layers.x.key).
  for name, def in pairs(opts.layers or {}) do
    if not layers[name] then
      layers[name] = { title = def.title or name, items = {} }
      order[#order + 1] = name
      if def.key then
        local root = layers.root.items
        root[#root + 1] = { key = def.key, title = (def.title or name) .. "…", layer = name }
      end
    end
    for _, it in ipairs(def.items or {}) do
      local items = layers[name].items
      items[#items + 1] = it
    end
  end
  return layers, order
end

-- The picker for a layer. The root's lists every layer's items.
local function picker(layers, order, which)
  return function(ctx)
    local items, map = {}, {}
    local function add(lname, it)
      if it.layer then
        return
      end
      local id = tostring(#items + 1)
      map[id] = it
      local path = (lname == "root" and "" or (layers.root_keys[lname] or "?") .. " ") .. it.key
      items[#items + 1] = {
        id = id,
        title = derive_title(it),
        subtitle = lname == "root" and nil or layers[lname].title,
        detail = path,
      }
    end
    local names = which == "root" and order or { which }
    for _, lname in ipairs(names) do
      for _, it in ipairs(layers[lname].items) do
        add(lname, it)
      end
    end
    close_modes(ctx)
    local id = util.picked(rex.ui.pick({ title = layers[which].title, items = items }))
    if id and map[id] then
      local it = map[id]
      if it.client then
        return queue(it.client, it.args)
      end
      return it.run and it.run(ctx)
    end
  end
end

function M.setup(user)
  local opts = util.merge({
    leader = "ctrl+a > space",
    modes_leader = "ctrl+a > a",
    overlay_bounds = { 0.15, 0.15, 0.7, 0.7 },
    float_bounds = { 0.05, 0.05, 0.9, 0.9 },
  }, user)
  local tools = {}
  for _, t in ipairs(opts.tools or M.tools) do
    tools[#tools + 1] = t
  end
  opts.tools = tools
  for _, extra in ipairs(opts.extra_tools or {}) do
    opts.tools[#opts.tools + 1] = extra
  end

  local layers, order = build(opts)

  -- Which root key opens each layer, for the pickers' key paths.
  layers.root_keys = {}
  for _, it in ipairs(layers.root.items) do
    if it.layer then
      layers.root_keys[it.layer] = it.key
    end
  end

  -- The leader opens the overlay; the modes stay as a fast path.
  rex.action({
    name = "dz_overlay", title = "Managr", category = CATEGORY,
    run = function(ctx) return floats.overlay(ctx, opts.overlay_bounds, opts.overlay_test) end,
  })
  rex.bind(opts.leader, "dz_overlay")
  rex.bind(opts.modes_leader, "client.mode.enter", { name = "dz" })

  rex.action({
    name = "dz_back", title = "Back", category = CATEGORY,
    run = function(ctx) enter("root", ctx) end,
  })

  for _, lname in ipairs(order) do
    local layer = layers[lname]
    local mode = mode_name(lname)
    rex.mode(mode, { exclusive = true })

    -- Fixed keys of every layer.
    rex.bind(mode .. "/esc", lname == "root" and "client.mode.exit_all" or "dz_back")
    rex.bind(mode .. "/ctrl+c", "client.mode.exit_all")
    rex.bind(mode .. "/shift+/", "client.key_hints.show")
    local pick_name = "dz_pick_" .. util.slug(lname)
    rex.action({
      name = pick_name,
      title = lname == "root" and "Managr: Everything…" or ("Managr: " .. layer.title .. "…"),
      category = CATEGORY,
      run = picker(layers, order, lname),
    })
    rex.bind(mode .. "/space", pick_name)

    local seen = {}
    for _, it in ipairs(layer.items) do
      local key = util.key(it.key)
      if RESERVED[key] or seen[key] then
        rex.log("dissonauro: " .. lname .. ": key " .. it.key .. " is taken, skipped")
      else
        seen[key] = true
        local bindkey = mode .. "/" .. key
        if it.client and it.stay then
          -- Straight to the app's action: it repeats natively and the key
          -- hints show the app's own title.
          rex.bind(bindkey, it.client, it.args)
        else
          local name = "dz_" .. util.slug(lname) .. "_" .. util.slug(it.key)
          local item = it
          rex.action({
            name = name,
            title = derive_title(it),
            description = it.description,
            category = CATEGORY,
            run = function(ctx) return perform(item, ctx) end,
          })
          rex.bind(bindkey, name)
        end
      end
    end
  end
end

return M
