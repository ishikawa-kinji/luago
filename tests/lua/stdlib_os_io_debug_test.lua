local lg = require("luago")

-- os.date("*t")
local now_tbl = os.date("*t")
assert(type(now_tbl) == "table")
assert(now_tbl.yday >= 1 and now_tbl.yday <= 366, "invalid yday: " .. tostring(now_tbl.yday))
assert(type(now_tbl.isdst) == "boolean", "isdst must be boolean")

-- os.date("!*t", 0) -> 1970-01-01 00:00:00 UTC (Thursday)
local epoch = os.date("!*t", 0)
assert(epoch.year == 1970 and epoch.month == 1 and epoch.day == 1)
assert(epoch.hour == 0 and epoch.min == 0 and epoch.sec == 0)
assert(epoch.wday == 5)
assert(epoch.yday == 1)
assert(epoch.isdst == false)

-- os.date strftime
local formatted = os.date("!%Y-%m-%d %H:%M:%S %a %A %b %B %j %w %u %x %X %%", 0)
assert(formatted == "1970-01-01 00:00:00 Thu Thursday Jan January 001 4 4 01/01/70 00:00:00 %",
	"unexpected strftime: " .. formatted)

-- os.time
local ts = os.time({ year = 2024, month = 6, day = 15, hour = 12, min = 30, sec = 45 })
local rt = os.date("*t", ts)
assert(rt.year == 2024 and rt.month == 6 and rt.day == 15)
assert(rt.hour == 12 and rt.min == 30 and rt.sec == 45)
assert(os.difftime(ts + 100, ts) == 100)
assert(os.clock() >= 0)

-- Missing required fields in os.time
assert(not pcall(os.time, { month = 1, day = 1 }))
assert(not pcall(os.time, { year = 2024, day = 1 }))
assert(not pcall(os.time, { year = 2024, month = 1 }))

-- os.setlocale
assert(os.setlocale() == "C")
assert(os.setlocale(nil) == "C")
assert(os.setlocale("") == "C")
assert(os.setlocale("C") == "C")
assert(os.setlocale("C", "numeric") == "C")
assert(os.setlocale("nonexistent_locale_xyz") == nil)
assert(not pcall(os.setlocale, "C", "invalid_category"))

-- os.execute
assert(os.execute() ~= 0)
if lg.os == "windows" then
	assert(os.execute("exit /b 0") == 0)
	assert(os.execute("exit /b 3") == 3)
else
	assert(os.execute("exit 0") == 0)
	assert(os.execute("exit 3") == 3)
end

-- os.tmpname, os.rename, os.remove + io.open / io.lines / file:lines (>6000 byte line)
local tmp1 = os.tmpname()
local tmp2 = os.tmpname()
local ok, err = pcall(function()
	local long_line = string.rep("X", 6500)
	local f = assert(io.open(tmp1, "wb"))
	assert(io.type(f) == "file")
	assert(f:write("first\n" .. long_line .. "\nlast\n"))
	assert(f:close())
	assert(io.type(f) == "closed file")
	assert(io.type("not a file") == nil)

	-- file:lines() handles >6000 byte lines without truncation
	local rf = assert(io.open(tmp1, "rb"))
	local lines1 = {}
	for line in rf:lines() do
		table.insert(lines1, line)
	end
	assert(#lines1 == 3)
	assert(lines1[1] == "first")
	assert(#lines1[2] == 6500 and lines1[2] == long_line)
	assert(lines1[3] == "last")
	assert(rf:close())

	-- io.lines(filename) handles >6000 byte lines without truncation
	local lines2 = {}
	for line in io.lines(tmp1) do
		table.insert(lines2, line)
	end
	assert(#lines2 == 3)
	assert(#lines2[2] == 6500 and lines2[2] == long_line)

	-- os.rename
	os.remove(tmp2)
	assert(os.rename(tmp1, tmp2))
	local rf2 = assert(io.open(tmp2, "rb"))
	assert(rf2:read("*l") == "first")
	rf2:close()
end)
pcall(os.remove, tmp1)
pcall(os.remove, tmp2)
assert(ok, err)

-- io.lines raises error on missing file
assert(not pcall(io.lines, tmp1 .. ".definitely_missing_luago_test"))

-- io.tmpfile
local tf = assert(io.tmpfile())
assert(tf:write("temp-data"))
assert(tf:seek("set", 0) == 0)
assert(tf:read("*a") == "temp-data")
assert(tf:close())

-- io.popen
local pop_cmd = "echo luago_popen_ok"
local pf = assert(io.popen(pop_cmd, "r"))
local out = pf:read("*a")
pf:close()
assert(string.find(out, "luago_popen_ok", 1, true), "unexpected popen output: " .. tostring(out))

-- debug.getinfo (short_src + wrapper frame compensation)
local function sample_fn()
	local info = debug.getinfo(1, "nSl")
	assert(info ~= nil)
	assert(info.name == "sample_fn", "expected sample_fn, got " .. tostring(info.name))
	assert(type(info.short_src) == "string" and #info.short_src > 0)
	return info
end
local fn_info = sample_fn()
assert(fn_info.currentline > 0)

local direct_info = debug.getinfo(sample_fn, "S")
assert(type(direct_info.short_src) == "string" and #direct_info.short_src > 0)

-- debug.traceback
local function inner()
	return debug.traceback("boom", 1)
end
local tb = inner()
assert(string.find(tb, "boom", 1, true))
assert(string.find(tb, "inner", 1, true))

-- non-string message returned untouched
local tbl_msg = { code = 42 }
assert(debug.traceback(tbl_msg) == tbl_msg)

-- traceback with coroutine
local co = coroutine.create(function()
	coroutine.yield("paused")
end)
assert(coroutine.resume(co))
local co_tb = debug.traceback(co, "co_msg")
assert(type(co_tb) == "string" and string.find(co_tb, "co_msg", 1, true))

-- debug.getlocal / setlocal / getupvalue / setupvalue
local function test_locals()
	local x = 10
	local name, val = debug.getlocal(1, 1)
	assert(name == "x" and val == 10)
	debug.setlocal(1, 1, 20)
	assert(x == 20)
end
test_locals()

local up = 5
local function inc_up()
	up = up + 1
	return up
end
local uname, uval = debug.getupvalue(inc_up, 1)
assert(uname == "up" and uval == 5)
debug.setupvalue(inc_up, 1, 99)
assert(inc_up() == 100)

-- debug.getmetatable / setmetatable
local protected = setmetatable({}, { __metatable = "locked" })
assert(getmetatable(protected) == "locked")
assert(type(debug.getmetatable(protected)) == "table")
debug.setmetatable(protected, { __index = { ok = true } })
assert(protected.ok == true)
