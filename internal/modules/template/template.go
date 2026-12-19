package template

import (
	"bytes"
	"encoding/json"
	"fmt"
	htmltpl "html/template"
	"os"
	"strings"
	texttpl "text/template"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/modules/formats"
)

const templateMT = "luago.template"

type compiledTemplate struct {
	html bool
	text *texttpl.Template
	ht   *htmltpl.Template
}

func (ct *compiledTemplate) render(data any) (string, error) {
	var buf bytes.Buffer
	var err error
	if ct.html {
		err = ct.ht.Execute(&buf, data)
	} else {
		err = ct.text.Execute(&buf, data)
	}
	if err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Loader returns the Lua module loader for `require("template")`.
func Loader() lua.LGFunction {
	return func(L *lua.LState) int {
		registerTemplateMT(L)

		mod := L.NewTable()
		L.SetField(mod, "compile", L.NewFunction(tplCompile))
		L.SetField(mod, "render", L.NewFunction(tplRender))
		L.SetField(mod, "render_file", L.NewFunction(tplRenderFile))
		L.Push(mod)
		return 1
	}
}

func pushError(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func builtinFuncs() map[string]any {
	return map[string]any{
		"upper": strings.ToUpper,
		"lower": strings.ToLower,
		"trim":  strings.TrimSpace,
		"join": func(sep string, items any) string {
			switch v := items.(type) {
			case []any:
				parts := make([]string, len(v))
				for i, item := range v {
					parts[i] = fmt.Sprint(item)
				}
				return strings.Join(parts, sep)
			case []string:
				return strings.Join(v, sep)
			default:
				return fmt.Sprint(items)
			}
		},
		"replace":    strings.ReplaceAll,
		"contains":   strings.Contains,
		"has_prefix": strings.HasPrefix,
		"has_suffix": strings.HasSuffix,
		"default": func(def, val any) any {
			if val == nil {
				return def
			}
			if s, ok := val.(string); ok && s == "" {
				return def
			}
			return val
		},
		"json": func(v any) (string, error) {
			b, err := json.Marshal(v)
			if err != nil {
				return "", err
			}
			return string(b), nil
		},
	}
}

type tplOpts struct {
	html       bool
	missingKey string
	leftDelim  string
	rightDelim string
}

func readOpts(L *lua.LState, idx int) tplOpts {
	out := tplOpts{
		missingKey: "default",
	}
	if L.GetTop() < idx || L.Get(idx) == lua.LNil {
		return out
	}
	opts := L.CheckTable(idx)
	out.html = lua.LVAsBool(opts.RawGetString("html"))
	if mk := opts.RawGetString("missing_key"); mk != lua.LNil {
		out.missingKey = mk.String()
	}
	if dl, ok := opts.RawGetString("delims").(*lua.LTable); ok && dl.Len() >= 2 {
		out.leftDelim = dl.RawGetInt(1).String()
		out.rightDelim = dl.RawGetInt(2).String()
	}
	return out
}

func compileSource(name, src string, opts tplOpts) (*compiledTemplate, error) {
	funcs := builtinFuncs()
	if opts.html {
		t := htmltpl.New(name).Funcs(htmltpl.FuncMap(funcs))
		if opts.missingKey != "" {
			t = t.Option("missingkey=" + opts.missingKey)
		}
		if opts.leftDelim != "" && opts.rightDelim != "" {
			t = t.Delims(opts.leftDelim, opts.rightDelim)
		}
		parsed, err := t.Parse(src)
		if err != nil {
			return nil, err
		}
		return &compiledTemplate{html: true, ht: parsed}, nil
	}

	t := texttpl.New(name).Funcs(texttpl.FuncMap(funcs))
	if opts.missingKey != "" {
		t = t.Option("missingkey=" + opts.missingKey)
	}
	if opts.leftDelim != "" && opts.rightDelim != "" {
		t = t.Delims(opts.leftDelim, opts.rightDelim)
	}
	parsed, err := t.Parse(src)
	if err != nil {
		return nil, err
	}
	return &compiledTemplate{html: false, text: parsed}, nil
}

func registerTemplateMT(L *lua.LState) {
	mt := L.NewTypeMetatable(templateMT)
	methods := L.NewTable()
	L.SetField(methods, "render", L.NewFunction(func(L *lua.LState) int {
		ud := L.CheckUserData(1)
		ct, ok := ud.Value.(*compiledTemplate)
		if !ok {
			L.ArgError(1, "template expected")
		}
		var data any
		if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
			var err error
			data, err = formats.LuaToGo(L.Get(2))
			if err != nil {
				return pushError(L, err)
			}
		}
		out, err := ct.render(data)
		if err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LString(out))
		return 1
	}))
	L.SetField(mt, "__index", methods)
}

func tplCompile(L *lua.LState) int {
	src := L.CheckString(1)
	opts := readOpts(L, 2)
	ct, err := compileSource("template", src, opts)
	if err != nil {
		return pushError(L, err)
	}
	ud := L.NewUserData()
	ud.Value = ct
	L.SetMetatable(ud, L.GetTypeMetatable(templateMT))
	L.Push(ud)
	return 1
}

func tplRender(L *lua.LState) int {
	src := L.CheckString(1)
	var data any
	if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		var err error
		data, err = formats.LuaToGo(L.Get(2))
		if err != nil {
			return pushError(L, err)
		}
	}
	opts := readOpts(L, 3)
	ct, err := compileSource("template", src, opts)
	if err != nil {
		return pushError(L, err)
	}
	out, err := ct.render(data)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(out))
	return 1
}

func tplRenderFile(L *lua.LState) int {
	filePath := L.CheckString(1)
	var data any
	if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		var err error
		data, err = formats.LuaToGo(L.Get(2))
		if err != nil {
			return pushError(L, err)
		}
	}
	opts := readOpts(L, 3)
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return pushError(L, err)
	}
	ct, err := compileSource(filePath, string(raw), opts)
	if err != nil {
		return pushError(L, err)
	}
	out, err := ct.render(data)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(out))
	return 1
}
