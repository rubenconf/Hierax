local kinds = { type = function(x) return x end }
local function mine(x) return type(x) end
local function early(x) return select(x) end
local later
local function calls(x) return later(x) end
later = function(x) return x end
local function select(x) return mine(x) end
