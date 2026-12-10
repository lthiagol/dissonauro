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

function U.merge(dst, src)
  for k, v in pairs(src or {}) do
    dst[k] = v
  end
  return dst
end

return U
