-- Global and require("bit32") point to the same module
assert(require("bit32") == bit32)

-- band / bor / bxor / bnot / btest
assert(bit32.band() == 0xFFFFFFFF)
assert(bit32.band(0xFF, 0x0F, 0x03) == 0x03)
assert(bit32.band(-1, 0xFF) == 0xFF)

assert(bit32.bor() == 0)
assert(bit32.bor(0x01, 0x04, 0x10) == 0x15)

assert(bit32.bxor() == 0)
assert(bit32.bxor(0xF0, 0x0F) == 0xFF)
assert(bit32.bxor(0xFF, 0xFF) == 0)

assert(bit32.bnot(0) == 0xFFFFFFFF)
assert(bit32.bnot(0xFFFFFFFF) == 0)
assert(bit32.bnot(0xF0F0F0F0) == 0x0F0F0F0F)

assert(bit32.btest(0x0F, 0x02) == true)
assert(bit32.btest(0x0F, 0xF0) == false)
assert(bit32.btest() == true)

-- lshift / rshift / arshift
assert(bit32.lshift(1, 0) == 1)
assert(bit32.lshift(1, 4) == 16)
assert(bit32.lshift(1, 31) == 0x80000000)
assert(bit32.lshift(1, 32) == 0)
assert(bit32.lshift(16, -2) == 4)

assert(bit32.rshift(16, 2) == 4)
assert(bit32.rshift(0x80000000, 31) == 1)
assert(bit32.rshift(0xFFFFFFFF, 32) == 0)
assert(bit32.rshift(1, -4) == 16)

assert(bit32.arshift(0x80000000, 1) == 0xC0000000)
assert(bit32.arshift(0x80000000, 31) == 0xFFFFFFFF)
assert(bit32.arshift(0x80000000, 32) == 0xFFFFFFFF)
assert(bit32.arshift(0x40000000, 32) == 0)
assert(bit32.arshift(1, -3) == 8)

-- lrotate / rrotate
assert(bit32.lrotate(0x80000001, 1) == 0x00000003)
assert(bit32.lrotate(0x12345678, 32) == 0x12345678)
assert(bit32.lrotate(0x12345678, -4) == 0x81234567)

assert(bit32.rrotate(0x00000003, 1) == 0x80000001)
assert(bit32.rrotate(0x12345678, 4) == 0x81234567)
assert(bit32.rrotate(0x12345678, 32) == 0x12345678)

-- extract / replace
assert(bit32.extract(0xABCD, 4, 8) == 0xBC)
assert(bit32.extract(0xABCD, 0) == 1)
assert(bit32.extract(0xABCD, 1) == 0)
assert(bit32.extract(0xFFFFFFFF, 0, 32) == 0xFFFFFFFF)

assert(bit32.replace(0xABCD, 0x12, 4, 8) == 0xA12D)
assert(bit32.replace(0x0000, 1, 3) == 8)
assert(bit32.replace(0xFFFFFFFF, 0, 0, 32) == 0)

-- Invalid field / width errors
assert(not pcall(bit32.extract, 0, -1, 1))
assert(not pcall(bit32.extract, 0, 0, 0))
assert(not pcall(bit32.extract, 0, 30, 4))
assert(not pcall(bit32.replace, 0, 1, -1, 1))
assert(not pcall(bit32.replace, 0, 1, 0, 0))
assert(not pcall(bit32.replace, 0, 1, 29, 4))
