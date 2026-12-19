package formats

import (
	"errors"
	"os"

	stdtoml "github.com/pelletier/go-toml/v2"
	lua "github.com/yuin/gopher-lua"
)

// TOMLLoader returns the Lua module loader for `require("toml")`.
func TOMLLoader() lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()
		L.SetField(mod, "decode", L.NewFunction(tomlDecode))
		L.SetField(mod, "encode", L.NewFunction(tomlEncode))
		L.SetField(mod, "read_file", L.NewFunction(tomlReadFile))
		L.SetField(mod, "write_file", L.NewFunction(tomlWriteFile))
		L.Push(mod)
		return 1
	}
}

func tomlDecode(L *lua.LState) int {
	raw := checkBytesArg(L, 1)
	var v map[string]any
	if err := stdtoml.Unmarshal(raw, &v); err != nil {
		return pushError(L, err)
	}
	L.Push(goToLua(L, v))
	return 1
}

func tomlReadFile(L *lua.LState) int {
	raw, err := os.ReadFile(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	var v map[string]any
	if err := stdtoml.Unmarshal(raw, &v); err != nil {
		return pushError(L, err)
	}
	L.Push(goToLua(L, v))
	return 1
}

func encodeTOMLTable(tbl *lua.LTable) ([]byte, error) {
	visited := make(map[*lua.LTable]bool)
	goVal, err := luaToGo(tbl, visited)
	if err != nil {
		return nil, err
	}
	obj, ok := goVal.(map[string]any)
	if !ok {
		return nil, errors.New("toml root value must be a key-value table (not an array)")
	}
	return stdtoml.Marshal(obj)
}

func tomlEncode(L *lua.LState) int {
	tbl := L.CheckTable(1)
	out, err := encodeTOMLTable(tbl)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(string(out)))
	return 1
}

func tomlWriteFile(L *lua.LState) int {
	filePath := L.CheckString(1)
	tbl := L.CheckTable(2)
	out, err := encodeTOMLTable(tbl)
	if err != nil {
		return pushError(L, err)
	}
	if err := os.WriteFile(filePath, out, 0o644); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}
