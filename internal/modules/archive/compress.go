package archive

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"fmt"
	"io"
	"strings"

	"github.com/klauspost/compress/zstd"
	lua "github.com/yuin/gopher-lua"

	"luago/internal/modules/buffer"
)

// CompressLoader returns the Lua module loader for `require("compress")`.
func CompressLoader() lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()
		L.SetField(mod, "gzip", L.NewFunction(compressGzip))
		L.SetField(mod, "gunzip", L.NewFunction(compressGunzip))
		L.SetField(mod, "zlib_compress", L.NewFunction(compressZlib))
		L.SetField(mod, "zlib_decompress", L.NewFunction(compressZlibDecompress))
		L.SetField(mod, "deflate", L.NewFunction(compressDeflate))
		L.SetField(mod, "inflate", L.NewFunction(compressInflate))
		L.SetField(mod, "zstd_compress", L.NewFunction(compressZstd))
		L.SetField(mod, "zstd_decompress", L.NewFunction(compressZstdDecompress))
		L.Push(mod)
		return 1
	}
}

func pushError(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func checkBytesArg(L *lua.LState, idx int) []byte {
	data, ok := buffer.AsBytes(L.CheckAny(idx))
	if !ok {
		L.ArgError(idx, "string or buffer expected")
	}
	return data
}

func compressGzip(L *lua.LState) int {
	data := checkBytesArg(L, 1)
	level := L.OptInt(2, gzip.DefaultCompression)

	var buf bytes.Buffer
	w, err := gzip.NewWriterLevel(&buf, level)
	if err != nil {
		return pushError(L, err)
	}
	if _, err := w.Write(data); err != nil {
		_ = w.Close()
		return pushError(L, err)
	}
	if err := w.Close(); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(buf.String()))
	return 1
}

func compressGunzip(L *lua.LState) int {
	data := checkBytesArg(L, 1)
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return pushError(L, err)
	}
	defer r.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(string(out)))
	return 1
}

func compressZlib(L *lua.LState) int {
	data := checkBytesArg(L, 1)
	level := L.OptInt(2, zlib.DefaultCompression)

	var buf bytes.Buffer
	w, err := zlib.NewWriterLevel(&buf, level)
	if err != nil {
		return pushError(L, err)
	}
	if _, err := w.Write(data); err != nil {
		_ = w.Close()
		return pushError(L, err)
	}
	if err := w.Close(); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(buf.String()))
	return 1
}

func compressZlibDecompress(L *lua.LState) int {
	data := checkBytesArg(L, 1)
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return pushError(L, err)
	}
	defer r.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(string(out)))
	return 1
}

func compressDeflate(L *lua.LState) int {
	data := checkBytesArg(L, 1)
	level := L.OptInt(2, flate.DefaultCompression)

	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, level)
	if err != nil {
		return pushError(L, err)
	}
	if _, err := w.Write(data); err != nil {
		_ = w.Close()
		return pushError(L, err)
	}
	if err := w.Close(); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(buf.String()))
	return 1
}

func compressInflate(L *lua.LState) int {
	data := checkBytesArg(L, 1)
	r := flate.NewReader(bytes.NewReader(data))
	defer r.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(string(out)))
	return 1
}

func parseZstdLevel(L *lua.LState, idx int) (zstd.EncoderLevel, error) {
	if L.GetTop() < idx || L.Get(idx) == lua.LNil {
		return zstd.SpeedDefault, nil
	}
	switch v := L.Get(idx).(type) {
	case lua.LString:
		switch strings.ToLower(string(v)) {
		case "fastest":
			return zstd.SpeedFastest, nil
		case "default":
			return zstd.SpeedDefault, nil
		case "better":
			return zstd.SpeedBetterCompression, nil
		case "best":
			return zstd.SpeedBestCompression, nil
		default:
			return zstd.SpeedDefault, fmt.Errorf("unknown zstd level: %q (expected fastest, default, better, best)", string(v))
		}
	case lua.LNumber:
		switch int(v) {
		case 1:
			return zstd.SpeedFastest, nil
		case 2:
			return zstd.SpeedDefault, nil
		case 3:
			return zstd.SpeedBetterCompression, nil
		case 4:
			return zstd.SpeedBestCompression, nil
		default:
			return zstd.SpeedDefault, fmt.Errorf("invalid zstd level %d (expected 1..4)", int(v))
		}
	default:
		return zstd.SpeedDefault, fmt.Errorf("zstd level must be string or number, got %s", v.Type().String())
	}
}

func compressZstd(L *lua.LState) int {
	data := checkBytesArg(L, 1)
	lvl, err := parseZstdLevel(L, 2)
	if err != nil {
		return pushError(L, err)
	}
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(lvl))
	if err != nil {
		return pushError(L, err)
	}
	out := enc.EncodeAll(data, nil)
	if err := enc.Close(); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(string(out)))
	return 1
}

func compressZstdDecompress(L *lua.LState) int {
	data := checkBytesArg(L, 1)
	dec, err := zstd.NewReader(nil)
	if err != nil {
		return pushError(L, err)
	}
	defer dec.Close()
	out, err := dec.DecodeAll(data, nil)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(string(out)))
	return 1
}
