package stdlib

import (
	"fmt"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

func patchDebug(L *lua.LState) {
	mod, ok := L.GetGlobal("debug").(*lua.LTable)
	if !ok {
		return
	}

	origTraceback := mod.RawGetString("traceback")
	origGetInfo := mod.RawGetString("getinfo")

	mod.RawSetString("traceback", L.NewClosure(debugTraceback, origTraceback))
	mod.RawSetString("getinfo", L.NewClosure(debugGetInfo, origGetInfo))
	mod.RawSetString("getmetatable", L.NewFunction(debugGetMetatable))
}

func debugGetMetatable(L *lua.LState) int {
	obj := L.CheckAny(1)
	switch v := obj.(type) {
	case *lua.LTable:
		if v.Metatable == nil {
			L.Push(lua.LNil)
		} else {
			L.Push(v.Metatable)
		}
	case *lua.LUserData:
		if v.Metatable == nil {
			L.Push(lua.LNil)
		} else {
			L.Push(v.Metatable)
		}
	default:
		L.Push(L.GetMetatable(obj))
	}
	return 1
}

func debugTraceback(L *lua.LState) int {
	orig := L.Get(lua.UpvalueIndex(1))
	top := L.GetTop()

	var thread *lua.LState
	msgIdx := 1
	levelIdx := 2
	if top >= 1 {
		if th, ok := L.Get(1).(*lua.LState); ok {
			thread = th
			msgIdx = 2
			levelIdx = 3
		}
	}

	msg := ""
	if msgIdx <= top && L.Get(msgIdx) != lua.LNil {
		mv := L.Get(msgIdx)
		switch mv.Type() {
		case lua.LTString, lua.LTNumber:
			msg = mv.String()
		default:
			// Lua 5.1 returns non-string/non-number message objects unchanged.
			L.Push(mv)
			return 1
		}
	}

	level := L.OptInt(levelIdx, 1)

	if thread != nil {
		if err := L.CallByParam(lua.P{
			Fn:      orig,
			NRet:    1,
			Protect: true,
		}, thread, lua.LNumber(level)); err != nil {
			L.RaiseError("%s", err.Error())
		}
		tb := L.Get(-1).String()
		L.Pop(1)
		if msg != "" {
			if tb != "" {
				tb = msg + "\n" + tb
			} else {
				tb = msg
			}
		}
		L.Push(lua.LString(tb))
		return 1
	}

	// Compensate for this Go wrapper frame by incrementing level by 1.
	if err := L.CallByParam(lua.P{
		Fn:      orig,
		NRet:    1,
		Protect: true,
	}, lua.LString(msg), lua.LNumber(level+1)); err != nil {
		L.RaiseError("%s", err.Error())
	}
	return 1
}

func debugGetInfo(L *lua.LState) int {
	orig := L.Get(lua.UpvalueIndex(1))
	top := L.GetTop()

	var args []lua.LValue
	if top >= 1 {
		first := L.Get(1)
		if num, ok := first.(lua.LNumber); ok {
			// Compensate for this Go wrapper frame by incrementing stack level by 1.
			args = append(args, lua.LNumber(num+1))
		} else {
			args = append(args, first)
		}
	}
	for i := 2; i <= top; i++ {
		args = append(args, L.Get(i))
	}

	if err := L.CallByParam(lua.P{
		Fn:      orig,
		NRet:    1,
		Protect: true,
	}, args...); err != nil {
		L.RaiseError("%s", err.Error())
	}

	res := L.Get(-1)
	if tbl, ok := res.(*lua.LTable); ok {
		if tbl.RawGetString("short_src") == lua.LNil {
			src := lua.LVAsString(tbl.RawGetString("source"))
			tbl.RawSetString("short_src", lua.LString(formatShortSrc(src)))
		}
	}
	return 1
}

const maxShortSrcLen = 60

func formatShortSrc(source string) string {
	if source == "" {
		return ""
	}
	switch source[0] {
	case '=':
		s := source[1:]
		if len(s) >= maxShortSrcLen {
			return s[:maxShortSrcLen-1]
		}
		return s
	case '@':
		s := source[1:]
		if len(s) >= maxShortSrcLen {
			return "..." + s[len(s)-(maxShortSrcLen-4):]
		}
		return s
	default:
		line := source
		truncated := false
		if idx := strings.IndexAny(line, "\r\n"); idx >= 0 {
			line = line[:idx]
			truncated = true
		}
		const prefix = `[string "`
		const suffix = `"]`
		const ellipsis = "..."
		maxContent := maxShortSrcLen - len(prefix) - len(suffix)
		if len(line) > maxContent {
			return fmt.Sprintf("%s%s%s%s", prefix, line[:maxContent-len(ellipsis)], ellipsis, suffix)
		}
		if truncated {
			if len(line)+len(ellipsis) > maxContent {
				return fmt.Sprintf("%s%s%s%s", prefix, line[:maxContent-len(ellipsis)], ellipsis, suffix)
			}
			return fmt.Sprintf("%s%s%s%s", prefix, line, ellipsis, suffix)
		}
		return fmt.Sprintf("%s%s%s", prefix, line, suffix)
	}
}
