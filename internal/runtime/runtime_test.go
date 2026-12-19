package runtime

import (
	"fmt"
	"reflect"
	goruntime "runtime"
	"strings"
	"testing"

	lua "github.com/yuin/gopher-lua"
)

func TestNewAndDoString(t *testing.T) {
	rt := New(Options{})
	defer rt.Close()

	if err := rt.DoString(`result = 6 * 7`); err != nil {
		t.Fatalf("DoString failed: %v", err)
	}

	got := rt.L.GetGlobal("result")
	if got != lua.LNumber(42) {
		t.Fatalf("expected 42, got %v", got)
	}
}

func TestLuagoModule(t *testing.T) {
	rt := New(Options{})
	defer rt.Close()

	err := rt.DoString(`
		local lg = require("luago")
		assert(lg.version == "` + Version + `", "unexpected version: " .. tostring(lg.version))
		assert(lg.os == "` + goruntime.GOOS + `", "unexpected os: " .. tostring(lg.os))
		assert(lg.arch == "` + goruntime.GOARCH + `", "unexpected arch: " .. tostring(lg.arch))
		assert(lg.go_version == "` + goruntime.Version() + `", "unexpected go_version: " .. tostring(lg.go_version))
		assert(lg.bundled == false, "expected bundled == false")
		local data, err = lg.read_asset("x")
		assert(data == nil and type(err) == "string", "expected read_asset to fail outside bundle")
		local list = lg.list_assets()
		assert(type(list) == "table" and #list == 0, "expected empty list_assets outside bundle")
	`)
	if err != nil {
		t.Fatalf("luago module check failed: %v", err)
	}
}

type memAssets struct {
	files map[string][]byte
	names []string
}

func (m *memAssets) ReadAsset(name string) ([]byte, error) {
	data, ok := m.files[name]
	if !ok {
		return nil, fmt.Errorf("asset not found: %s", name)
	}
	return data, nil
}

func (m *memAssets) ListAssets() []string {
	out := make([]string, len(m.names))
	copy(out, m.names)
	return out
}

func TestAssetsAndLuagoBundled(t *testing.T) {
	assets := &memAssets{
		files: map[string][]byte{
			"main.lua":       []byte("-- entry"),
			"assets/msg.txt": []byte("hallo bundle"),
		},
		names: []string{"assets/msg.txt", "main.lua"},
	}

	rt := New(Options{Assets: assets})
	defer rt.Close()

	err := rt.DoString(`
		local lg = require("luago")
		assert(lg.bundled == true, "expected bundled == true")
		local msg, err = lg.read_asset("assets/msg.txt")
		assert(err == nil and msg == "hallo bundle", "unexpected asset: " .. tostring(msg) .. " / " .. tostring(err))
		local missing, merr = lg.read_asset("missing.txt")
		assert(missing == nil and type(merr) == "string", "expected missing asset error")
		local list = lg.list_assets()
		assert(#list == 2 and list[1] == "assets/msg.txt" and list[2] == "main.lua", "unexpected asset list")
	`)
	if err != nil {
		t.Fatalf("bundled luago check failed: %v", err)
	}
}

func TestInsertPackageLoaderAndDoNamedString(t *testing.T) {
	rt := New(Options{})
	defer rt.Close()

	rt.InsertPackageLoader(2, func(L *lua.LState) int {
		name := L.CheckString(1)
		if name == "embedded.mod" {
			fn, err := L.Load(strings.NewReader(`return { value = 99 }`), "@embedded/mod.lua")
			if err != nil {
				L.RaiseError("%s", err.Error())
				return 0
			}
			L.Push(fn)
			return 1
		}
		if name == "luago" {
			L.RaiseError("preload module should take priority over loader at pos 2")
			return 0
		}
		L.Push(lua.LString("\n\tno embedded module '" + name + "'"))
		return 1
	})

	err := rt.DoNamedString(`
		local lg = require("luago")
		assert(lg.version == "`+Version+`")
		local m = require("embedded.mod")
		assert(m.value == 99)
	`, "@virtual_ok.lua")
	if err != nil {
		t.Fatalf("InsertPackageLoader/DoNamedString failed: %v", err)
	}

	err = rt.DoNamedString(`error("boom")`, "@virtual.lua")
	if err == nil {
		t.Fatal("expected error from DoNamedString")
	}
	if !strings.Contains(err.Error(), "virtual.lua") {
		t.Fatalf("expected chunk name virtual.lua in error, got: %v", err)
	}
}

func TestRegisterModule(t *testing.T) {
	rt := New(Options{})
	defer rt.Close()

	rt.RegisterModule("custom", func(L *lua.LState) int {
		tbl := L.NewTable()
		L.SetField(tbl, "greet", L.NewFunction(func(L *lua.LState) int {
			name := L.CheckString(1)
			L.Push(lua.LString("hello " + name))
			return 1
		}))
		L.Push(tbl)
		return 1
	})

	err := rt.DoString(`
		local custom = require("custom")
		assert(custom.greet("luago") == "hello luago")
	`)
	if err != nil {
		t.Fatalf("custom module failed: %v", err)
	}
}

func TestSetArgs(t *testing.T) {
	rt := New(Options{})
	defer rt.Close()

	rt.SetArgs("luago.exe", "script.lua", []string{"alpha", "beta"})

	err := rt.DoString(`
		assert(arg[-1] == "luago.exe", "bad arg[-1]")
		assert(arg[0] == "script.lua", "bad arg[0]")
		assert(arg[1] == "alpha", "bad arg[1]")
		assert(arg[2] == "beta", "bad arg[2]")
		assert(#arg == 2, "bad #arg")
	`)
	if err != nil {
		t.Fatalf("arg table check failed: %v", err)
	}
}

func TestEvalREPL(t *testing.T) {
	rt := New(Options{})
	defer rt.Close()

	tests := []struct {
		name           string
		input          string
		wantResults    []string
		wantIncomplete bool
		wantErr        bool
	}{
		{
			name:        "single expression",
			input:       "1 + 2",
			wantResults: []string{"3"},
		},
		{
			name:        "multiple returns",
			input:       `1, "hi", true`,
			wantResults: []string{"1", "hi", "true"},
		},
		{
			name:        "statement assignment",
			input:       "x = 40",
			wantResults: nil,
		},
		{
			name:        "follow-up expression uses state",
			input:       "x + 2",
			wantResults: []string{"42"},
		},
		{
			name:           "incomplete function",
			input:          "function f(a)",
			wantIncomplete: true,
		},
		{
			name:    "syntax error",
			input:   "if then end",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			topBefore := rt.L.GetTop()
			got, incomplete, err := rt.EvalREPL(tc.input)
			topAfter := rt.L.GetTop()

			if topAfter != topBefore {
				t.Fatalf("stack leak: top before=%d after=%d", topBefore, topAfter)
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tc.wantErr)
			}
			if incomplete != tc.wantIncomplete {
				t.Fatalf("incomplete = %v, want %v (err=%v)", incomplete, tc.wantIncomplete, err)
			}
			if !reflect.DeepEqual(got, tc.wantResults) {
				t.Fatalf("results = %#v, want %#v", got, tc.wantResults)
			}
		})
	}
}
