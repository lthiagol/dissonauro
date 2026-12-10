local U = {}

-- rex.session.* and rex.call return (nil, err) on failure instead of raising.
-- Raise it, so the action fails visibly instead of doing nothing.
function U.must(res, err)
  if err ~= nil then
    error(tostring(err), 0)
  end
  return res
end

-- The window holding block_id, else the session's active window.
function U.window_of(view, block_id)
  local active
  for _, win in ipairs(view.windows or {}) do
    if win.window_id == view.active_window_id then
      active = win
    end
    for _, layer in ipairs(win.layers or {}) do
      for _, b in ipairs(layer.blocks or {}) do
        if b.block_id == block_id then
          return win
        end
      end
    end
  end
  return active
end

-- Where the pane's foreground program is, so a tool opens in that directory.
function U.cwd(ctx, block_id)
  if not block_id then
    return nil
  end
  local ok, p = pcall(rex.call, "block.method",
    { session_id = ctx.session_id, block_id = block_id, method = "process" })
  if ok and type(p) == "table" then
    local fg = p.foreground or p.child or {}
    return fg.cwd
  end
  return nil
end

function U.block_name(b)
  local label = b.label or ""
  return (label:gsub("^dz:", ""))
end

-- The chosen id of a rex.ui.pick answer, or nil when cancelled or no app
-- could show the prompt. Accepts the shapes the answer may come in.
function U.picked(r)
  if r == nil then
    return nil
  end
  if type(r) == "string" then
    return r
  end
  if type(r) == "table" then
    if r.cancelled then
      return nil
    end
    if type(r.ids) == "table" then
      return r.ids[1]
    end
    if r.id then
      return r.id
    end
    if r[1] then
      return r[1]
    end
  end
  return nil
end

-- Rex key spelling: "H" -> "shift+h", "?" -> "shift+/".
local SHIFTED = { ["?"] = "shift+/", ["<"] = "shift+,", [">"] = "shift+.", [":"] = "shift+;",
  ["_"] = "shift+-", ["!"] = "shift+1", ["{"] = "shift+[", ["}"] = "shift+]" }

function U.key(k)
  if SHIFTED[k] then
    return SHIFTED[k]
  end
  if #k == 1 and k:match("%u") then
    return "shift+" .. k:lower()
  end
  return k
end

-- A name safe for a Rex action ([a-z0-9_]): "H" -> "sh", "[" -> "_5b".
function U.slug(s)
  return (s:gsub("[^a-z0-9]", function(c)
    if c:match("%u") then
      return "s" .. c:lower()
    end
    return string.format("_%02x", c:byte())
  end))
end

function U.merge(dst, src)
  for k, v in pairs(src or {}) do
    dst[k] = v
  end
  return dst
end

return U
