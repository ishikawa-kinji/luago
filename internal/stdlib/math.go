package stdlib

import (
	"math"
	"math/rand"
	"time"

	lua "github.com/yuin/gopher-lua"
)

func patchMath(L *lua.LState) {
	mod, ok := L.GetGlobal("math").(*lua.LTable)
	if !ok {
		return
	}

	mod.RawSetString("huge", lua.LNumber(math.Inf(1)))

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	mod.RawSetString("random", L.NewFunction(func(L *lua.LState) int {
		switch L.GetTop() {
		case 0:
			L.Push(lua.LNumber(rng.Float64()))
		case 1:
			u := L.CheckInt64(1)
			if u < 1 {
				L.ArgError(1, "interval is empty")
			}
			L.Push(lua.LNumber(rng.Int63n(u) + 1))
		case 2:
			l := L.CheckInt64(1)
			u := L.CheckInt64(2)
			if u < l {
				L.ArgError(2, "interval is empty")
			}
			if u == l {
				L.Push(lua.LNumber(l))
			} else {
				span := u - l
				// Guard against int64 overflow when span == math.MaxInt64
				if span < 0 || span == math.MaxInt64 {
					L.ArgError(2, "interval too large")
				}
				L.Push(lua.LNumber(l + rng.Int63n(span+1)))
			}
		default:
			L.RaiseError("wrong number of arguments")
		}
		return 1
	}))

	mod.RawSetString("randomseed", L.NewFunction(func(L *lua.LState) int {
		rng.Seed(L.CheckInt64(1))
		return 0
	}))

	mod.RawSetString("log", L.NewFunction(mathLog))
}

func mathLog(L *lua.LState) int {
	x := float64(L.CheckNumber(1))
	if L.GetTop() < 2 || L.Get(2) == lua.LNil {
		L.Push(lua.LNumber(math.Log(x)))
		return 1
	}
	base := float64(L.CheckNumber(2))
	switch base {
	case 10:
		L.Push(lua.LNumber(math.Log10(x)))
	case 2:
		L.Push(lua.LNumber(math.Log2(x)))
	default:
		L.Push(lua.LNumber(math.Log(x) / math.Log(base)))
	}
	return 1
}
