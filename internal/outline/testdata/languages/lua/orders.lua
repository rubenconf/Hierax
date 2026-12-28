local tax = require("shop.tax")
local Orders = {}

local function price(x)
  return x * 2
end

-- ghost(1) is only a comment
--[[ ghost(1)
     neither is this ]]
function Orders.save(list)
  print "ghost(1)"
  price(2)
  return Orders.total(list)
end

function Orders.total(list)
  local all = each(list, function(x) return price(x) end)
  return tax.rate(all)
end

function Orders:check(x)
  if self:ready(x) then
    return tax.exempt { x }
  end
end

function Orders:ready(x)
  return price(x)
end

Orders.close = function(x)
  return price(x)
end

function Orders.ghost(x) return type(x) end

return Orders
