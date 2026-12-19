package encoding

import (
	"encoding/base64"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/modules/buffer"
)

// Base64Loader returns the Lua module loader for `require("base64")`.
func Base64Loader() lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()
		L.SetField(mod, "encode", L.NewFunction(makeB64Encoder(base64.StdEncoding)))
		L.SetField(mod, "decode", L.NewFunction(makeB64Decoder(base64.StdEncoding)))
		L.SetField(mod, "encode_raw", L.NewFunction(makeB64Encoder(base64.RawStdEncoding)))
		L.SetField(mod, "decode_raw", L.NewFunction(makeB64Decoder(base64.RawStdEncoding)))
		L.SetField(mod, "encode_url", L.NewFunction(makeB64Encoder(base64.URLEncoding)))
		L.SetField(mod, "decode_url", L.NewFunction(makeB64Decoder(base64.URLEncoding)))
		L.SetField(mod, "encode_raw_url", L.NewFunction(makeB64Encoder(base64.RawURLEncoding)))
		L.SetField(mod, "decode_raw_url", L.NewFunction(makeB64Decoder(base64.RawURLEncoding)))
		L.Push(mod)
		return 1
	}
}

func makeB64Encoder(enc *base64.Encoding) lua.LGFunction {
	return func(L *lua.LState) int {
		data, ok := buffer.AsBytes(L.CheckAny(1))
		if !ok {
			L.ArgError(1, "string or buffer expected")
		}
		L.Push(lua.LString(enc.EncodeToString(data)))
		return 1
	}
}

func makeB64Decoder(enc *base64.Encoding) lua.LGFunction {
	return func(L *lua.LState) int {
		raw, ok := buffer.AsBytes(L.CheckAny(1))
		if !ok {
			L.ArgError(1, "string or buffer expected")
		}
		decoded, err := enc.DecodeString(string(raw))
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(lua.LString(string(decoded)))
		return 1
	}
}
