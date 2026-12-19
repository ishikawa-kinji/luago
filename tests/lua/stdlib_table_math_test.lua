-- table library
local t = { 3, 1, 4, 1, 5 }
table.insert(t, 9)
assert(#t == 6 and t[6] == 9)
table.insert(t, 2, 2)
assert(t[2] == 2 and #t == 7)
local removed = table.remove(t, 2)
assert(removed == 2 and #t == 6)
assert(table.remove(t) == 9 and #t == 5)
table.sort(t)
assert(table.concat(t, ",") == "1,1,3,4,5")
table.sort(t, function(a, b) return a > b end)
assert(table.concat(t, "-") == "5-4-3-1-1")
assert(table.maxn({ [1] = "a", [10] = "b" }) == 10)

-- math.huge is real +Inf
assert(1 / 0 == math.huge)
assert(math.huge == math.huge + 1)
assert(-math.huge < -1e308)
assert(math.huge > 1e308)

-- math.random / math.randomseed
math.randomseed(12345)
local r1 = math.random()
local r2 = math.random(100)
local r3 = math.random(10, 20)
assert(r1 >= 0 and r1 < 1)
assert(r2 >= 1 and r2 <= 100)
assert(r3 >= 10 and r3 <= 20)
assert(math.random(7, 7) == 7)

-- Deterministic after re-seeding
math.randomseed(12345)
assert(math.random() == r1)
assert(math.random(100) == r2)
assert(math.random(10, 20) == r3)

-- Invalid random intervals raise errors
assert(not pcall(math.random, 0))
assert(not pcall(math.random, -5))
assert(not pcall(math.random, 5, 2))
assert(not pcall(math.random, 1, 2, 3))

-- math.log (1 and 2 args)
assert(math.abs(math.log(math.exp(3)) - 3) < 1e-12)
assert(math.abs(math.log(1000, 10) - 3) < 1e-12)
assert(math.abs(math.log(1024, 2) - 10) < 1e-12)
assert(math.abs(math.log(81, 3) - 4) < 1e-12)

-- Other math functions
assert(math.abs(-5) == 5)
assert(math.floor(3.9) == 3)
assert(math.ceil(3.1) == 4)
assert(math.fmod(7, 3) == 1)
local ip, fp = math.modf(3.25)
assert(ip == 3 and math.abs(fp - 0.25) < 1e-12)
local m, e = math.frexp(8)
assert(math.ldexp(m, e) == 8)
assert(math.pow(2, 10) == 1024)
assert(math.sqrt(81) == 9)
assert(math.min(5, -2, 8) == -2)
assert(math.max(5, -2, 8) == 8)
assert(math.abs(math.sin(0)) < 1e-12)
assert(math.abs(math.cos(0) - 1) < 1e-12)
assert(math.abs(math.deg(math.rad(180)) - 180) < 1e-12)
