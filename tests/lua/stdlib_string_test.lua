-- string.byte
assert(string.byte("ABC") == 65)
assert(string.byte("ABC", 2) == 66)
assert(string.byte("ABC", -1) == 67)
local b1, b2 = string.byte("ABC", 1, 2)
assert(b1 == 65 and b2 == 66)
local b3, b4 = string.byte("ABC", 2, -1)
assert(b3 == 66 and b4 == 67)
assert(select("#", string.byte("ABC", 2)) == 1)
assert(select("#", string.byte("ABC", 5)) == 0)
assert(select("#", string.byte("ABC", 3, 1)) == 0)
assert(select("#", string.byte("")) == 0)

-- string.char
assert(string.char(65, 66, 67) == "ABC")
assert(string.char() == "")
assert(string.byte(string.char(0)) == 0)
assert(string.byte(string.char(255)) == 255)
assert(not pcall(string.char, -1))
assert(not pcall(string.char, 256))

-- string.format
assert(string.format("100%% done") == "100% done")
assert(string.format("%% %d", 5) == "% 5")
assert(string.format("%c", 65) == "A")
assert(string.byte(string.format("%c", 200)) == 200)
assert(string.format("%4c", 65) == "   A")
assert(string.format("%-4c", 65) == "A   ")
assert(string.format("%d %i %+d %05d", 42, -7, 3, 9) == "42 -7 +3 00009")
assert(string.format("%u", 123) == "123")
assert(string.format("%u", -1) == "18446744073709551615")
assert(string.format("%o %x %X %#x", 8, 255, 255, 255) == "10 ff FF 0xff")
assert(string.format("%.2f", 3.14159) == "3.14")
assert(string.format("%.2e %.2E", 1234.5, 1234.5) == "1.23e+03 1.23E+03")
assert(string.format("%g %G", 0.00001, 0.00001) == "1e-05 1E-05")
assert(string.format("%s %-5s %5s %.3s", "hi", "ab", "ab", "abcdef") == "hi ab       ab abc")
assert(string.format("%s", 123) == "123")

-- %q round-trip via loadstring
local samples = {
	"",
	"hello world",
	'quote "here" and \\backslash\\',
	"line1\nline2\rline3",
	"null\000byte\000123",
	"ctrl\001\007\031\127end",
}
for _, s in ipairs(samples) do
	local q = string.format("%q", s)
	local roundtrip = assert(loadstring("return " .. q))()
	assert(roundtrip == s, "format %q round-trip failed for: " .. q)
end

-- format error cases
assert(not pcall(string.format, "%d"))
assert(not pcall(string.format, "%z", 1))
assert(not pcall(string.format, "trailing %"))

-- Other string functions
assert(string.len("hello") == 5)
assert(string.sub("hello", 2, 4) == "ell")
assert(string.sub("hello", -2) == "lo")
assert(string.rep("ab", 3) == "ababab")
assert(string.reverse("abcd") == "dcba")
assert(string.lower("HeLLo") == "hello")
assert(string.upper("HeLLo") == "HELLO")

local fs, fe = string.find("hello world", "world", 1, true)
assert(fs == 7 and fe == 11)
assert(string.match("foo 123 bar", "%d+") == "123")

local words = {}
for w in string.gmatch("one two three", "%a+") do
	table.insert(words, w)
end
assert(table.concat(words, ",") == "one,two,three")

local replaced, n = string.gsub("a1 b2 c3", "(%a)(%d)", "%2%1")
assert(replaced == "1a 2b 3c" and n == 3)
