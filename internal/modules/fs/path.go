package fs

import (
	"path/filepath"

	lua "github.com/yuin/gopher-lua"
)

// PathLoader returns the Lua module loader for `require("path")`.
func PathLoader() lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()
		L.SetField(mod, "sep", lua.LString(string(filepath.Separator)))
		L.SetField(mod, "list_sep", lua.LString(string(filepath.ListSeparator)))
		L.SetFuncs(mod, pathFuncs)
		L.Push(mod)
		return 1
	}
}

var pathFuncs = map[string]lua.LGFunction{
	"join":       pathJoin,
	"clean":      pathClean,
	"dir":        pathDir,
	"base":       pathBase,
	"ext":        pathExt,
	"abs":        pathAbs,
	"rel":        pathRel,
	"is_abs":     pathIsAbs,
	"split":      pathSplit,
	"to_slash":   pathToSlash,
	"from_slash": pathFromSlash,
	"match":      pathMatch,
}

func pathJoin(L *lua.LState) int {
	top := L.GetTop()
	parts := make([]string, 0, top)
	for i := 1; i <= top; i++ {
		parts = append(parts, L.CheckString(i))
	}
	L.Push(lua.LString(filepath.Join(parts...)))
	return 1
}

func pathClean(L *lua.LState) int {
	L.Push(lua.LString(filepath.Clean(L.CheckString(1))))
	return 1
}

func pathDir(L *lua.LState) int {
	L.Push(lua.LString(filepath.Dir(L.CheckString(1))))
	return 1
}

func pathBase(L *lua.LState) int {
	L.Push(lua.LString(filepath.Base(L.CheckString(1))))
	return 1
}

func pathExt(L *lua.LState) int {
	L.Push(lua.LString(filepath.Ext(L.CheckString(1))))
	return 1
}

func pathAbs(L *lua.LState) int {
	abs, err := filepath.Abs(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(abs))
	return 1
}

func pathRel(L *lua.LState) int {
	rel, err := filepath.Rel(L.CheckString(1), L.CheckString(2))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(rel))
	return 1
}

func pathIsAbs(L *lua.LState) int {
	L.Push(lua.LBool(filepath.IsAbs(L.CheckString(1))))
	return 1
}

func pathSplit(L *lua.LState) int {
	dir, file := filepath.Split(L.CheckString(1))
	L.Push(lua.LString(dir))
	L.Push(lua.LString(file))
	return 2
}

func pathToSlash(L *lua.LState) int {
	L.Push(lua.LString(filepath.ToSlash(L.CheckString(1))))
	return 1
}

func pathFromSlash(L *lua.LState) int {
	L.Push(lua.LString(filepath.FromSlash(L.CheckString(1))))
	return 1
}

func pathMatch(L *lua.LState) int {
	matched, err := filepath.Match(L.CheckString(1), L.CheckString(2))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LBool(matched))
	return 1
}
