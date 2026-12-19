package http

import (
	"net/url"
	"sort"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/eventloop"
)

// Loader returns the Lua module loader for `require("http")` bound to loop.
func Loader(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		registerServerMT(L)

		mod := L.NewTable()
		L.SetField(mod, "request", L.NewFunction(makeRequestFn(loop)))
		L.SetField(mod, "stream", L.NewFunction(makeStreamFn(loop)))
		L.SetField(mod, "get", L.NewFunction(makeMethodFn(loop, "GET", false)))
		L.SetField(mod, "head", L.NewFunction(makeMethodFn(loop, "HEAD", false)))
		L.SetField(mod, "delete", L.NewFunction(makeMethodFn(loop, "DELETE", false)))
		L.SetField(mod, "post", L.NewFunction(makeMethodFn(loop, "POST", true)))
		L.SetField(mod, "put", L.NewFunction(makeMethodFn(loop, "PUT", true)))
		L.SetField(mod, "patch", L.NewFunction(makeMethodFn(loop, "PATCH", true)))

		L.SetField(mod, "listen", L.NewFunction(makeListenFn(loop)))
		L.SetField(mod, "serve", L.NewFunction(makeServeFn(loop)))

		L.SetField(mod, "parse_url", L.NewFunction(httpParseURL))
		L.SetField(mod, "encode_query", L.NewFunction(httpEncodeQuery))
		L.SetField(mod, "decode_query", L.NewFunction(httpDecodeQuery))

		L.Push(mod)
		return 1
	}
}

func pushError(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func urlValuesToLua(L *lua.LState, vals url.Values) *lua.LTable {
	tbl := L.CreateTable(0, len(vals))
	for k, list := range vals {
		if len(list) == 1 {
			tbl.RawSetString(k, lua.LString(list[0]))
		} else if len(list) > 1 {
			tbl.RawSetString(k, lua.LString(list[0]))
		}
	}
	return tbl
}

func httpParseURL(L *lua.LState) int {
	raw := L.CheckString(1)
	u, err := url.Parse(raw)
	if err != nil {
		return pushError(L, err)
	}
	tbl := L.NewTable()
	tbl.RawSetString("scheme", lua.LString(u.Scheme))
	tbl.RawSetString("host", lua.LString(u.Host))
	tbl.RawSetString("hostname", lua.LString(u.Hostname()))
	tbl.RawSetString("port", lua.LString(u.Port()))
	tbl.RawSetString("path", lua.LString(u.Path))
	tbl.RawSetString("raw_query", lua.LString(u.RawQuery))
	tbl.RawSetString("query", urlValuesToLua(L, u.Query()))
	tbl.RawSetString("fragment", lua.LString(u.Fragment))
	if u.User != nil {
		tbl.RawSetString("user", lua.LString(u.User.String()))
	} else {
		tbl.RawSetString("user", lua.LString(""))
	}
	L.Push(tbl)
	return 1
}

func httpEncodeQuery(L *lua.LState) int {
	tbl := L.CheckTable(1)
	vals := url.Values{}
	tbl.ForEach(func(k, v lua.LValue) {
		key := k.String()
		if arr, ok := v.(*lua.LTable); ok {
			n := arr.Len()
			for i := 1; i <= n; i++ {
				vals.Add(key, arr.RawGetInt(i).String())
			}
			return
		}
		if v != lua.LNil {
			vals.Set(key, v.String())
		}
	})
	// url.Values.Encode already sorts keys deterministically.
	L.Push(lua.LString(vals.Encode()))
	return 1
}

func httpDecodeQuery(L *lua.LState) int {
	raw := L.CheckString(1)
	vals, err := url.ParseQuery(raw)
	if err != nil {
		return pushError(L, err)
	}
	tbl := L.CreateTable(0, len(vals))
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		list := vals[k]
		if len(list) == 1 {
			tbl.RawSetString(k, lua.LString(list[0]))
		} else {
			arr := L.CreateTable(len(list), 0)
			for i, item := range list {
				arr.RawSetInt(i+1, lua.LString(item))
			}
			tbl.RawSetString(k, arr)
		}
	}
	L.Push(tbl)
	return 1
}
