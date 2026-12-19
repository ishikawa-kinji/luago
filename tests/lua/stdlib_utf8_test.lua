-- Global and require("utf8") point to the same module
assert(require("utf8") == utf8)
assert(type(utf8.charpattern) == "string" and #utf8.charpattern > 0)

-- utf8.char
assert(utf8.char(65, 66, 67) == "ABC")
assert(utf8.char(0xE4, 0xF6, 0xFC, 0xDF) == "äöüß")
assert(utf8.char(0x1F680) == "🚀")
assert(utf8.char() == "")
assert(not pcall(utf8.char, -1))
assert(not pcall(utf8.char, 0x110000))

-- utf8.len
assert(utf8.len("") == 0)
assert(utf8.len("hello") == 5)
assert(utf8.len("äöüß") == 4)
assert(utf8.len("日本語") == 3)
assert(utf8.len("🚀") == 1)
assert(utf8.len("Hällo 🚀") == 7)
assert(utf8.len("äöüß", 3, 6) == 2) -- öü

-- invalid UTF-8 returns nil, byte_pos
local bad = "ab\255cd"
local len, pos = utf8.len(bad)
assert(len == nil and pos == 3, "expected nil, 3 got " .. tostring(len) .. ", " .. tostring(pos))

-- utf8.codepoint
local c1, c2, c3, c4 = utf8.codepoint("äöüß", 1, -1)
assert(c1 == 0xE4 and c2 == 0xF6 and c3 == 0xFC and c4 == 0xDF)
assert(utf8.codepoint("🚀") == 0x1F680)
assert(utf8.codepoint("A") == 65)
assert(not pcall(utf8.codepoint, "\255"))

-- utf8.codes
local collected = {}
for p, code in utf8.codes("Aä🚀") do
	table.insert(collected, p .. ":" .. code)
end
assert(table.concat(collected, ",") == "1:65,2:228,4:128640",
	"unexpected utf8.codes: " .. table.concat(collected, ","))
assert(not pcall(function()
	for _ in utf8.codes("ok\128") do end
end))

-- utf8.offset
local s = "Aä🚀Z" -- bytes: A=1, ä=2..3, 🚀=4..7, Z=8 (len=8)
assert(utf8.offset(s, 1) == 1)
assert(utf8.offset(s, 2) == 2)
assert(utf8.offset(s, 3) == 4)
assert(utf8.offset(s, 4) == 8)
assert(utf8.offset(s, 5) == 9)
assert(utf8.offset(s, 6) == nil)
assert(utf8.offset(s, -1) == 8)
assert(utf8.offset(s, -2) == 4)
assert(utf8.offset(s, -3) == 2)
assert(utf8.offset(s, -4) == 1)
assert(utf8.offset(s, -5) == nil)
assert(utf8.offset(s, 0, 6) == 4) -- inside 🚀
assert(utf8.offset(s, 0, 3) == 2) -- inside ä
assert(utf8.offset(s, 0, 9) == 9)
assert(not pcall(utf8.offset, s, 1, 3)) -- continuation byte
assert(not pcall(utf8.offset, s, 1, 99)) -- out of range
