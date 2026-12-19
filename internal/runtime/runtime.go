package runtime

import (
	"errors"
	"path/filepath"
	goruntime "runtime"
	"strings"

	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/parse"

	"luago/internal/eventloop"
	archivemod "luago/internal/modules/archive"
	asyncmod "luago/internal/modules/async"
	audiomod "luago/internal/modules/audio"
	bufmod "luago/internal/modules/buffer"
	canvasmod "luago/internal/modules/canvas"
	climod "luago/internal/modules/cli"
	clipmod "luago/internal/modules/clipboard"
	cryptomod "luago/internal/modules/crypto"
	encmod "luago/internal/modules/encoding"
	formatsmod "luago/internal/modules/formats"
	fsmod "luago/internal/modules/fs"
	httpmod "luago/internal/modules/http"
	logmod "luago/internal/modules/log"
	netmod "luago/internal/modules/net"
	procmod "luago/internal/modules/process"
	regexmod "luago/internal/modules/regex"
	regmod "luago/internal/modules/registry"
	scopemod "luago/internal/modules/scope"
	sqlitemod "luago/internal/modules/sqlite"
	tplmod "luago/internal/modules/template"
	timemod "luago/internal/modules/time"
	uimod "luago/internal/modules/ui"
	uuidmod "luago/internal/modules/uuid"
	winmod "luago/internal/modules/window"
	xlsxmod "luago/internal/modules/xlsx"
	"luago/internal/stdlib"
)

// Version is the current LuaGo runtime version.
// Overridden at release build time via -ldflags "-X luago/internal/runtime.Version=...".
var Version = "0.1.0-dev"

// AssetProvider exposes embedded bundle files to the Lua runtime.
type AssetProvider interface {
	ReadAsset(name string) ([]byte, error)
	ListAssets() []string
}

// Options configures a new LuaGo runtime instance.
type Options struct {
	PackagePaths []string
	Assets       AssetProvider
}

// Runtime wraps a gopher-lua LState and manages built-in LuaGo modules.
type Runtime struct {
	L       *lua.LState
	loop    *eventloop.Loop
	timeMgr *timemod.Manager
	audio   *audiomod.Engine
	assets  AssetProvider
	modules map[string]lua.LGFunction
}

// New creates and initializes a new LuaGo runtime with standard Lua libs
// and registered LuaGo built-in modules.
func New(opts Options) *Runtime {
	L := lua.NewState(lua.Options{SkipOpenLibs: false})
	stdlib.Open(L)
	loop := eventloop.New(L)
	timeMgr := timemod.NewManager()
	audioEng := audiomod.NewEngine()
	r := &Runtime{
		L:       L,
		loop:    loop,
		timeMgr: timeMgr,
		audio:   audioEng,
		assets:  opts.Assets,
		modules: make(map[string]lua.LGFunction),
	}

	if len(opts.PackagePaths) > 0 {
		r.appendPackagePaths(opts.PackagePaths)
	}

	r.registerBuiltins()
	return r
}

// Loop returns the event loop bound to this runtime.
func (r *Runtime) Loop() *eventloop.Loop {
	return r.loop
}

// Close releases resources held by the underlying event loop and Lua state.
func (r *Runtime) Close() {
	if r == nil {
		return
	}
	if r.audio != nil {
		r.audio.Close()
		r.audio = nil
	}
	if r.timeMgr != nil {
		r.timeMgr.Close()
		r.timeMgr = nil
	}
	if r.loop != nil {
		r.loop.Close()
		r.loop = nil
	}
	if r.L != nil {
		r.L.Close()
		r.L = nil
	}
}

// RegisterModule registers a Go-backed Lua module for loading via require(name).
func (r *Runtime) RegisterModule(name string, loader lua.LGFunction) {
	r.modules[name] = loader
	r.L.PreloadModule(name, loader)
}

// SetArgs populates the global Lua `arg` table following standard Lua conventions.
func (r *Runtime) SetArgs(exeName, scriptName string, args []string) {
	tbl := r.L.NewTable()
	if exeName != "" {
		tbl.RawSetInt(-1, lua.LString(exeName))
	}
	if scriptName != "" {
		tbl.RawSetInt(0, lua.LString(scriptName))
	}
	for i, a := range args {
		tbl.RawSetInt(i+1, lua.LString(a))
	}
	r.L.SetGlobal("arg", tbl)
}

// DoFile loads and executes a Lua source file.
func (r *Runtime) DoFile(path string) error {
	return r.L.DoFile(path)
}

// DoString loads and executes a Lua code string.
func (r *Runtime) DoString(code string) error {
	return r.L.DoString(code)
}

// DoNamedString loads and executes a Lua code string with an explicit chunk name
// (e.g. "@main.lua") for accurate stack traces and error messages.
func (r *Runtime) DoNamedString(code, name string) error {
	fn, err := r.L.Load(strings.NewReader(code), name)
	if err != nil {
		return err
	}
	r.L.Push(fn)
	return r.L.PCall(0, lua.MultRet, nil)
}

// InsertPackageLoader inserts a Lua module loader into package.loaders at the
// given 1-based position (clamped to [1, #package.loaders+1]).
func (r *Runtime) InsertPackageLoader(pos int, loader lua.LGFunction) {
	pkg, ok := r.L.GetGlobal("package").(*lua.LTable)
	if !ok {
		return
	}
	loadersTbl, ok := pkg.RawGetString("loaders").(*lua.LTable)
	if !ok {
		return
	}
	n := loadersTbl.Len()
	if pos < 1 {
		pos = 1
	} else if pos > n+1 {
		pos = n + 1
	}
	for i := n; i >= pos; i-- {
		loadersTbl.RawSetInt(i+1, loadersTbl.RawGetInt(i))
	}
	loadersTbl.RawSetInt(pos, r.L.NewFunction(loader))
}

// EvalREPL evaluates a snippet for the interactive REPL.
// It tries compiling the snippet as an expression ("return " + code) first,
// then falls back to executing it as a statement chunk.
// If the chunk appears incomplete (waiting for more lines), incomplete is true.
func (r *Runtime) EvalREPL(code string) (results []string, incomplete bool, err error) {
	top := r.L.GetTop()
	defer r.L.SetTop(top)

	fn, compileErr := r.L.LoadString("return " + code)
	if compileErr != nil {
		fn, compileErr = r.L.LoadString(code)
		if compileErr != nil {
			if isIncompleteInput(compileErr) {
				return nil, true, nil
			}
			return nil, false, compileErr
		}
	}

	r.L.Push(fn)
	if callErr := r.L.PCall(0, lua.MultRet, nil); callErr != nil {
		return nil, false, callErr
	}

	newTop := r.L.GetTop()
	count := newTop - top
	if count <= 0 {
		return nil, false, nil
	}

	results = make([]string, 0, count)
	for i := top + 1; i <= newTop; i++ {
		results = append(results, r.valueToString(r.L.Get(i)))
	}
	return results, false, nil
}

func (r *Runtime) registerBuiltins() {
	r.RegisterModule("luago", r.luagoLoader)
	scopeMod := scopemod.Open(r.L, r.loop)
	r.RegisterModule("scope", func(L *lua.LState) int {
		L.Push(scopeMod)
		return 1
	})
	r.RegisterModule("async", asyncmod.Loader(r.loop))
	r.RegisterModule("path", fsmod.PathLoader())
	r.RegisterModule("fs", fsmod.Loader(r.loop))
	r.RegisterModule("registry", regmod.Loader())
	r.RegisterModule("process", procmod.Loader(r.loop))
	r.RegisterModule("buffer", bufmod.Loader())
	r.RegisterModule("json", encmod.JSONLoader())
	r.RegisterModule("base64", encmod.Base64Loader())
	r.RegisterModule("csv", formatsmod.CSVLoader())
	r.RegisterModule("xml", formatsmod.XMLLoader())
	r.RegisterModule("ini", formatsmod.INILoader())
	r.RegisterModule("yaml", formatsmod.YAMLLoader())
	r.RegisterModule("toml", formatsmod.TOMLLoader())
	r.RegisterModule("compress", archivemod.CompressLoader())
	r.RegisterModule("archive", archivemod.ArchiveLoader())
	r.RegisterModule("crypto", cryptomod.Loader())
	r.RegisterModule("net", netmod.Loader(r.loop))
	r.RegisterModule("http", httpmod.Loader(r.loop))
	r.RegisterModule("regex", regexmod.Loader())
	r.RegisterModule("template", tplmod.Loader())
	r.RegisterModule("cli", climod.Loader())
	r.RegisterModule("log", logmod.Loader())
	r.RegisterModule("uuid", uuidmod.Loader())
	r.RegisterModule("sqlite", sqlitemod.Loader(r.loop))
	r.RegisterModule("clipboard", clipmod.Loader())
	r.RegisterModule("xlsx", xlsxmod.Loader())
	r.RegisterModule("audio", audiomod.Loader(r.audio))
	r.RegisterModule("time", timemod.Loader(r.loop, r.timeMgr))
	r.RegisterModule("canvas", canvasmod.Loader())
	r.RegisterModule("window", winmod.Loader(r.loop, r.timeMgr))
	r.RegisterModule("ui", uimod.Loader(r.loop, r.timeMgr))
}

func (r *Runtime) appendPackagePaths(paths []string) {
	pkg := r.L.GetGlobal("package")
	pkgTbl, ok := pkg.(*lua.LTable)
	if !ok {
		return
	}

	current := lua.LVAsString(pkgTbl.RawGetString("path"))
	parts := make([]string, 0, len(paths)+1)
	if current != "" {
		parts = append(parts, current)
	}
	for _, p := range paths {
		if p != "" {
			parts = append(parts, filepath.ToSlash(p))
		}
	}
	pkgTbl.RawSetString("path", lua.LString(strings.Join(parts, ";")))
}

func (r *Runtime) valueToString(v lua.LValue) string {
	tostring := r.L.GetGlobal("tostring")
	if tostring != lua.LNil {
		if err := r.L.CallByParam(lua.P{
			Fn:      tostring,
			NRet:    1,
			Protect: true,
		}, v); err == nil {
			s := r.L.Get(-1).String()
			r.L.Pop(1)
			return s
		}
	}
	return v.String()
}

func (r *Runtime) luagoLoader(L *lua.LState) int {
	mod := L.NewTable()
	L.SetField(mod, "version", lua.LString(Version))
	L.SetField(mod, "os", lua.LString(goruntime.GOOS))
	L.SetField(mod, "arch", lua.LString(goruntime.GOARCH))
	L.SetField(mod, "go_version", lua.LString(goruntime.Version()))
	L.SetField(mod, "bundled", lua.LBool(r.assets != nil))
	L.SetField(mod, "read_asset", L.NewFunction(func(L *lua.LState) int {
		name := L.CheckString(1)
		if r.assets == nil {
			L.Push(lua.LNil)
			L.Push(lua.LString("not running from a bundled executable"))
			return 2
		}
		data, err := r.assets.ReadAsset(name)
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(lua.LString(string(data)))
		return 1
	}))
	L.SetField(mod, "list_assets", L.NewFunction(func(L *lua.LState) int {
		tbl := L.NewTable()
		if r.assets != nil {
			for i, name := range r.assets.ListAssets() {
				tbl.RawSetInt(i+1, lua.LString(name))
			}
		}
		L.Push(tbl)
		return 1
	}))
	L.Push(mod)
	return 1
}

func isIncompleteInput(err error) bool {
	if err == nil {
		return false
	}
	var parseErr *parse.Error
	if errors.As(err, &parseErr) {
		if parseErr.Pos.Line == parse.EOF || strings.Contains(parseErr.Message, "<eof>") {
			return true
		}
		if parseErr.Token == "<eof>" || parseErr.Token == "EOF" {
			return true
		}
	}
	msg := err.Error()
	return strings.Contains(msg, "<eof>") ||
		strings.Contains(msg, "unexpected EOF") ||
		strings.Contains(msg, "at EOF")
}
