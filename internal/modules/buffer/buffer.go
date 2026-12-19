package buffer

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// TypeName is the Lua userdata metatable name for Buffer instances.
const TypeName = "luago.buffer"

var errUnexpectedEOF = errors.New("unexpected EOF")

// Buffer is a growable byte buffer with a read cursor.
type Buffer struct {
	data []byte
	pos  int
}

// AsBytes extracts a byte slice from either a Lua string or a *Buffer userdata.
// Callers must not mutate the returned slice when lv is a Lua string.
func AsBytes(lv lua.LValue) ([]byte, bool) {
	switch v := lv.(type) {
	case lua.LString:
		return []byte(string(v)), true
	case *lua.LUserData:
		if b, ok := v.Value.(*Buffer); ok {
			return b.data, true
		}
	}
	return nil, false
}

// Loader returns the Lua module loader for `require("buffer")`.
func Loader() lua.LGFunction {
	return func(L *lua.LState) int {
		registerMetatable(L)

		mod := L.NewTable()
		L.SetField(mod, "new", L.NewFunction(bufNew))
		L.SetField(mod, "from_hex", L.NewFunction(bufFromHex))
		L.SetField(mod, "from_bytes", L.NewFunction(bufFromBytes))
		L.Push(mod)
		return 1
	}
}

func wrap(L *lua.LState, data []byte) *lua.LUserData {
	ud := L.NewUserData()
	ud.Value = &Buffer{data: data}
	L.SetMetatable(ud, L.GetTypeMetatable(TypeName))
	return ud
}

func checkBuf(L *lua.LState, idx int) *Buffer {
	ud := L.CheckUserData(idx)
	if b, ok := ud.Value.(*Buffer); ok {
		return b
	}
	L.ArgError(idx, "buffer expected")
	return nil
}

func pushErr(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func bufNew(L *lua.LState) int {
	if L.GetTop() == 0 || L.Get(1) == lua.LNil {
		L.Push(wrap(L, nil))
		return 1
	}
	switch v := L.Get(1).(type) {
	case lua.LString:
		src := []byte(string(v))
		cp := make([]byte, len(src))
		copy(cp, src)
		L.Push(wrap(L, cp))
	case lua.LNumber:
		capHint := int(v)
		if capHint < 0 {
			L.ArgError(1, "capacity must be non-negative")
		}
		L.Push(wrap(L, make([]byte, 0, capHint)))
	case *lua.LUserData:
		if other, ok := v.Value.(*Buffer); ok {
			cp := make([]byte, len(other.data))
			copy(cp, other.data)
			L.Push(wrap(L, cp))
			return 1
		}
		L.ArgError(1, "string, number, or buffer expected")
	default:
		L.ArgError(1, "string, number, or buffer expected")
	}
	return 1
}

func bufFromHex(L *lua.LState) int {
	raw := strings.ReplaceAll(strings.TrimSpace(L.CheckString(1)), " ", "")
	decoded, err := hex.DecodeString(raw)
	if err != nil {
		return pushErr(L, err)
	}
	L.Push(wrap(L, decoded))
	return 1
}

func bufFromBytes(L *lua.LState) int {
	tbl := L.CheckTable(1)
	n := tbl.Len()
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		v, ok := tbl.RawGetInt(i + 1).(lua.LNumber)
		if !ok {
			L.ArgError(1, fmt.Sprintf("byte at index %d must be a number", i+1))
		}
		iv := int(v)
		if iv < 0 || iv > 255 {
			L.ArgError(1, fmt.Sprintf("byte at index %d out of range (0..255)", i+1))
		}
		out[i] = byte(iv)
	}
	L.Push(wrap(L, out))
	return 1
}

func clampRange(length, start, end int) (int, int) {
	if start < 0 {
		start = length + start + 1
	}
	if end < 0 {
		end = length + end + 1
	}
	if start < 1 {
		start = 1
	}
	if end > length {
		end = length
	}
	return start, end
}

func (b *Buffer) ensureReadable(n int) bool {
	return n >= 0 && b.pos+n <= len(b.data)
}

func registerMetatable(L *lua.LState) {
	mt := L.NewTypeMetatable(TypeName)
	mt.RawSetString("__len", L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LNumber(len(checkBuf(L, 1).data)))
		return 1
	}))
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		b := checkBuf(L, 1)
		L.Push(lua.LString(fmt.Sprintf("buffer (%d bytes)", len(b.data))))
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		// Inspection & cursor
		"len": func(L *lua.LState) int {
			L.Push(lua.LNumber(len(checkBuf(L, 1).data)))
			return 1
		},
		"remaining": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			rem := len(b.data) - b.pos
			if rem < 0 {
				rem = 0
			}
			L.Push(lua.LNumber(rem))
			return 1
		},
		"pos": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkBuf(L, 1).pos))
			return 1
		},
		"seek": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			off := L.CheckInt(2)
			if off < 0 || off > len(b.data) {
				L.ArgError(2, "offset out of range")
			}
			b.pos = off
			L.Push(L.Get(1))
			return 1
		},
		"reset": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			b.data = b.data[:0]
			b.pos = 0
			L.Push(L.Get(1))
			return 1
		},
		"compact": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			if b.pos > 0 {
				rem := copy(b.data, b.data[b.pos:])
				b.data = b.data[:rem]
				b.pos = 0
			}
			L.Push(L.Get(1))
			return 1
		},
		"to_string": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			if L.GetTop() < 2 {
				L.Push(lua.LString(string(b.data)))
				return 1
			}
			s, e := clampRange(len(b.data), L.OptInt(2, 1), L.OptInt(3, len(b.data)))
			if s > e {
				L.Push(lua.LString(""))
				return 1
			}
			L.Push(lua.LString(string(b.data[s-1 : e])))
			return 1
		},
		"to_hex": func(L *lua.LState) int {
			L.Push(lua.LString(hex.EncodeToString(checkBuf(L, 1).data)))
			return 1
		},
		"to_bytes": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			tbl := L.CreateTable(len(b.data), 0)
			for i, by := range b.data {
				tbl.RawSetInt(i+1, lua.LNumber(by))
			}
			L.Push(tbl)
			return 1
		},
		"byte": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			idx := L.CheckInt(2)
			if idx < 0 {
				idx = len(b.data) + idx + 1
			}
			if idx < 1 || idx > len(b.data) {
				L.Push(lua.LNil)
				return 1
			}
			L.Push(lua.LNumber(b.data[idx-1]))
			return 1
		},
		"set_byte": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			idx := L.CheckInt(2)
			val := L.CheckInt(3)
			if idx < 1 || idx > len(b.data) {
				L.ArgError(2, "index out of range")
			}
			if val < 0 || val > 255 {
				L.ArgError(3, "byte out of range (0..255)")
			}
			b.data[idx-1] = byte(val)
			L.Push(L.Get(1))
			return 1
		},
		"slice": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			s, e := clampRange(len(b.data), L.OptInt(2, 1), L.OptInt(3, len(b.data)))
			if s > e {
				L.Push(wrap(L, nil))
				return 1
			}
			cp := make([]byte, e-s+1)
			copy(cp, b.data[s-1:e])
			L.Push(wrap(L, cp))
			return 1
		},

		// Writers (chainable)
		"write": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			data, ok := AsBytes(L.CheckAny(2))
			if !ok {
				L.ArgError(2, "string or buffer expected")
			}
			b.data = append(b.data, data...)
			L.Push(L.Get(1))
			return 1
		},
		"write_u8": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			v := L.CheckInt(2)
			if v < 0 || v > 255 {
				L.ArgError(2, "value out of range (0..255)")
			}
			b.data = append(b.data, byte(v))
			L.Push(L.Get(1))
			return 1
		},
		"write_u16_be": writeU16(binary.BigEndian),
		"write_u16_le": writeU16(binary.LittleEndian),
		"write_u32_be": writeU32(binary.BigEndian),
		"write_u32_le": writeU32(binary.LittleEndian),
		"write_i32_be": writeI32(binary.BigEndian),
		"write_i32_le": writeI32(binary.LittleEndian),
		"write_f32_be": writeF32(binary.BigEndian),
		"write_f32_le": writeF32(binary.LittleEndian),
		"write_f64_be": writeF64(binary.BigEndian),
		"write_f64_le": writeF64(binary.LittleEndian),

		// Readers
		"read": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			n := L.CheckInt(2)
			if n < 0 {
				L.ArgError(2, "length must be non-negative")
			}
			if !b.ensureReadable(n) {
				return pushErr(L, errUnexpectedEOF)
			}
			s := string(b.data[b.pos : b.pos+n])
			b.pos += n
			L.Push(lua.LString(s))
			return 1
		},
		"read_all": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			s := string(b.data[b.pos:])
			b.pos = len(b.data)
			L.Push(lua.LString(s))
			return 1
		},
		"read_line": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			idx := bytes.IndexByte(b.data[b.pos:], '\n')
			if idx < 0 {
				L.Push(lua.LNil)
				return 1
			}
			line := b.data[b.pos : b.pos+idx]
			b.pos += idx + 1
			line = bytes.TrimSuffix(line, []byte{'\r'})
			L.Push(lua.LString(string(line)))
			return 1
		},
		"read_u8": func(L *lua.LState) int {
			b := checkBuf(L, 1)
			if !b.ensureReadable(1) {
				return pushErr(L, errUnexpectedEOF)
			}
			v := b.data[b.pos]
			b.pos++
			L.Push(lua.LNumber(v))
			return 1
		},
		"read_u16_be": readU16(binary.BigEndian),
		"read_u16_le": readU16(binary.LittleEndian),
		"read_u32_be": readU32(binary.BigEndian),
		"read_u32_le": readU32(binary.LittleEndian),
		"read_i32_be": readI32(binary.BigEndian),
		"read_i32_le": readI32(binary.LittleEndian),
		"read_f32_be": readF32(binary.BigEndian),
		"read_f32_le": readF32(binary.LittleEndian),
		"read_f64_be": readF64(binary.BigEndian),
		"read_f64_le": readF64(binary.LittleEndian),
	})
	mt.RawSetString("__index", index)
}

func writeU16(order binary.ByteOrder) lua.LGFunction {
	return func(L *lua.LState) int {
		b := checkBuf(L, 1)
		var tmp [2]byte
		order.PutUint16(tmp[:], uint16(L.CheckInt64(2)))
		b.data = append(b.data, tmp[:]...)
		L.Push(L.Get(1))
		return 1
	}
}

func writeU32(order binary.ByteOrder) lua.LGFunction {
	return func(L *lua.LState) int {
		b := checkBuf(L, 1)
		var tmp [4]byte
		order.PutUint32(tmp[:], uint32(L.CheckInt64(2)))
		b.data = append(b.data, tmp[:]...)
		L.Push(L.Get(1))
		return 1
	}
}

func writeI32(order binary.ByteOrder) lua.LGFunction {
	return func(L *lua.LState) int {
		b := checkBuf(L, 1)
		var tmp [4]byte
		order.PutUint32(tmp[:], uint32(int32(L.CheckInt64(2))))
		b.data = append(b.data, tmp[:]...)
		L.Push(L.Get(1))
		return 1
	}
}

func writeF32(order binary.ByteOrder) lua.LGFunction {
	return func(L *lua.LState) int {
		b := checkBuf(L, 1)
		var tmp [4]byte
		order.PutUint32(tmp[:], math.Float32bits(float32(L.CheckNumber(2))))
		b.data = append(b.data, tmp[:]...)
		L.Push(L.Get(1))
		return 1
	}
}

func writeF64(order binary.ByteOrder) lua.LGFunction {
	return func(L *lua.LState) int {
		b := checkBuf(L, 1)
		var tmp [8]byte
		order.PutUint64(tmp[:], math.Float64bits(float64(L.CheckNumber(2))))
		b.data = append(b.data, tmp[:]...)
		L.Push(L.Get(1))
		return 1
	}
}

func readU16(order binary.ByteOrder) lua.LGFunction {
	return func(L *lua.LState) int {
		b := checkBuf(L, 1)
		if !b.ensureReadable(2) {
			return pushErr(L, errUnexpectedEOF)
		}
		v := order.Uint16(b.data[b.pos : b.pos+2])
		b.pos += 2
		L.Push(lua.LNumber(v))
		return 1
	}
}

func readU32(order binary.ByteOrder) lua.LGFunction {
	return func(L *lua.LState) int {
		b := checkBuf(L, 1)
		if !b.ensureReadable(4) {
			return pushErr(L, errUnexpectedEOF)
		}
		v := order.Uint32(b.data[b.pos : b.pos+4])
		b.pos += 4
		L.Push(lua.LNumber(v))
		return 1
	}
}

func readI32(order binary.ByteOrder) lua.LGFunction {
	return func(L *lua.LState) int {
		b := checkBuf(L, 1)
		if !b.ensureReadable(4) {
			return pushErr(L, errUnexpectedEOF)
		}
		v := int32(order.Uint32(b.data[b.pos : b.pos+4]))
		b.pos += 4
		L.Push(lua.LNumber(v))
		return 1
	}
}

func readF32(order binary.ByteOrder) lua.LGFunction {
	return func(L *lua.LState) int {
		b := checkBuf(L, 1)
		if !b.ensureReadable(4) {
			return pushErr(L, errUnexpectedEOF)
		}
		v := math.Float32frombits(order.Uint32(b.data[b.pos : b.pos+4]))
		b.pos += 4
		L.Push(lua.LNumber(v))
		return 1
	}
}

func readF64(order binary.ByteOrder) lua.LGFunction {
	return func(L *lua.LState) int {
		b := checkBuf(L, 1)
		if !b.ensureReadable(8) {
			return pushErr(L, errUnexpectedEOF)
		}
		v := math.Float64frombits(order.Uint64(b.data[b.pos : b.pos+8]))
		b.pos += 8
		L.Push(lua.LNumber(v))
		return 1
	}
}
