package regex

import (
	"regexp"

	lua "github.com/yuin/gopher-lua"
)

const patternMT = "luago.regex.pattern"

// Loader returns the Lua module loader for `require("regex")` (RE2 / Go regexp).
func Loader() lua.LGFunction {
	return func(L *lua.LState) int {
		registerPatternMT(L)

		mod := L.NewTable()
		L.SetField(mod, "compile", L.NewFunction(regexCompile))
		L.SetField(mod, "match", L.NewFunction(regexMatchDirect))
		L.SetField(mod, "find", L.NewFunction(regexFindDirect))
		L.SetField(mod, "find_all", L.NewFunction(regexFindAllDirect))
		L.SetField(mod, "captures", L.NewFunction(regexCapturesDirect))
		L.SetField(mod, "captures_all", L.NewFunction(regexCapturesAllDirect))
		L.SetField(mod, "replace", L.NewFunction(regexReplaceDirect))
		L.SetField(mod, "replace_literal", L.NewFunction(regexReplaceLiteralDirect))
		L.SetField(mod, "split", L.NewFunction(regexSplitDirect))
		L.SetField(mod, "quote_meta", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LString(regexp.QuoteMeta(L.CheckString(1))))
			return 1
		}))

		L.Push(mod)
		return 1
	}
}

func pushError(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func checkPattern(L *lua.LState) *regexp.Regexp {
	ud := L.CheckUserData(1)
	re, ok := ud.Value.(*regexp.Regexp)
	if !ok {
		L.ArgError(1, "regex pattern expected")
	}
	return re
}

func doFind(L *lua.LState, re *regexp.Regexp, s string) int {
	loc := re.FindStringIndex(s)
	if loc == nil {
		L.Push(lua.LNil)
		return 1
	}
	L.Push(lua.LString(s[loc[0]:loc[1]]))
	L.Push(lua.LNumber(loc[0] + 1)) // 1-based inclusive
	L.Push(lua.LNumber(loc[1]))     // 1-based inclusive
	return 3
}

func doFindAll(L *lua.LState, re *regexp.Regexp, s string, n int) int {
	matches := re.FindAllString(s, n)
	tbl := L.CreateTable(len(matches), 0)
	for i, m := range matches {
		tbl.RawSetInt(i+1, lua.LString(m))
	}
	L.Push(tbl)
	return 1
}

func buildCaptureTable(L *lua.LState, re *regexp.Regexp, subs []string, names []string) *lua.LTable {
	tbl := L.CreateTable(len(subs), len(names))
	for i, sub := range subs {
		tbl.RawSetInt(i+1, lua.LString(sub))
	}
	for i, name := range names {
		if name != "" && i < len(subs) {
			tbl.RawSetString(name, lua.LString(subs[i]))
		}
	}
	return tbl
}

func doCaptures(L *lua.LState, re *regexp.Regexp, s string) int {
	subs := re.FindStringSubmatch(s)
	if subs == nil {
		L.Push(lua.LNil)
		return 1
	}
	L.Push(buildCaptureTable(L, re, subs, re.SubexpNames()))
	return 1
}

func doCapturesAll(L *lua.LState, re *regexp.Regexp, s string, n int) int {
	all := re.FindAllStringSubmatch(s, n)
	names := re.SubexpNames()
	tbl := L.CreateTable(len(all), 0)
	for i, subs := range all {
		tbl.RawSetInt(i+1, buildCaptureTable(L, re, subs, names))
	}
	L.Push(tbl)
	return 1
}

func doReplace(L *lua.LState, re *regexp.Regexp, s string, repl lua.LValue) int {
	if fn, ok := repl.(*lua.LFunction); ok {
		var cbErr error
		out := re.ReplaceAllStringFunc(s, func(match string) string {
			if cbErr != nil {
				return match
			}
			subs := re.FindStringSubmatch(match)
			args := make([]lua.LValue, len(subs))
			for i, sub := range subs {
				args[i] = lua.LString(sub)
			}
			if err := L.CallByParam(lua.P{
				Fn:      fn,
				NRet:    1,
				Protect: true,
			}, args...); err != nil {
				cbErr = err
				return match
			}
			ret := L.Get(-1)
			L.Pop(1)
			if ret == lua.LNil {
				return match
			}
			return ret.String()
		})
		if cbErr != nil {
			return pushError(L, cbErr)
		}
		L.Push(lua.LString(out))
		return 1
	}
	L.Push(lua.LString(re.ReplaceAllString(s, repl.String())))
	return 1
}

func doSplit(L *lua.LState, re *regexp.Regexp, s string, n int) int {
	parts := re.Split(s, n)
	tbl := L.CreateTable(len(parts), 0)
	for i, part := range parts {
		tbl.RawSetInt(i+1, lua.LString(part))
	}
	L.Push(tbl)
	return 1
}

func registerPatternMT(L *lua.LState) {
	mt := L.NewTypeMetatable(patternMT)
	methods := L.NewTable()
	L.SetField(methods, "pattern", L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LString(checkPattern(L).String()))
		return 1
	}))
	L.SetField(methods, "match", L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LBool(checkPattern(L).MatchString(L.CheckString(2))))
		return 1
	}))
	L.SetField(methods, "find", L.NewFunction(func(L *lua.LState) int {
		return doFind(L, checkPattern(L), L.CheckString(2))
	}))
	L.SetField(methods, "find_all", L.NewFunction(func(L *lua.LState) int {
		return doFindAll(L, checkPattern(L), L.CheckString(2), L.OptInt(3, -1))
	}))
	L.SetField(methods, "captures", L.NewFunction(func(L *lua.LState) int {
		return doCaptures(L, checkPattern(L), L.CheckString(2))
	}))
	L.SetField(methods, "captures_all", L.NewFunction(func(L *lua.LState) int {
		return doCapturesAll(L, checkPattern(L), L.CheckString(2), L.OptInt(3, -1))
	}))
	L.SetField(methods, "replace", L.NewFunction(func(L *lua.LState) int {
		return doReplace(L, checkPattern(L), L.CheckString(2), L.CheckAny(3))
	}))
	L.SetField(methods, "replace_literal", L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LString(checkPattern(L).ReplaceAllLiteralString(L.CheckString(2), L.CheckString(3))))
		return 1
	}))
	L.SetField(methods, "split", L.NewFunction(func(L *lua.LState) int {
		return doSplit(L, checkPattern(L), L.CheckString(2), L.OptInt(3, -1))
	}))
	L.SetField(mt, "__index", methods)
	L.SetField(mt, "__tostring", L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LString("regex(" + checkPattern(L).String() + ")"))
		return 1
	}))
}

func regexCompile(L *lua.LState) int {
	re, err := regexp.Compile(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	ud := L.NewUserData()
	ud.Value = re
	L.SetMetatable(ud, L.GetTypeMetatable(patternMT))
	L.Push(ud)
	return 1
}

func compileArg1(L *lua.LState) (*regexp.Regexp, error) {
	return regexp.Compile(L.CheckString(1))
}

func regexMatchDirect(L *lua.LState) int {
	re, err := compileArg1(L)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LBool(re.MatchString(L.CheckString(2))))
	return 1
}

func regexFindDirect(L *lua.LState) int {
	re, err := compileArg1(L)
	if err != nil {
		return pushError(L, err)
	}
	return doFind(L, re, L.CheckString(2))
}

func regexFindAllDirect(L *lua.LState) int {
	re, err := compileArg1(L)
	if err != nil {
		return pushError(L, err)
	}
	return doFindAll(L, re, L.CheckString(2), L.OptInt(3, -1))
}

func regexCapturesDirect(L *lua.LState) int {
	re, err := compileArg1(L)
	if err != nil {
		return pushError(L, err)
	}
	return doCaptures(L, re, L.CheckString(2))
}

func regexCapturesAllDirect(L *lua.LState) int {
	re, err := compileArg1(L)
	if err != nil {
		return pushError(L, err)
	}
	return doCapturesAll(L, re, L.CheckString(2), L.OptInt(3, -1))
}

func regexReplaceDirect(L *lua.LState) int {
	re, err := compileArg1(L)
	if err != nil {
		return pushError(L, err)
	}
	return doReplace(L, re, L.CheckString(2), L.CheckAny(3))
}

func regexReplaceLiteralDirect(L *lua.LState) int {
	re, err := compileArg1(L)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(re.ReplaceAllLiteralString(L.CheckString(2), L.CheckString(3))))
	return 1
}

func regexSplitDirect(L *lua.LState) int {
	re, err := compileArg1(L)
	if err != nil {
		return pushError(L, err)
	}
	return doSplit(L, re, L.CheckString(2), L.OptInt(3, -1))
}
