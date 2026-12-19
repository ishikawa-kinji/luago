-- Standard Lua 5.1 globals
local required_globals = {
	"string",
	"table",
	"math",
	"io",
	"os",
	"coroutine",
	"package",
	"debug",
	"utf8",
	"bit32",
	"assert",
	"pcall",
	"xpcall",
	"require",
}

for _, name in ipairs(required_globals) do
	assert(_G[name] ~= nil, "missing standard global: " .. name)
end

-- Built-in luago module
local lg = require("luago")
assert(type(lg) == "table", "luago module must be a table")
for _, field in ipairs({ "version", "os", "arch", "go_version" }) do
	assert(type(lg[field]) == "string" and #lg[field] > 0, "invalid luago." .. field)
end

-- Closures
local function make_counter(start)
	local n = start or 0
	return function()
		n = n + 1
		return n
	end
end

local c = make_counter(10)
assert(c() == 11)
assert(c() == 12)

-- Metatables
local vec_mt = {}
vec_mt.__add = function(a, b)
	return setmetatable({ x = a.x + b.x, y = a.y + b.y }, vec_mt)
end
local v1 = setmetatable({ x = 1, y = 2 }, vec_mt)
local v2 = setmetatable({ x = 3, y = 4 }, vec_mt)
local v3 = v1 + v2
assert(v3.x == 4 and v3.y == 6)

-- Coroutines
local co = coroutine.create(function()
	coroutine.yield("first")
	return "second"
end)
local ok1, val1 = coroutine.resume(co)
local ok2, val2 = coroutine.resume(co)
assert(ok1 and val1 == "first")
assert(ok2 and val2 == "second")
assert(coroutine.status(co) == "dead")
