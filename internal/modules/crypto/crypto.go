package crypto

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"hash"
	"hash/adler32"
	"hash/crc32"
	"strings"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/modules/buffer"
)

const hasherTypeName = "luago.hasher"

var castagnoliTable = crc32.MakeTable(crc32.Castagnoli)

type hasherHandle struct {
	algo string
	h    hash.Hash
	h32  hash.Hash32
}

// Loader returns the Lua module loader for `require("crypto")`.
func Loader() lua.LGFunction {
	return func(L *lua.LState) int {
		registerHasherMetatable(L)

		mod := L.NewTable()
		L.SetField(mod, "md5", L.NewFunction(makeDigestFn(md5.New)))
		L.SetField(mod, "sha1", L.NewFunction(makeDigestFn(sha1.New)))
		L.SetField(mod, "sha256", L.NewFunction(makeDigestFn(sha256.New)))
		L.SetField(mod, "sha512", L.NewFunction(makeDigestFn(sha512.New)))
		L.SetField(mod, "crc32", L.NewFunction(cryptoCRC32))
		L.SetField(mod, "crc32c", L.NewFunction(cryptoCRC32C))
		L.SetField(mod, "adler32", L.NewFunction(cryptoAdler32))
		L.SetField(mod, "hmac", L.NewFunction(cryptoHMAC))
		L.SetField(mod, "constant_time_eq", L.NewFunction(cryptoConstTimeEq))
		L.SetField(mod, "random_bytes", L.NewFunction(cryptoRandomBytes))
		L.SetField(mod, "hex_encode", L.NewFunction(cryptoHexEncode))
		L.SetField(mod, "hex_decode", L.NewFunction(cryptoHexDecode))
		L.SetField(mod, "hasher", L.NewFunction(cryptoNewHasher))

		L.Push(mod)
		return 1
	}
}

func checkBytes(L *lua.LState, idx int) []byte {
	data, ok := buffer.AsBytes(L.CheckAny(idx))
	if !ok {
		L.ArgError(idx, "string or buffer expected")
	}
	return data
}

func formatDigest(sum []byte, raw bool) lua.LValue {
	if raw {
		return lua.LString(string(sum))
	}
	return lua.LString(hex.EncodeToString(sum))
}

func makeDigestFn(newHash func() hash.Hash) lua.LGFunction {
	return func(L *lua.LState) int {
		data := checkBytes(L, 1)
		raw := L.OptBool(2, false)
		h := newHash()
		h.Write(data)
		L.Push(formatDigest(h.Sum(nil), raw))
		return 1
	}
}

func cryptoCRC32(L *lua.LState) int {
	data := checkBytes(L, 1)
	initCRC := uint32(L.OptInt64(2, 0))
	L.Push(lua.LNumber(crc32.Update(initCRC, crc32.IEEETable, data)))
	return 1
}

func cryptoCRC32C(L *lua.LState) int {
	data := checkBytes(L, 1)
	initCRC := uint32(L.OptInt64(2, 0))
	L.Push(lua.LNumber(crc32.Update(initCRC, castagnoliTable, data)))
	return 1
}

func cryptoAdler32(L *lua.LState) int {
	data := checkBytes(L, 1)
	L.Push(lua.LNumber(adler32.Checksum(data)))
	return 1
}

func hashConstructor(algo string) (func() hash.Hash, bool) {
	switch strings.ToLower(algo) {
	case "md5":
		return md5.New, true
	case "sha1":
		return sha1.New, true
	case "sha256":
		return sha256.New, true
	case "sha512":
		return sha512.New, true
	default:
		return nil, false
	}
}

func cryptoHMAC(L *lua.LState) int {
	algo := L.CheckString(1)
	ctor, ok := hashConstructor(algo)
	if !ok {
		L.ArgError(1, "unsupported HMAC algorithm: "+algo)
	}
	key := checkBytes(L, 2)
	data := checkBytes(L, 3)
	raw := L.OptBool(4, false)

	mac := hmac.New(ctor, key)
	mac.Write(data)
	L.Push(formatDigest(mac.Sum(nil), raw))
	return 1
}

func cryptoConstTimeEq(L *lua.LState) int {
	a := checkBytes(L, 1)
	b := checkBytes(L, 2)
	L.Push(lua.LBool(subtle.ConstantTimeCompare(a, b) == 1))
	return 1
}

func cryptoRandomBytes(L *lua.LState) int {
	n := L.CheckInt(1)
	if n < 0 {
		L.ArgError(1, "length must be non-negative")
	}
	buf := make([]byte, n)
	if n > 0 {
		if _, err := rand.Read(buf); err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
	}
	L.Push(lua.LString(string(buf)))
	return 1
}

func cryptoHexEncode(L *lua.LState) int {
	data := checkBytes(L, 1)
	L.Push(lua.LString(hex.EncodeToString(data)))
	return 1
}

func cryptoHexDecode(L *lua.LState) int {
	raw := strings.TrimSpace(L.CheckString(1))
	decoded, err := hex.DecodeString(raw)
	if err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}
	L.Push(lua.LString(string(decoded)))
	return 1
}

func cryptoNewHasher(L *lua.LState) int {
	algo := strings.ToLower(L.CheckString(1))
	hh := &hasherHandle{algo: algo}

	switch algo {
	case "md5":
		hh.h = md5.New()
	case "sha1":
		hh.h = sha1.New()
	case "sha256":
		hh.h = sha256.New()
	case "sha512":
		hh.h = sha512.New()
	case "crc32":
		h32 := crc32.NewIEEE()
		hh.h = h32
		hh.h32 = h32
	case "crc32c":
		h32 := crc32.New(castagnoliTable)
		hh.h = h32
		hh.h32 = h32
	case "adler32":
		h32 := adler32.New()
		hh.h = h32
		hh.h32 = h32
	default:
		L.ArgError(1, "unsupported hash algorithm: "+algo)
	}

	ud := L.NewUserData()
	ud.Value = hh
	L.SetMetatable(ud, L.GetTypeMetatable(hasherTypeName))
	L.Push(ud)
	return 1
}

func checkHasher(L *lua.LState, idx int) *hasherHandle {
	ud := L.CheckUserData(idx)
	if hh, ok := ud.Value.(*hasherHandle); ok {
		return hh
	}
	L.ArgError(idx, "hasher expected")
	return nil
}

func registerHasherMetatable(L *lua.LState) {
	mt := L.NewTypeMetatable(hasherTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		hh := checkHasher(L, 1)
		L.Push(lua.LString(fmt.Sprintf("hasher (%s)", hh.algo)))
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"update": func(L *lua.LState) int {
			hh := checkHasher(L, 1)
			hh.h.Write(checkBytes(L, 2))
			L.Push(L.Get(1))
			return 1
		},
		"digest": func(L *lua.LState) int {
			hh := checkHasher(L, 1)
			raw := L.OptBool(2, false)
			L.Push(formatDigest(hh.h.Sum(nil), raw))
			return 1
		},
		"sum32": func(L *lua.LState) int {
			hh := checkHasher(L, 1)
			if hh.h32 == nil {
				L.RaiseError("hasher '%s' does not support sum32", hh.algo)
			}
			L.Push(lua.LNumber(hh.h32.Sum32()))
			return 1
		},
		"reset": func(L *lua.LState) int {
			hh := checkHasher(L, 1)
			hh.h.Reset()
			L.Push(L.Get(1))
			return 1
		},
	})
	mt.RawSetString("__index", index)
}
