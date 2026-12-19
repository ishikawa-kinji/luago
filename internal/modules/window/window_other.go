//go:build !windows

package window

import (
	lua "github.com/yuin/gopher-lua"

	"luago/internal/eventloop"
	luatime "luago/internal/modules/time"
)

const errUnsupported = "window module is only supported on Windows"

// Loader returns a stub Lua module loader on non-Windows platforms.
func Loader(_ *eventloop.Loop, _ *luatime.Manager) lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()
		stub := L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LNil)
			L.Push(lua.LString(errUnsupported))
			return 2
		})
		for _, name := range []string{"create", "run", "run_gpu", "message_box"} {
			L.SetField(mod, name, stub)
		}
		L.Push(mod)
		return 1
	}
}
