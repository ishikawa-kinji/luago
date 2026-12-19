package formats

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/modules/buffer"
)

func pushError(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func checkBytesArg(L *lua.LState, idx int) []byte {
	data, ok := buffer.AsBytes(L.CheckAny(idx))
	if !ok {
		L.ArgError(idx, "string or buffer expected")
	}
	return data
}

func isArrayTable(tbl *lua.LTable) (bool, int) {
	total := 0
	maxIdx := 0
	minIdx := 0
	allIntKeys := true

	tbl.ForEach(func(k, _ lua.LValue) {
		total++
		if !allIntKeys {
			return
		}
		num, ok := k.(lua.LNumber)
		if !ok {
			allIntKeys = false
			return
		}
		f := float64(num)
		if f < 1 || math.Trunc(f) != f {
			allIntKeys = false
			return
		}
		idx := int(f)
		if minIdx == 0 || idx < minIdx {
			minIdx = idx
		}
		if idx > maxIdx {
			maxIdx = idx
		}
	})

	if total > 0 && allIntKeys && minIdx == 1 && maxIdx == total {
		return true, total
	}
	return false, 0
}

// LuaToGo converts a Lua value into a Go representation (detecting cycles and
// preserving integer numbers as int64).
func LuaToGo(lv lua.LValue) (any, error) {
	return luaToGo(lv, make(map[*lua.LTable]bool))
}

// GoToLua converts a Go value into its corresponding Lua representation.
func GoToLua(L *lua.LState, v any) lua.LValue {
	return goToLua(L, v)
}

func luaToGo(lv lua.LValue, visited map[*lua.LTable]bool) (any, error) {
	switch v := lv.(type) {
	case *lua.LNilType:
		return nil, nil
	case lua.LBool:
		return bool(v), nil
	case lua.LNumber:
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, errors.New("cannot encode NaN or Infinity")
		}
		if math.Trunc(f) == f && f >= float64(math.MinInt64) && f < float64(math.MaxInt64) {
			return int64(f), nil
		}
		return f, nil
	case lua.LString:
		return string(v), nil
	case *lua.LTable:
		if visited[v] {
			return nil, errors.New("cannot encode circular table reference")
		}
		visited[v] = true
		defer delete(visited, v)

		if isArr, length := isArrayTable(v); isArr {
			arr := make([]any, length)
			for i := 0; i < length; i++ {
				elem, err := luaToGo(v.RawGetInt(i+1), visited)
				if err != nil {
					return nil, err
				}
				arr[i] = elem
			}
			return arr, nil
		}

		obj := make(map[string]any)
		var encErr error
		v.ForEach(func(k, val lua.LValue) {
			if encErr != nil {
				return
			}
			var keyStr string
			switch kv := k.(type) {
			case lua.LString:
				keyStr = string(kv)
			case lua.LNumber:
				keyStr = strconv.FormatFloat(float64(kv), 'g', -1, 64)
			default:
				encErr = fmt.Errorf("cannot encode table key of type %s", k.Type().String())
				return
			}
			goVal, err := luaToGo(val, visited)
			if err != nil {
				encErr = err
				return
			}
			obj[keyStr] = goVal
		})
		if encErr != nil {
			return nil, encErr
		}
		return obj, nil
	default:
		return nil, fmt.Errorf("cannot encode %s", lv.Type().String())
	}
}

func goToLua(L *lua.LState, v any) lua.LValue {
	switch val := v.(type) {
	case nil:
		return lua.LNil
	case bool:
		return lua.LBool(val)
	case string:
		return lua.LString(val)
	case []byte:
		return lua.LString(string(val))
	case int:
		return lua.LNumber(val)
	case int8:
		return lua.LNumber(val)
	case int16:
		return lua.LNumber(val)
	case int32:
		return lua.LNumber(val)
	case int64:
		return lua.LNumber(val)
	case uint:
		return lua.LNumber(val)
	case uint8:
		return lua.LNumber(val)
	case uint16:
		return lua.LNumber(val)
	case uint32:
		return lua.LNumber(val)
	case uint64:
		return lua.LNumber(val)
	case float32:
		return lua.LNumber(val)
	case float64:
		return lua.LNumber(val)
	case time.Time:
		return lua.LString(val.Format(time.RFC3339))
	case []any:
		tbl := L.CreateTable(len(val), 0)
		for i, elem := range val {
			tbl.RawSetInt(i+1, goToLua(L, elem))
		}
		return tbl
	case map[string]any:
		tbl := L.CreateTable(0, len(val))
		for k, elem := range val {
			tbl.RawSetString(k, goToLua(L, elem))
		}
		return tbl
	case map[any]any:
		tbl := L.CreateTable(0, len(val))
		for k, elem := range val {
			tbl.RawSetString(fmt.Sprint(k), goToLua(L, elem))
		}
		return tbl
	default:
		return lua.LString(fmt.Sprint(val))
	}
}
