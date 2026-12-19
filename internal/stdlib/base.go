package stdlib

import (
	"math"
	goruntime "runtime"
	"strconv"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

func patchBase(L *lua.LState) {
	L.SetGlobal("rawset", L.NewFunction(baseRawSet))
	L.SetGlobal("tonumber", L.NewFunction(baseToNumber))
	L.SetGlobal("collectgarbage", L.NewFunction(baseCollectGarbage))
}

func baseRawSet(L *lua.LState) int {
	tbl := L.CheckTable(1)
	key := L.CheckAny(2)
	val := L.CheckAny(3)
	L.RawSet(tbl, key, val)
	L.Push(tbl)
	return 1
}

func trimASCIIWhitespace(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\v' || r == '\f'
	})
}

func parseLuaNumber(s string) (lua.LNumber, bool) {
	s = trimASCIIWhitespace(s)
	if len(s) == 0 || strings.ContainsRune(s, '_') {
		return 0, false
	}

	neg := false
	body := s
	if body[0] == '+' {
		body = body[1:]
	} else if body[0] == '-' {
		neg = true
		body = body[1:]
	}
	if len(body) == 0 {
		return 0, false
	}

	// Hexadecimal integer syntax: 0x... / 0X...
	if len(body) >= 2 && body[0] == '0' && (body[1] == 'x' || body[1] == 'X') {
		hex := body[2:]
		if len(hex) == 0 {
			return 0, false
		}
		for i := 0; i < len(hex); i++ {
			c := hex[i]
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
				return 0, false
			}
		}
		u, err := strconv.ParseUint(hex, 16, 64)
		if err != nil {
			// Overflow: compute as float64
			var f float64
			for i := 0; i < len(hex); i++ {
				c := hex[i]
				var d float64
				switch {
				case c >= '0' && c <= '9':
					d = float64(c - '0')
				case c >= 'a' && c <= 'f':
					d = float64(c - 'a' + 10)
				case c >= 'A' && c <= 'F':
					d = float64(c - 'A' + 10)
				}
				f = f*16 + d
			}
			if neg {
				f = -f
			}
			return lua.LNumber(f), true
		}
		f := float64(u)
		if neg {
			f = -f
		}
		return lua.LNumber(f), true
	}

	// Reject literal inf / infinity / nan (case-insensitive)
	lower := strings.ToLower(body)
	if lower == "inf" || lower == "infinity" || lower == "nan" {
		return 0, false
	}

	// Validate allowed decimal / scientific characters only
	hasDigit := false
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c >= '0' && c <= '9' {
			hasDigit = true
		} else if c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-' {
			continue
		} else {
			return 0, false
		}
	}
	if !hasDigit {
		return 0, false
	}

	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		// strconv.ErrRange on huge exponent (e.g. 1e400) returns ±Inf in Go, which matches Lua 5.1.
		if numErr, ok := err.(*strconv.NumError); ok && numErr.Err == strconv.ErrRange && math.IsInf(v, 0) {
			return lua.LNumber(v), true
		}
		return 0, false
	}
	if math.IsNaN(v) {
		return 0, false
	}
	return lua.LNumber(v), true
}

func parseLuaIntBase(s string, base int) (lua.LNumber, bool) {
	s = trimASCIIWhitespace(s)
	if len(s) == 0 {
		return 0, false
	}

	neg := false
	body := s
	if body[0] == '+' {
		body = body[1:]
	} else if body[0] == '-' {
		neg = true
		body = body[1:]
	}
	if len(body) == 0 {
		return 0, false
	}

	var result float64
	b := float64(base)
	for i := 0; i < len(body); i++ {
		c := body[i]
		var digit int
		switch {
		case c >= '0' && c <= '9':
			digit = int(c - '0')
		case c >= 'a' && c <= 'z':
			digit = int(c-'a') + 10
		case c >= 'A' && c <= 'Z':
			digit = int(c-'A') + 10
		default:
			return 0, false
		}
		if digit >= base {
			return 0, false
		}
		result = result*b + float64(digit)
	}
	if neg {
		result = -result
	}
	return lua.LNumber(result), true
}

func baseToNumber(L *lua.LState) int {
	baseArg := L.Get(2)
	if baseArg == lua.LNil {
		switch lv := L.CheckAny(1).(type) {
		case lua.LNumber:
			L.Push(lv)
		case lua.LString:
			if num, ok := parseLuaNumber(string(lv)); ok {
				L.Push(num)
			} else {
				L.Push(lua.LNil)
			}
		default:
			L.Push(lua.LNil)
		}
		return 1
	}

	base := L.CheckInt(2)
	if base < 2 || base > 36 {
		L.ArgError(2, "base out of range")
	}
	str := L.CheckString(1)
	if num, ok := parseLuaIntBase(str, base); ok {
		L.Push(num)
	} else {
		L.Push(lua.LNil)
	}
	return 1
}

func baseCollectGarbage(L *lua.LState) int {
	opt := L.OptString(1, "collect")
	switch opt {
	case "collect":
		goruntime.GC()
		L.Push(lua.LNumber(0))
		return 1
	case "count":
		var m goruntime.MemStats
		goruntime.ReadMemStats(&m)
		L.Push(lua.LNumber(float64(m.Alloc) / 1024.0))
		return 1
	case "step":
		goruntime.GC()
		L.Push(lua.LTrue)
		return 1
	case "stop", "restart", "setpause", "setstepmul":
		L.Push(lua.LNumber(0))
		return 1
	default:
		L.ArgError(1, "invalid option '"+opt+"'")
		return 0
	}
}
