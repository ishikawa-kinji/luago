//go:build windows

package registry

import (
	"fmt"
	"strings"

	lua "github.com/yuin/gopher-lua"
	winreg "golang.org/x/sys/windows/registry"
)

const regKeyTypeName = "luago.regkey"

type regKeyHandle struct {
	key    winreg.Key
	path   string
	closed bool
}

// Loader returns the Lua module loader for `require("registry")`.
func Loader() lua.LGFunction {
	return func(L *lua.LState) int {
		registerKeyMetatable(L)

		mod := L.NewTable()
		// Root key constants
		L.SetField(mod, "HKCR", lua.LString("HKCR"))
		L.SetField(mod, "HKCU", lua.LString("HKCU"))
		L.SetField(mod, "HKLM", lua.LString("HKLM"))
		L.SetField(mod, "HKU", lua.LString("HKU"))
		L.SetField(mod, "HKCC", lua.LString("HKCC"))

		// Value type constants
		L.SetField(mod, "SZ", lua.LString("SZ"))
		L.SetField(mod, "EXPAND_SZ", lua.LString("EXPAND_SZ"))
		L.SetField(mod, "DWORD", lua.LString("DWORD"))
		L.SetField(mod, "QWORD", lua.LString("QWORD"))
		L.SetField(mod, "BINARY", lua.LString("BINARY"))
		L.SetField(mod, "MULTI_SZ", lua.LString("MULTI_SZ"))
		L.SetField(mod, "NONE", lua.LString("NONE"))

		L.SetFuncs(mod, registryFuncs)
		L.Push(mod)
		return 1
	}
}

var registryFuncs = map[string]lua.LGFunction{
	"open":          regOpen,
	"create_key":    regCreateKey,
	"key_exists":    regKeyExists,
	"delete_key":    regDeleteKey,
	"delete_tree":   regDeleteTree,
	"get":           regGet,
	"set":           regSet,
	"delete_value":  regDeleteValue,
	"list_subkeys":  regListSubkeys,
	"list_values":   regListValues,
	"expand_string": regExpandString,
}

func registerKeyMetatable(L *lua.LState) {
	mt := L.NewTypeMetatable(regKeyTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		h := checkKeyHandle(L, 1)
		if h.closed {
			L.Push(lua.LString("regkey (closed)"))
		} else {
			L.Push(lua.LString("regkey (" + h.path + ")"))
		}
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"get":          keyGet,
		"set":          keySet,
		"delete_value": keyDeleteValue,
		"subkeys":      keySubkeys,
		"values":       keyValues,
		"close":        keyClose,
	})
	mt.RawSetString("__index", index)
}

func checkKeyHandle(L *lua.LState, idx int) *regKeyHandle {
	ud := L.CheckUserData(idx)
	if h, ok := ud.Value.(*regKeyHandle); ok {
		return h
	}
	L.ArgError(idx, "regkey expected")
	return nil
}

func checkOpenKey(L *lua.LState, idx int) *regKeyHandle {
	h := checkKeyHandle(L, idx)
	if h.closed {
		L.RaiseError("registry key handle is closed")
	}
	return h
}

func pushError(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func parseRootKey(L *lua.LState, idx int) (winreg.Key, string) {
	raw := strings.ToUpper(strings.TrimSpace(L.CheckString(idx)))
	switch raw {
	case "HKCR", "HKEY_CLASSES_ROOT":
		return winreg.CLASSES_ROOT, "HKCR"
	case "HKCU", "HKEY_CURRENT_USER":
		return winreg.CURRENT_USER, "HKCU"
	case "HKLM", "HKEY_LOCAL_MACHINE":
		return winreg.LOCAL_MACHINE, "HKLM"
	case "HKU", "HKEY_USERS":
		return winreg.USERS, "HKU"
	case "HKCC", "HKEY_CURRENT_CONFIG":
		return winreg.CURRENT_CONFIG, "HKCC"
	default:
		L.ArgError(idx, "unknown registry root key: "+raw)
		return 0, ""
	}
}

func parseAccess(L *lua.LState, idx int) uint32 {
	if L.GetTop() < idx || L.Get(idx) == lua.LNil {
		return winreg.QUERY_VALUE | winreg.ENUMERATE_SUB_KEYS
	}
	mode := strings.ToLower(strings.TrimSpace(L.CheckString(idx)))
	switch mode {
	case "read":
		return winreg.QUERY_VALUE | winreg.ENUMERATE_SUB_KEYS
	case "write":
		return winreg.QUERY_VALUE | winreg.SET_VALUE | winreg.CREATE_SUB_KEY | winreg.ENUMERATE_SUB_KEYS
	case "all":
		return winreg.ALL_ACCESS
	default:
		L.ArgError(idx, "invalid access mode (expected 'read', 'write', or 'all')")
		return 0
	}
}

func readRegistryValue(L *lua.LState, key winreg.Key, name string) (lua.LValue, string, error) {
	_, valType, err := key.GetValue(name, nil)
	if err != nil && err != winreg.ErrShortBuffer {
		return nil, "", err
	}

	switch valType {
	case winreg.SZ:
		s, _, err := key.GetStringValue(name)
		if err != nil {
			return nil, "", err
		}
		return lua.LString(s), "SZ", nil
	case winreg.EXPAND_SZ:
		s, _, err := key.GetStringValue(name)
		if err != nil {
			return nil, "", err
		}
		return lua.LString(s), "EXPAND_SZ", nil
	case winreg.DWORD:
		v, _, err := key.GetIntegerValue(name)
		if err != nil {
			return nil, "", err
		}
		return lua.LNumber(uint32(v)), "DWORD", nil
	case winreg.QWORD:
		v, _, err := key.GetIntegerValue(name)
		if err != nil {
			return nil, "", err
		}
		return lua.LNumber(v), "QWORD", nil
	case winreg.MULTI_SZ:
		ss, _, err := key.GetStringsValue(name)
		if err != nil {
			return nil, "", err
		}
		tbl := L.CreateTable(len(ss), 0)
		for i, s := range ss {
			tbl.RawSetInt(i+1, lua.LString(s))
		}
		return tbl, "MULTI_SZ", nil
	case winreg.BINARY:
		b, _, err := key.GetBinaryValue(name)
		if err != nil {
			return nil, "", err
		}
		return lua.LString(string(b)), "BINARY", nil
	case winreg.NONE:
		b, _, err := key.GetBinaryValue(name)
		if err != nil {
			return nil, "", err
		}
		return lua.LString(string(b)), "NONE", nil
	default:
		b, _, err := key.GetBinaryValue(name)
		if err != nil {
			return nil, "", err
		}
		return lua.LString(string(b)), "BINARY", nil
	}
}

func writeRegistryValue(L *lua.LState, key winreg.Key, name string, val lua.LValue, typeArg string) error {
	valType := strings.ToUpper(strings.TrimSpace(typeArg))
	if valType == "" {
		switch val.Type() {
		case lua.LTString:
			valType = "SZ"
		case lua.LTNumber:
			valType = "DWORD"
		case lua.LTTable:
			valType = "MULTI_SZ"
		default:
			return fmt.Errorf("cannot infer registry value type from %s", val.Type().String())
		}
	}

	switch valType {
	case "SZ":
		if val.Type() != lua.LTString && val.Type() != lua.LTNumber {
			return fmt.Errorf("SZ value must be a string, got %s", val.Type().String())
		}
		return key.SetStringValue(name, val.String())
	case "EXPAND_SZ":
		if val.Type() != lua.LTString && val.Type() != lua.LTNumber {
			return fmt.Errorf("EXPAND_SZ value must be a string, got %s", val.Type().String())
		}
		return key.SetExpandStringValue(name, val.String())
	case "DWORD":
		num, ok := val.(lua.LNumber)
		if !ok {
			return fmt.Errorf("DWORD value must be a number, got %s", val.Type().String())
		}
		return key.SetDWordValue(name, uint32(int64(num)))
	case "QWORD":
		num, ok := val.(lua.LNumber)
		if !ok {
			return fmt.Errorf("QWORD value must be a number, got %s", val.Type().String())
		}
		return key.SetQWordValue(name, uint64(num))
	case "BINARY":
		str, ok := val.(lua.LString)
		if !ok {
			return fmt.Errorf("BINARY value must be a string, got %s", val.Type().String())
		}
		return key.SetBinaryValue(name, []byte(string(str)))
	case "MULTI_SZ":
		tbl, ok := val.(*lua.LTable)
		if !ok {
			return fmt.Errorf("MULTI_SZ value must be a table of strings, got %s", val.Type().String())
		}
		n := tbl.Len()
		items := make([]string, n)
		for i := 0; i < n; i++ {
			elem := tbl.RawGetInt(i + 1)
			if elem.Type() != lua.LTString && elem.Type() != lua.LTNumber {
				return fmt.Errorf("MULTI_SZ element %d must be a string, got %s", i+1, elem.Type().String())
			}
			items[i] = elem.String()
		}
		return key.SetStringsValue(name, items)
	default:
		return fmt.Errorf("unsupported registry value type: %s", valType)
	}
}

func stringSliceToTable(L *lua.LState, items []string) *lua.LTable {
	tbl := L.CreateTable(len(items), 0)
	for i, s := range items {
		tbl.RawSetInt(i+1, lua.LString(s))
	}
	return tbl
}

func deleteTreeRecursive(root winreg.Key, subkey string) error {
	k, err := winreg.OpenKey(root, subkey, winreg.READ|winreg.ENUMERATE_SUB_KEYS)
	if err != nil {
		return err
	}
	children, readErr := k.ReadSubKeyNames(-1)
	k.Close()
	if readErr != nil {
		return readErr
	}
	for _, child := range children {
		childPath := subkey + `\` + child
		if err := deleteTreeRecursive(root, childPath); err != nil {
			return err
		}
	}
	return winreg.DeleteKey(root, subkey)
}

// --- Module functions ---

func regOpen(L *lua.LState) int {
	root, rootName := parseRootKey(L, 1)
	subkey := L.CheckString(2)
	access := parseAccess(L, 3)

	k, err := winreg.OpenKey(root, subkey, access)
	if err != nil {
		return pushError(L, err)
	}
	ud := L.NewUserData()
	ud.Value = &regKeyHandle{
		key:  k,
		path: rootName + `\` + subkey,
	}
	L.SetMetatable(ud, L.GetTypeMetatable(regKeyTypeName))
	L.Push(ud)
	return 1
}

func regCreateKey(L *lua.LState) int {
	root, _ := parseRootKey(L, 1)
	subkey := L.CheckString(2)

	k, openedExisting, err := winreg.CreateKey(root, subkey, winreg.ALL_ACCESS)
	if err != nil {
		return pushError(L, err)
	}
	k.Close()
	L.Push(lua.LBool(openedExisting))
	return 1
}

func regKeyExists(L *lua.LState) int {
	root, _ := parseRootKey(L, 1)
	subkey := L.CheckString(2)

	k, err := winreg.OpenKey(root, subkey, winreg.QUERY_VALUE)
	if err != nil {
		L.Push(lua.LFalse)
		return 1
	}
	k.Close()
	L.Push(lua.LTrue)
	return 1
}

func regDeleteKey(L *lua.LState) int {
	root, _ := parseRootKey(L, 1)
	subkey := L.CheckString(2)

	if err := winreg.DeleteKey(root, subkey); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func regDeleteTree(L *lua.LState) int {
	root, _ := parseRootKey(L, 1)
	subkey := L.CheckString(2)

	if err := deleteTreeRecursive(root, subkey); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func regGet(L *lua.LState) int {
	root, _ := parseRootKey(L, 1)
	subkey := L.CheckString(2)
	name := L.CheckString(3)

	k, err := winreg.OpenKey(root, subkey, winreg.QUERY_VALUE)
	if err != nil {
		return pushError(L, err)
	}
	defer k.Close()

	val, valType, err := readRegistryValue(L, k, name)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(val)
	L.Push(lua.LString(valType))
	return 2
}

func regSet(L *lua.LState) int {
	root, _ := parseRootKey(L, 1)
	subkey := L.CheckString(2)
	name := L.CheckString(3)
	val := L.CheckAny(4)
	typeArg := L.OptString(5, "")

	k, _, err := winreg.CreateKey(root, subkey, winreg.SET_VALUE|winreg.CREATE_SUB_KEY)
	if err != nil {
		return pushError(L, err)
	}
	defer k.Close()

	if err := writeRegistryValue(L, k, name, val, typeArg); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func regDeleteValue(L *lua.LState) int {
	root, _ := parseRootKey(L, 1)
	subkey := L.CheckString(2)
	name := L.CheckString(3)

	k, err := winreg.OpenKey(root, subkey, winreg.SET_VALUE)
	if err != nil {
		return pushError(L, err)
	}
	defer k.Close()

	if err := k.DeleteValue(name); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func regListSubkeys(L *lua.LState) int {
	root, _ := parseRootKey(L, 1)
	subkey := L.CheckString(2)

	k, err := winreg.OpenKey(root, subkey, winreg.ENUMERATE_SUB_KEYS)
	if err != nil {
		return pushError(L, err)
	}
	defer k.Close()

	names, err := k.ReadSubKeyNames(-1)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(stringSliceToTable(L, names))
	return 1
}

func regListValues(L *lua.LState) int {
	root, _ := parseRootKey(L, 1)
	subkey := L.CheckString(2)

	k, err := winreg.OpenKey(root, subkey, winreg.QUERY_VALUE)
	if err != nil {
		return pushError(L, err)
	}
	defer k.Close()

	names, err := k.ReadValueNames(-1)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(stringSliceToTable(L, names))
	return 1
}

func regExpandString(L *lua.LState) int {
	expanded, err := winreg.ExpandString(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(expanded))
	return 1
}

// --- Handle methods ---

func keyGet(L *lua.LState) int {
	h := checkOpenKey(L, 1)
	name := L.CheckString(2)
	val, valType, err := readRegistryValue(L, h.key, name)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(val)
	L.Push(lua.LString(valType))
	return 2
}

func keySet(L *lua.LState) int {
	h := checkOpenKey(L, 1)
	name := L.CheckString(2)
	val := L.CheckAny(3)
	typeArg := L.OptString(4, "")
	if err := writeRegistryValue(L, h.key, name, val, typeArg); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func keyDeleteValue(L *lua.LState) int {
	h := checkOpenKey(L, 1)
	name := L.CheckString(2)
	if err := h.key.DeleteValue(name); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func keySubkeys(L *lua.LState) int {
	h := checkOpenKey(L, 1)
	names, err := h.key.ReadSubKeyNames(-1)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(stringSliceToTable(L, names))
	return 1
}

func keyValues(L *lua.LState) int {
	h := checkOpenKey(L, 1)
	names, err := h.key.ReadValueNames(-1)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(stringSliceToTable(L, names))
	return 1
}

func keyClose(L *lua.LState) int {
	h := checkKeyHandle(L, 1)
	if h.closed {
		L.Push(lua.LTrue)
		return 1
	}
	h.closed = true
	if err := h.key.Close(); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}
