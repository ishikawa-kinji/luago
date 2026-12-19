//go:build !windows

package registry

import lua "github.com/yuin/gopher-lua"

const errUnsupported = "windows registry is only supported on Windows"

// Loader returns the Lua module loader for `require("registry")` on non-Windows platforms.
func Loader() lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()
		L.SetField(mod, "HKCR", lua.LString("HKCR"))
		L.SetField(mod, "HKCU", lua.LString("HKCU"))
		L.SetField(mod, "HKLM", lua.LString("HKLM"))
		L.SetField(mod, "HKU", lua.LString("HKU"))
		L.SetField(mod, "HKCC", lua.LString("HKCC"))

		L.SetField(mod, "SZ", lua.LString("SZ"))
		L.SetField(mod, "EXPAND_SZ", lua.LString("EXPAND_SZ"))
		L.SetField(mod, "DWORD", lua.LString("DWORD"))
		L.SetField(mod, "QWORD", lua.LString("QWORD"))
		L.SetField(mod, "BINARY", lua.LString("BINARY"))
		L.SetField(mod, "MULTI_SZ", lua.LString("MULTI_SZ"))
		L.SetField(mod, "NONE", lua.LString("NONE"))

		stub := L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LNil)
			L.Push(lua.LString(errUnsupported))
			return 2
		})
		for _, name := range []string{
			"open", "create_key", "key_exists", "delete_key", "delete_tree",
			"get", "set", "delete_value", "list_subkeys", "list_values", "expand_string",
		} {
			L.SetField(mod, name, stub)
		}

		L.Push(mod)
		return 1
	}
}
