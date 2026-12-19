package stdlib

import lua "github.com/yuin/gopher-lua"

// Open applies Lua 5.1 standard library parity patches to L and registers
// the global utf8 and bit32 libraries.
func Open(L *lua.LState) {
	patchBase(L)
	patchMath(L)
	patchString(L)
	patchOS(L)
	patchIO(L)
	patchDebug(L)
	openUTF8(L)
	openBit32(L)
}
