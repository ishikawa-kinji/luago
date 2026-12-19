-- rawset returns the modified table
local t = {}
local ret = rawset(t, "k", 123)
assert(ret == t and t.k == 123, "rawset must return the table")
assert(rawget(t, "k") == 123)
assert(rawequal(ret, t) == true)
assert(rawequal(t, {}) == false)

-- tonumber without explicit base
assert(tonumber(42) == 42)
assert(tonumber("42") == 42)
assert(tonumber("-42") == -42)
assert(tonumber("+42") == 42)
assert(tonumber("1e5") == 100000)
assert(tonumber("-2.5E-3") == -0.0025)
assert(tonumber(".5") == 0.5)
assert(tonumber("5.") == 5)
assert(tonumber("0xff") == 255)
assert(tonumber("-0x10") == -16)
assert(tonumber("+0X1A") == 26)
assert(tonumber(" \t\n\r\v\f 123 \t\n\r\v\f ") == 123)
assert(tonumber("1_000") == nil)
assert(tonumber("inf") == nil)
assert(tonumber("infinity") == nil)
assert(tonumber("nan") == nil)
assert(tonumber("NaN") == nil)
assert(tonumber("") == nil)
assert(tonumber("   ") == nil)
assert(tonumber("0x") == nil)
assert(tonumber({}) == nil)
assert(tonumber(nil) == nil)
assert(tonumber(true) == nil)

-- tonumber with explicit base (2..36, integers only in Lua 5.1)
assert(tonumber("1010", 2) == 10)
assert(tonumber("ff", 16) == 255)
assert(tonumber("-ff", 16) == -255)
assert(tonumber("z", 36) == 35)
assert(tonumber("10", 10) == 10)
assert(tonumber("-10", 10) == -10)
assert(tonumber(" \r\n\t 1f \t ", 16) == 31)
assert(tonumber("3.5", 10) == nil)
assert(tonumber("0xff", 16) == nil)
assert(tonumber("0x10", 10) == nil)
assert(tonumber("2", 2) == nil)
assert(not pcall(tonumber, "10", 1))
assert(not pcall(tonumber, "10", 37))

-- collectgarbage
local mem = collectgarbage("count")
assert(type(mem) == "number" and mem > 0)
assert(collectgarbage("collect") == 0)
assert(collectgarbage() == 0)
assert(collectgarbage("step") == true)
assert(collectgarbage("stop") == 0)
assert(collectgarbage("restart") == 0)
assert(collectgarbage("setpause", 200) == 0)
assert(collectgarbage("setstepmul", 200) == 0)
assert(not pcall(collectgarbage, "bogus"))

-- select / unpack
assert(select("#", "a", "b", "c") == 3)
local b, c = select(2, "a", "b", "c")
assert(b == "b" and c == "c")
local last = select(-1, 10, 20, 30)
assert(last == 30)
local x, y, z = unpack({ 1, 2, 3 })
assert(x == 1 and y == 2 and z == 3)
local y2, z2 = unpack({ 1, 2, 3 }, 2, 3)
assert(y2 == 2 and z2 == 3)

-- pcall / xpcall
local ok, err = pcall(function() error("boom") end)
assert(not ok and string.find(err, "boom", 1, true))
local xok, xval = xpcall(function() error("kaboom") end, function(e) return "caught:" .. e end)
assert(not xok and string.find(xval, "caught:", 1, true))

-- load / loadstring
local fn = assert(loadstring("return 20 + 22"))
assert(fn() == 42)
local chunks = { "return ", "7 * 6" }
local idx = 0
local lfn = assert(load(function()
	idx = idx + 1
	return chunks[idx]
end))
assert(lfn() == 42)

-- pairs / ipairs / next
local arr = { "a", "b", "c" }
local s = ""
for i, v in ipairs(arr) do
	s = s .. i .. v
end
assert(s == "1a2b3c")
local map = { foo = 1, bar = 2 }
local count = 0
for k, v in pairs(map) do
	assert(map[k] == v)
	count = count + 1
end
assert(count == 2)
assert(next({}) == nil)

-- getfenv / setfenv
local env = { val = 99 }
local function read_val()
	return val
end
setfenv(read_val, env)
assert(getfenv(read_val) == env)
assert(read_val() == 99)
