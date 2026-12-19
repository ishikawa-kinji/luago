package encoding

import (
	stdjson "encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/modules/buffer"
)

const (
	jsonNullMT  = "luago.json.null"
	jsonArrayMT = "luago.json.array"
)

type jsonNull struct{}

// JSONLoader returns the Lua module loader for `require("json")`.
func JSONLoader() lua.LGFunction {
	return func(L *lua.LState) int {
		nullMeta := L.NewTypeMetatable(jsonNullMT)
		nullMeta.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LString("null"))
			return 1
		}))

		arrayMeta := L.NewTypeMetatable(jsonArrayMT)

		// Per-LState userdata sentinel (never shared across states).
		nullUD := L.NewUserData()
		nullUD.Value = jsonNull{}
		L.SetMetatable(nullUD, nullMeta)

		mod := L.NewTable()
		L.SetField(mod, "null", nullUD)
		L.SetField(mod, "array", L.NewFunction(func(L *lua.LState) int {
			var tbl *lua.LTable
			if L.GetTop() == 0 || L.Get(1) == lua.LNil {
				tbl = L.NewTable()
			} else {
				tbl = L.CheckTable(1)
			}
			L.SetMetatable(tbl, arrayMeta)
			L.Push(tbl)
			return 1
		}))
		L.SetField(mod, "encode", L.NewFunction(jsonEncode))
		L.SetField(mod, "decode", L.NewFunction(func(L *lua.LState) int {
			raw, ok := buffer.AsBytes(L.CheckAny(1))
			if !ok {
				L.ArgError(1, "string or buffer expected")
			}
			var v any
			if err := stdjson.Unmarshal(raw, &v); err != nil {
				L.Push(lua.LNil)
				L.Push(lua.LString(err.Error()))
				return 2
			}
			L.Push(goToLua(L, v, nullUD))
			return 1
		}))

		L.Push(mod)
		return 1
	}
}

func jsonEncode(L *lua.LState) int {
	val := L.CheckAny(1)
	pretty := false
	indent := "  "
	if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		opts := L.CheckTable(2)
		pretty = lua.LVAsBool(opts.RawGetString("pretty"))
		if iv := opts.RawGetString("indent"); iv != lua.LNil {
			indent = iv.String()
		}
	}

	arrayMeta := L.GetTypeMetatable(jsonArrayMT)
	visited := make(map[*lua.LTable]bool)
	goVal, err := luaToJSON(val, arrayMeta, visited)
	if err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}

	var encoded []byte
	if pretty {
		encoded, err = stdjson.MarshalIndent(goVal, "", indent)
	} else {
		encoded, err = stdjson.Marshal(goVal)
	}
	if err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}

	L.Push(lua.LString(string(encoded)))
	return 1
}

func isArrayTable(tbl *lua.LTable, arrayMeta lua.LValue) (bool, int) {
	if tbl.Metatable == arrayMeta {
		return true, tbl.Len()
	}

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

func luaToJSON(lv lua.LValue, arrayMeta lua.LValue, visited map[*lua.LTable]bool) (any, error) {
	switch v := lv.(type) {
	case *lua.LNilType:
		return nil, nil
	case lua.LBool:
		return bool(v), nil
	case lua.LNumber:
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, errors.New("cannot encode NaN or Infinity as JSON")
		}
		return f, nil
	case lua.LString:
		return string(v), nil
	case *lua.LUserData:
		if _, ok := v.Value.(jsonNull); ok {
			return nil, nil
		}
		return nil, fmt.Errorf("cannot encode userdata as JSON")
	case *lua.LTable:
		if visited[v] {
			return nil, errors.New("cannot encode circular table reference as JSON")
		}
		visited[v] = true
		defer delete(visited, v)

		if isArr, length := isArrayTable(v, arrayMeta); isArr {
			arr := make([]any, length)
			for i := 0; i < length; i++ {
				elem, err := luaToJSON(v.RawGetInt(i+1), arrayMeta, visited)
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
				encErr = fmt.Errorf("cannot encode table key of type %s as JSON", k.Type().String())
				return
			}
			goVal, err := luaToJSON(val, arrayMeta, visited)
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
		return nil, fmt.Errorf("cannot encode %s as JSON", lv.Type().String())
	}
}

func goToLua(L *lua.LState, v any, nullUD *lua.LUserData) lua.LValue {
	switch val := v.(type) {
	case nil:
		return nullUD
	case bool:
		return lua.LBool(val)
	case float64:
		return lua.LNumber(val)
	case string:
		return lua.LString(val)
	case []any:
		tbl := L.CreateTable(len(val), 0)
		for i, elem := range val {
			tbl.RawSetInt(i+1, goToLua(L, elem, nullUD))
		}
		return tbl
	case map[string]any:
		tbl := L.CreateTable(0, len(val))
		for k, elem := range val {
			tbl.RawSetString(k, goToLua(L, elem, nullUD))
		}
		return tbl
	default:
		return nullUD
	}
}
