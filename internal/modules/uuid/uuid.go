package uuid

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"strconv"
	"time"

	lua "github.com/yuin/gopher-lua"
)

var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Loader returns the Lua module loader for `require("uuid")`.
func Loader() lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()
		L.SetField(mod, "v4", L.NewFunction(uuidV4))
		L.SetField(mod, "v7", L.NewFunction(uuidV7))
		L.SetField(mod, "is_valid", L.NewFunction(uuidIsValid))
		L.SetField(mod, "version", L.NewFunction(uuidVersion))
		L.Push(mod)
		return 1
	}
}

func formatUUID(b [16]byte) string {
	var buf [36]byte
	hex.Encode(buf[0:8], b[0:4])
	buf[8] = '-'
	hex.Encode(buf[9:13], b[4:6])
	buf[13] = '-'
	hex.Encode(buf[14:18], b[6:8])
	buf[18] = '-'
	hex.Encode(buf[19:23], b[8:10])
	buf[23] = '-'
	hex.Encode(buf[24:36], b[10:16])
	return string(buf[:])
}

func uuidV4(L *lua.LState) int {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	L.Push(lua.LString(formatUUID(b)))
	return 1
}

func uuidV7(L *lua.LState) int {
	var b [16]byte
	if _, err := rand.Read(b[6:]); err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}
	ms := uint64(time.Now().UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	b[6] = (b[6] & 0x0f) | 0x70 // version 7
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 9562 variant
	L.Push(lua.LString(formatUUID(b)))
	return 1
}

func uuidIsValid(L *lua.LState) int {
	L.Push(lua.LBool(uuidRE.MatchString(L.CheckString(1))))
	return 1
}

func uuidVersion(L *lua.LState) int {
	s := L.CheckString(1)
	if !uuidRE.MatchString(s) {
		L.Push(lua.LNil)
		return 1
	}
	v, err := strconv.ParseInt(string(s[14]), 16, 64)
	if err != nil {
		L.Push(lua.LNil)
		return 1
	}
	L.Push(lua.LNumber(v))
	return 1
}
