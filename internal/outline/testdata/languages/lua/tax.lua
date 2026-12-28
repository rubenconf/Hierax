local M = {}

local function round_up(x) return x end

function M.rate(x)
  return round_up(x)
end

M.exempt = function(x) return x end

return M
