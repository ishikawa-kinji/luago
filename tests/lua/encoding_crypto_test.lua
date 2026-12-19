local buffer = require("buffer")
local json = require("json")
local base64 = require("base64")
local crypto = require("crypto")

-- === JSON ===
assert(tostring(json.null) == "null")

local enc = assert(json.encode({
	name = "LuaGo",
	version = 1,
	ok = true,
	empty_val = json.null,
	items = { "a", "b", "c" },
	empty_arr = json.array(),
	empty_obj = {},
}))
local dec = assert(json.decode(enc))
assert(dec.name == "LuaGo")
assert(dec.version == 1)
assert(dec.ok == true)
assert(dec.empty_val == json.null)
assert(#dec.items == 3 and dec.items[2] == "b")
assert(type(dec.empty_arr) == "table" and #dec.empty_arr == 0)
assert(type(dec.empty_obj) == "table")

-- Encode explicit empty array as []
assert(json.encode(json.array()) == "[]")
assert(json.encode({}) == "{}")

-- Pretty print
local pretty = assert(json.encode({ a = 1 }, { pretty = true, indent = "  " }))
assert(string.find(pretty, "\n  ", 1, true))

-- Decode directly from Buffer
local jbuf = buffer.new('{"x":42,"y":[1,2]}')
local jfrombuf = assert(json.decode(jbuf))
assert(jfrombuf.x == 42 and jfrombuf.y[2] == 2)

-- JSON error cases
local circ = {}
circ.self = circ
local cj, cj_err = json.encode(circ)
assert(cj == nil and type(cj_err) == "string")

local ij, ij_err = json.encode(math.huge)
assert(ij == nil and type(ij_err) == "string")

local dj, dj_err = json.decode("{not json")
assert(dj == nil and type(dj_err) == "string")

-- === BASE64 ===
local sample = "Hello LuaGo! \000\001\254\255"
local b64_std = base64.encode(sample)
assert(assert(base64.decode(b64_std)) == sample)
assert(assert(base64.decode(buffer.new(b64_std))) == sample)

local b64_raw = base64.encode_raw(sample)
assert(not string.find(b64_raw, "=", 1, true))
assert(assert(base64.decode_raw(b64_raw)) == sample)

local b64_url = base64.encode_url(sample)
assert(assert(base64.decode_url(b64_url)) == sample)

local b64_rurl = base64.encode_raw_url(buffer.new(sample))
assert(assert(base64.decode_raw_url(b64_rurl)) == sample)

local bad_b64, bad_b64_err = base64.decode("!!!not_base64!!!")
assert(bad_b64 == nil and type(bad_b64_err) == "string")

-- === CRYPTO & CHECKSUMS ===
-- Standard test vectors
assert(crypto.md5("") == "d41d8cd98f00b204e9800998ecf8427e")
assert(crypto.sha1("abc") == "a9993e364706816aba3e25717850c26c9cd0d89d")
assert(crypto.sha256("abc") == "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad")
assert(crypto.sha512("abc") == "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f")

-- raw digest + hex roundtrip
local raw_sha = crypto.sha256("abc", true)
assert(#raw_sha == 32)
assert(crypto.hex_encode(raw_sha) == crypto.sha256("abc"))
assert(assert(crypto.hex_decode(crypto.sha256("abc"))) == raw_sha)

-- Buffer input support
assert(crypto.sha256(buffer.new("abc")) == crypto.sha256("abc"))

-- Checksums
assert(crypto.crc32("123456789") == 0xCBF43926)
assert(crypto.crc32(buffer.new("123456789")) == 0xCBF43926)
local part_crc = crypto.crc32("12345")
assert(crypto.crc32("6789", part_crc) == 0xCBF43926)
assert(crypto.crc32c("123456789") == 0xE3069283)
assert(crypto.adler32("Wikipedia") == 0x11E60398)

-- HMAC-SHA256 RFC vector
local mac = crypto.hmac("sha256", "key", "The quick brown fox jumps over the lazy dog")
assert(mac == "f7bc83f430538424b13298e6aa6fb143ef4d59a14946175997479dbc2d1a3cd8")

-- constant_time_eq
assert(crypto.constant_time_eq("secret", "secret") == true)
assert(crypto.constant_time_eq("secret", "secreX") == false)
assert(crypto.constant_time_eq(buffer.new("secret"), "secret") == true)

-- random_bytes
local rnd = assert(crypto.random_bytes(32))
assert(#rnd == 32)

-- Streaming hasher
local h = crypto.hasher("sha256")
assert(tostring(h) == "hasher (sha256)")
h:update("a"):update("b"):update("c")
assert(h:digest() == crypto.sha256("abc"))
h:reset():update("abc")
assert(h:digest() == crypto.sha256("abc"))

local ch = crypto.hasher("crc32")
ch:update("1234"):update("56789")
assert(ch:sum32() == 0xCBF43926)
