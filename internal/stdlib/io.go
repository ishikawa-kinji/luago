package stdlib

import lua "github.com/yuin/gopher-lua"

func patchIO(L *lua.LState) {
	mod, ok := L.GetGlobal("io").(*lua.LTable)
	if !ok {
		return
	}

	ioOpen := mod.RawGetString("open")
	ioInput := mod.RawGetString("input")
	ioType := mod.RawGetString("type")

	mod.RawSetString("lines", L.NewClosure(ioLines, ioOpen, ioInput))

	if mt, ok := L.GetTypeMetatable("FILE*").(*lua.LTable); ok {
		mt.RawSetString("lines", L.NewClosure(fileLines, ioType))
	}
}

func makeLineIterator(L *lua.LState, file lua.LValue, closeOnEOF bool) lua.LValue {
	return L.NewClosure(func(L *lua.LState) int {
		f := L.Get(lua.UpvalueIndex(1))
		readFn := L.GetField(f, "read")
		if err := L.CallByParam(lua.P{
			Fn:      readFn,
			NRet:    2,
			Protect: true,
		}, f, lua.LString("*l")); err != nil {
			L.RaiseError("%s", err.Error())
		}
		line := L.Get(-2)
		errVal := L.Get(-1)
		L.Pop(2)

		if line == lua.LNil {
			if errVal != lua.LNil {
				L.RaiseError("%s", errVal.String())
			}
			if closeOnEOF {
				closeFn := L.GetField(f, "close")
				_ = L.CallByParam(lua.P{
					Fn:      closeFn,
					NRet:    0,
					Protect: true,
				}, f)
			}
			L.Push(lua.LNil)
			return 1
		}
		L.Push(line)
		return 1
	}, file)
}

func ioLines(L *lua.LState) int {
	ioOpen := L.Get(lua.UpvalueIndex(1))
	ioInput := L.Get(lua.UpvalueIndex(2))

	if L.GetTop() == 0 || L.Get(1) == lua.LNil {
		if err := L.CallByParam(lua.P{
			Fn:      ioInput,
			NRet:    1,
			Protect: true,
		}); err != nil {
			L.RaiseError("%s", err.Error())
		}
		f := L.Get(-1)
		L.Pop(1)
		L.Push(makeLineIterator(L, f, false))
		return 1
	}

	filename := L.CheckString(1)
	if err := L.CallByParam(lua.P{
		Fn:      ioOpen,
		NRet:    2,
		Protect: true,
	}, lua.LString(filename), lua.LString("r")); err != nil {
		L.RaiseError("%s", err.Error())
	}
	f := L.Get(-2)
	errVal := L.Get(-1)
	L.Pop(2)
	if f == lua.LNil {
		L.RaiseError("cannot open file '%s' (%s)", filename, errVal.String())
	}
	L.Push(makeLineIterator(L, f, true))
	return 1
}

func fileLines(L *lua.LState) int {
	ioType := L.Get(lua.UpvalueIndex(1))
	self := L.CheckAny(1)

	if err := L.CallByParam(lua.P{
		Fn:      ioType,
		NRet:    1,
		Protect: true,
	}, self); err != nil {
		L.RaiseError("%s", err.Error())
	}
	typ := L.Get(-1)
	L.Pop(1)
	switch typ {
	case lua.LString("file"):
		// open file, OK
	case lua.LString("closed file"):
		L.RaiseError("attempt to use a closed file")
	default:
		L.ArgError(1, "FILE* expected, got "+self.Type().String())
	}

	L.Push(makeLineIterator(L, self, false))
	return 1
}
