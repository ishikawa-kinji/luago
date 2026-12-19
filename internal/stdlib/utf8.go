package stdlib

import (
	"unicode/utf8"

	lua "github.com/yuin/gopher-lua"
)

const utf8CharPattern = "[\x00-\x7F\xC2-\xF4][\x80-\xBF]*"

func openUTF8(L *lua.LState) {
	mod := L.RegisterModule("utf8", utf8Funcs).(*lua.LTable)
	mod.RawSetString("charpattern", lua.LString(utf8CharPattern))
	registerLoaded(L, "utf8", mod)
}

func registerLoaded(L *lua.LState, name string, mod *lua.LTable) {
	if pkg, ok := L.GetGlobal("package").(*lua.LTable); ok {
		if loaded, ok := pkg.RawGetString("loaded").(*lua.LTable); ok {
			loaded.RawSetString(name, mod)
		}
	}
}

var utf8Funcs = map[string]lua.LGFunction{
	"char":      utf8Char,
	"codes":     utf8Codes,
	"codepoint": utf8Codepoint,
	"len":       utf8Len,
	"offset":    utf8Offset,
}

func isContByte(b byte) bool {
	return (b & 0xC0) == 0x80
}

func posRelative(pos, length int) int {
	if pos >= 0 {
		return pos
	}
	if -pos > length {
		return 0
	}
	return length + pos + 1
}

func utf8Char(L *lua.LState) int {
	top := L.GetTop()
	buf := make([]byte, 0, top*2)
	for i := 1; i <= top; i++ {
		cp := L.CheckInt64(i)
		if cp < 0 || cp > utf8.MaxRune {
			L.ArgError(i, "value out of range")
		}
		buf = utf8.AppendRune(buf, rune(cp))
	}
	L.Push(lua.LString(string(buf)))
	return 1
}

func utf8Len(L *lua.LState) int {
	s := L.CheckString(1)
	l := len(s)
	posi := posRelative(L.OptInt(2, 1), l)
	posj := posRelative(L.OptInt(3, -1), l)

	if posi < 1 || posi > l+1 {
		L.ArgError(2, "initial position out of string")
	}
	if posj > l {
		L.ArgError(3, "final position out of string")
	}

	if posi > posj {
		L.Push(lua.LNumber(0))
		return 1
	}

	count := 0
	i := posi - 1
	end := posj
	for i < end {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			L.Push(lua.LNil)
			L.Push(lua.LNumber(i + 1))
			return 2
		}
		// Reject runes whose encoding extends beyond end if strict boundary
		i += size
		count++
	}

	L.Push(lua.LNumber(count))
	return 1
}

func utf8Codepoint(L *lua.LState) int {
	s := L.CheckString(1)
	l := len(s)
	posi := posRelative(L.OptInt(2, 1), l)
	posj := posRelative(L.OptInt(3, posi), l)

	if posi < 1 {
		L.ArgError(2, "out of range")
	}
	if posj > l {
		L.ArgError(3, "out of range")
	}
	if posi > posj {
		return 0
	}

	n := 0
	i := posi - 1
	for i < posj {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			L.RaiseError("invalid UTF-8 code")
		}
		L.Push(lua.LNumber(r))
		n++
		i += size
	}
	return n
}

func utf8CodesIter(L *lua.LState) int {
	s := L.CheckString(1)
	n := L.CheckInt(2)

	var idx int
	if n == 0 {
		idx = 0
	} else {
		if n < 1 || n > len(s) {
			L.Push(lua.LNil)
			return 1
		}
		_, prevSize := utf8.DecodeRuneInString(s[n-1:])
		idx = (n - 1) + prevSize
	}

	if idx >= len(s) {
		L.Push(lua.LNil)
		return 1
	}

	r, size := utf8.DecodeRuneInString(s[idx:])
	if r == utf8.RuneError && size == 1 {
		L.RaiseError("invalid UTF-8 code")
	}
	L.Push(lua.LNumber(idx + 1))
	L.Push(lua.LNumber(r))
	return 2
}

func utf8Codes(L *lua.LState) int {
	s := L.CheckString(1)
	L.Push(L.NewFunction(utf8CodesIter))
	L.Push(lua.LString(s))
	L.Push(lua.LNumber(0))
	return 3
}

func utf8Offset(L *lua.LState) int {
	s := L.CheckString(1)
	l := len(s)
	n := L.CheckInt(2)
	defaultPos := 1
	if n < 0 {
		defaultPos = l + 1
	}
	posi := posRelative(L.OptInt(3, defaultPos), l)
	if posi < 1 || posi > l+1 {
		L.ArgError(3, "position out of range")
	}
	posi-- // 0-based byte offset

	if n == 0 {
		for posi > 0 && posi < l && isContByte(s[posi]) {
			posi--
		}
		L.Push(lua.LNumber(posi + 1))
		return 1
	}

	if posi < l && isContByte(s[posi]) {
		L.RaiseError("initial position is a continuation byte")
	}

	if n < 0 {
		for n < 0 && posi > 0 {
			posi--
			for posi > 0 && isContByte(s[posi]) {
				posi--
			}
			n++
		}
	} else {
		n-- // do not move for 1st character
		for n > 0 && posi < l {
			posi++
			for posi < l && isContByte(s[posi]) {
				posi++
			}
			n--
		}
	}

	if n == 0 {
		L.Push(lua.LNumber(posi + 1))
	} else {
		L.Push(lua.LNil)
	}
	return 1
}
