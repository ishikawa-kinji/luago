//go:build !windows

package clipboard

import lua "github.com/yuin/gopher-lua"

const unsupportedMsg = "clipboard is only supported on Windows"

// Loader returns the Lua module loader stub for `require("clipboard")` on non-Windows platforms.
func Loader() lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()
		L.SetField(mod, "available", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LFalse)
			return 1
		}))
		L.SetField(mod, "has_text", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LFalse)
			return 1
		}))
		unsupported := L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LNil)
			L.Push(lua.LString(unsupportedMsg))
			return 2
		})
		L.SetField(mod, "get_text", unsupported)
		L.SetField(mod, "set_text", unsupported)
		L.SetField(mod, "clear", unsupported)
		L.Push(mod)
		return 1
	}
}
