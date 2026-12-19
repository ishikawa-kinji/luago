package stdlib

import (
	"math"
	"math/bits"

	lua "github.com/yuin/gopher-lua"
)

func openBit32(L *lua.LState) {
	mod := L.RegisterModule("bit32", bit32Funcs).(*lua.LTable)
	registerLoaded(L, "bit32", mod)
}

var bit32Funcs = map[string]lua.LGFunction{
	"arshift": bit32ARShift,
	"band":    bit32And,
	"bnot":    bit32Not,
	"bor":     bit32Or,
	"btest":   bit32Test,
	"bxor":    bit32Xor,
	"extract": bit32Extract,
	"lrotate": bit32LRotate,
	"lshift":  bit32LShift,
	"replace": bit32Replace,
	"rrotate": bit32RRotate,
	"rshift":  bit32RShift,
}

func toUint32(L *lua.LState, idx int) uint32 {
	n := float64(L.CheckNumber(idx))
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0
	}
	m := math.Mod(math.Floor(n), 4294967296.0)
	if m < 0 {
		m += 4294967296.0
	}
	return uint32(m)
}

func bit32AndAux(L *lua.LState) uint32 {
	res := uint32(0xFFFFFFFF)
	top := L.GetTop()
	for i := 1; i <= top; i++ {
		res &= toUint32(L, i)
	}
	return res
}

func bit32And(L *lua.LState) int {
	L.Push(lua.LNumber(bit32AndAux(L)))
	return 1
}

func bit32Or(L *lua.LState) int {
	var res uint32
	top := L.GetTop()
	for i := 1; i <= top; i++ {
		res |= toUint32(L, i)
	}
	L.Push(lua.LNumber(res))
	return 1
}

func bit32Xor(L *lua.LState) int {
	var res uint32
	top := L.GetTop()
	for i := 1; i <= top; i++ {
		res ^= toUint32(L, i)
	}
	L.Push(lua.LNumber(res))
	return 1
}

func bit32Not(L *lua.LState) int {
	L.Push(lua.LNumber(^toUint32(L, 1)))
	return 1
}

func bit32Test(L *lua.LState) int {
	L.Push(lua.LBool(bit32AndAux(L) != 0))
	return 1
}

func bit32LShift(L *lua.LState) int {
	x := toUint32(L, 1)
	disp := L.CheckInt(2)
	if disp < 0 {
		L.Push(lua.LNumber(rshift(x, -disp)))
	} else {
		L.Push(lua.LNumber(lshift(x, disp)))
	}
	return 1
}

func bit32RShift(L *lua.LState) int {
	x := toUint32(L, 1)
	disp := L.CheckInt(2)
	if disp < 0 {
		L.Push(lua.LNumber(lshift(x, -disp)))
	} else {
		L.Push(lua.LNumber(rshift(x, disp)))
	}
	return 1
}

func lshift(x uint32, disp int) uint32 {
	if disp >= 32 {
		return 0
	}
	return x << uint(disp)
}

func rshift(x uint32, disp int) uint32 {
	if disp >= 32 {
		return 0
	}
	return x >> uint(disp)
}

func bit32ARShift(L *lua.LState) int {
	x := toUint32(L, 1)
	disp := L.CheckInt(2)
	var res uint32
	if disp < 0 {
		res = lshift(x, -disp)
	} else if disp >= 32 {
		if int32(x) < 0 {
			res = 0xFFFFFFFF
		} else {
			res = 0
		}
	} else {
		res = uint32(int32(x) >> uint(disp))
	}
	L.Push(lua.LNumber(res))
	return 1
}

func bit32LRotate(L *lua.LState) int {
	x := toUint32(L, 1)
	disp := L.CheckInt(2)
	d := ((disp % 32) + 32) % 32
	L.Push(lua.LNumber(bits.RotateLeft32(x, d)))
	return 1
}

func bit32RRotate(L *lua.LState) int {
	x := toUint32(L, 1)
	disp := L.CheckInt(2)
	d := ((disp % 32) + 32) % 32
	L.Push(lua.LNumber(bits.RotateLeft32(x, -d)))
	return 1
}

func checkFieldArgs(L *lua.LState, fieldIdx int) (field, width uint, mask uint32) {
	f := L.CheckInt(fieldIdx)
	if f < 0 {
		L.ArgError(fieldIdx, "field cannot be negative")
	}
	w := L.OptInt(fieldIdx+1, 1)
	if w <= 0 {
		L.ArgError(fieldIdx+1, "width must be positive")
	}
	if f+w > 32 {
		L.RaiseError("trying to access non-existent bits")
	}
	field = uint(f)
	width = uint(w)
	if width == 32 {
		mask = 0xFFFFFFFF
	} else {
		mask = (uint32(1) << width) - 1
	}
	return field, width, mask
}

func bit32Extract(L *lua.LState) int {
	n := toUint32(L, 1)
	field, _, mask := checkFieldArgs(L, 2)
	L.Push(lua.LNumber((n >> field) & mask))
	return 1
}

func bit32Replace(L *lua.LState) int {
	n := toUint32(L, 1)
	v := toUint32(L, 2)
	field, _, mask := checkFieldArgs(L, 3)
	res := (n & ^(mask << field)) | ((v & mask) << field)
	L.Push(lua.LNumber(res))
	return 1
}
