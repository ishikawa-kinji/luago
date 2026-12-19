package formats

import (
	"bytes"
	"io"
	"os"

	lua "github.com/yuin/gopher-lua"
	stdyaml "gopkg.in/yaml.v3"
)

// YAMLLoader returns the Lua module loader for `require("yaml")`.
func YAMLLoader() lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()
		L.SetField(mod, "decode", L.NewFunction(yamlDecode))
		L.SetField(mod, "decode_all", L.NewFunction(yamlDecodeAll))
		L.SetField(mod, "encode", L.NewFunction(yamlEncode))
		L.SetField(mod, "read_file", L.NewFunction(yamlReadFile))
		L.SetField(mod, "write_file", L.NewFunction(yamlWriteFile))
		L.Push(mod)
		return 1
	}
}

func yamlDecode(L *lua.LState) int {
	raw := checkBytesArg(L, 1)
	var v any
	if err := stdyaml.Unmarshal(raw, &v); err != nil {
		return pushError(L, err)
	}
	L.Push(goToLua(L, v))
	return 1
}

func yamlDecodeAll(L *lua.LState) int {
	raw := checkBytesArg(L, 1)
	dec := stdyaml.NewDecoder(bytes.NewReader(raw))
	tbl := L.NewTable()
	idx := 0
	for {
		var v any
		err := dec.Decode(&v)
		if err == io.EOF {
			break
		}
		if err != nil {
			return pushError(L, err)
		}
		idx++
		tbl.RawSetInt(idx, goToLua(L, v))
	}
	L.Push(tbl)
	return 1
}

func yamlReadFile(L *lua.LState) int {
	raw, err := os.ReadFile(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	var v any
	if err := stdyaml.Unmarshal(raw, &v); err != nil {
		return pushError(L, err)
	}
	L.Push(goToLua(L, v))
	return 1
}

func encodeYAMLValue(L *lua.LState, val lua.LValue, optsIdx int) (string, error) {
	indent := 2
	if L.GetTop() >= optsIdx && L.Get(optsIdx) != lua.LNil {
		opts := L.CheckTable(optsIdx)
		if iv, ok := opts.RawGetString("indent").(lua.LNumber); ok && int(iv) > 0 {
			indent = int(iv)
		}
	}

	visited := make(map[*lua.LTable]bool)
	goVal, err := luaToGo(val, visited)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	enc := stdyaml.NewEncoder(&buf)
	enc.SetIndent(indent)
	if err := enc.Encode(goVal); err != nil {
		_ = enc.Close()
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func yamlEncode(L *lua.LState) int {
	out, err := encodeYAMLValue(L, L.CheckAny(1), 2)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(out))
	return 1
}

func yamlWriteFile(L *lua.LState) int {
	filePath := L.CheckString(1)
	out, err := encodeYAMLValue(L, L.CheckAny(2), 3)
	if err != nil {
		return pushError(L, err)
	}
	if err := os.WriteFile(filePath, []byte(out), 0o644); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}
