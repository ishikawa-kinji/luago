//go:build windows

package window

import (
	"fmt"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	lua "github.com/yuin/gopher-lua"

	"luago/internal/eventloop"
)

const gpuWindowTypeName = "luago.gpu_window"

// GPUWindow implements the shared LuaGo window API backed by Ebitengine.
type GPUWindow struct {
	title      string
	width      int
	height     int
	resizable  bool
	vsync      bool
	fullscreen bool
	tps        int
	open       bool
	closing    bool
	running    bool

	L        *lua.LState
	loop     *eventloop.Loop
	gpuCv    *gpuCanvas
	gpuCvUD  *lua.LUserData
	onEvent  lua.LValue
	onUpdate lua.LValue
	onDraw   lua.LValue

	lastUpdate   time.Time
	lastDraw     time.Time
	lastDT       float64
	runErr       error
	prevMouseX   int
	prevMouseY   int
	prevGamepads map[ebiten.GamepadID]bool
	keysScratch  []ebiten.Key
	charsScratch []rune
	gpScratch    []ebiten.GamepadID
}

func newGPUWindow(L *lua.LState, loop *eventloop.Loop, opts *lua.LTable) *GPUWindow {
	registerGPUCanvasMT(L)
	registerGPUWindowMT(L)

	w := &GPUWindow{
		title:        "LuaGo",
		width:        800,
		height:       600,
		resizable:    true,
		vsync:        true,
		tps:          60,
		open:         true,
		L:            L,
		loop:         loop,
		prevGamepads: make(map[ebiten.GamepadID]bool),
	}

	if opts != nil {
		if v := opts.RawGetString("title"); v != lua.LNil {
			w.title = v.String()
		}
		if v := opts.RawGetString("width"); v != lua.LNil {
			w.width = int(lua.LVAsNumber(v))
		}
		if v := opts.RawGetString("height"); v != lua.LNil {
			w.height = int(lua.LVAsNumber(v))
		}
		if v := opts.RawGetString("resizable"); v != lua.LNil {
			w.resizable = lua.LVAsBool(v)
		}
		if v := opts.RawGetString("vsync"); v != lua.LNil {
			w.vsync = lua.LVAsBool(v)
		}
		if v := opts.RawGetString("fullscreen"); v != lua.LNil {
			w.fullscreen = lua.LVAsBool(v)
		}
		if v := opts.RawGetString("fps"); v != lua.LNil {
			if n := int(lua.LVAsNumber(v)); n > 0 {
				w.tps = n
			}
		}
	}
	if w.width < 1 {
		w.width = 1
	}
	if w.height < 1 {
		w.height = 1
	}

	w.gpuCv = newGPUCanvas(w.width, w.height)
	ud := L.NewUserData()
	ud.Value = w.gpuCv
	L.SetMetatable(ud, L.GetTypeMetatable(gpuCanvasTypeName))
	w.gpuCvUD = ud
	return w
}

func wrapGPUWindow(L *lua.LState, w *GPUWindow) *lua.LUserData {
	ud := L.NewUserData()
	ud.Value = w
	L.SetMetatable(ud, L.GetTypeMetatable(gpuWindowTypeName))
	return ud
}

func (g *GPUWindow) emitEvent(ev winEvent) error {
	if g.onEvent == nil || g.onEvent == lua.LNil {
		return nil
	}
	return g.L.CallByParam(lua.P{
		Fn:      g.onEvent,
		NRet:    0,
		Protect: true,
	}, eventToLua(g.L, ev))
}

func (g *GPUWindow) Update() error {
	if g.closing {
		g.open = false
		return ebiten.Termination
	}

	now := time.Now()
	dt := now.Sub(g.lastUpdate).Seconds()
	g.lastUpdate = now
	if dt < 0 {
		dt = 0
	} else if dt > 0.1 {
		dt = 0.1
	}
	g.lastDT = dt

	if ebiten.IsWindowBeingClosed() {
		_ = g.emitEvent(winEvent{kind: "close"})
		g.closing = true
		g.open = false
		return ebiten.Termination
	}

	// Keyboard events
	g.keysScratch = inpututil.AppendJustPressedKeys(g.keysScratch[:0])
	for _, k := range g.keysScratch {
		if err := g.emitEvent(winEvent{kind: "key_down", key: ebitenKeyToName(k), vk: int(k), repeat: false}); err != nil {
			g.runErr = err
			g.closing = true
			return ebiten.Termination
		}
	}
	g.keysScratch = inpututil.AppendJustReleasedKeys(g.keysScratch[:0])
	for _, k := range g.keysScratch {
		if err := g.emitEvent(winEvent{kind: "key_up", key: ebitenKeyToName(k), vk: int(k)}); err != nil {
			g.runErr = err
			g.closing = true
			return ebiten.Termination
		}
	}

	// Text input events
	g.charsScratch = ebiten.AppendInputChars(g.charsScratch[:0])
	for _, r := range g.charsScratch {
		if r >= 0x20 && r != 0x7F {
			if err := g.emitEvent(winEvent{kind: "text", text: string(r)}); err != nil {
				g.runErr = err
				g.closing = true
				return ebiten.Termination
			}
		}
	}

	// Mouse move & button & wheel events
	mx, my := ebiten.CursorPosition()
	if mx != g.prevMouseX || my != g.prevMouseY {
		g.prevMouseX, g.prevMouseY = mx, my
		if err := g.emitEvent(winEvent{kind: "mouse_move", x: mx, y: my}); err != nil {
			g.runErr = err
			g.closing = true
			return ebiten.Termination
		}
	}
	for _, mb := range []struct {
		btn  ebiten.MouseButton
		name string
	}{
		{ebiten.MouseButtonLeft, "left"},
		{ebiten.MouseButtonRight, "right"},
		{ebiten.MouseButtonMiddle, "middle"},
	} {
		if inpututil.IsMouseButtonJustPressed(mb.btn) {
			if err := g.emitEvent(winEvent{kind: "mouse_down", button: mb.name, x: mx, y: my}); err != nil {
				g.runErr = err
				g.closing = true
				return ebiten.Termination
			}
		}
		if inpututil.IsMouseButtonJustReleased(mb.btn) {
			if err := g.emitEvent(winEvent{kind: "mouse_up", button: mb.name, x: mx, y: my}); err != nil {
				g.runErr = err
				g.closing = true
				return ebiten.Termination
			}
		}
	}
	_, wy := ebiten.Wheel()
	if wy != 0 {
		if err := g.emitEvent(winEvent{kind: "mouse_wheel", delta: wy, x: mx, y: my}); err != nil {
			g.runErr = err
			g.closing = true
			return ebiten.Termination
		}
	}

	// Gamepad connect/disconnect events
	g.gpScratch = inpututil.AppendJustConnectedGamepadIDs(g.gpScratch[:0])
	for _, id := range g.gpScratch {
		g.prevGamepads[id] = true
		_ = g.emitEvent(winEvent{kind: "gamepad_connected", vk: int(id)})
	}
	for id := range g.prevGamepads {
		if inpututil.IsGamepadJustDisconnected(id) {
			delete(g.prevGamepads, id)
			_ = g.emitEvent(winEvent{kind: "gamepad_disconnected", vk: int(id)})
		}
	}

	// Tick cooperative async tasks & timers
	g.loop.Step()

	if g.closing {
		g.open = false
		return ebiten.Termination
	}

	if g.onUpdate != nil && g.onUpdate != lua.LNil {
		if err := g.L.CallByParam(lua.P{
			Fn:      g.onUpdate,
			NRet:    0,
			Protect: true,
		}, lua.LNumber(dt)); err != nil {
			g.runErr = err
			g.closing = true
			return ebiten.Termination
		}
	}

	if g.closing {
		g.open = false
		return ebiten.Termination
	}
	return nil
}

func (g *GPUWindow) Draw(screen *ebiten.Image) {
	if g.closing || g.onDraw == nil || g.onDraw == lua.LNil {
		return
	}
	now := time.Now()
	dt := now.Sub(g.lastDraw).Seconds()
	g.lastDraw = now
	if dt < 0 {
		dt = 0
	} else if dt > 0.1 {
		dt = 0.1
	}
	g.gpuCv.beginFrame(screen)
	if err := g.L.CallByParam(lua.P{
		Fn:      g.onDraw,
		NRet:    0,
		Protect: true,
	}, g.gpuCvUD, lua.LNumber(dt)); err != nil {
		g.runErr = err
		g.closing = true
	}
}

func (g *GPUWindow) Layout(outsideWidth, outsideHeight int) (int, int) {
	if g.resizable && outsideWidth > 0 && outsideHeight > 0 {
		if outsideWidth != g.width || outsideHeight != g.height {
			g.width = outsideWidth
			g.height = outsideHeight
			_ = g.emitEvent(winEvent{kind: "resize", width: outsideWidth, height: outsideHeight})
		}
		return outsideWidth, outsideHeight
	}
	return g.width, g.height
}

func (g *GPUWindow) run(callbacks *lua.LTable, opts *lua.LTable) error {
	g.onEvent = callbacks.RawGetString("on_event")
	g.onUpdate = callbacks.RawGetString("on_update")
	g.onDraw = callbacks.RawGetString("on_draw")

	if opts != nil {
		if v := opts.RawGetString("fps"); v != lua.LNil {
			if n := int(lua.LVAsNumber(v)); n > 0 {
				g.tps = n
			}
		}
	}

	ebiten.SetWindowSize(g.width, g.height)
	ebiten.SetWindowTitle(g.title)
	if g.resizable {
		ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	} else {
		ebiten.SetWindowResizingMode(ebiten.WindowResizingModeDisabled)
	}
	ebiten.SetVsyncEnabled(g.vsync)
	ebiten.SetFullscreen(g.fullscreen)
	ebiten.SetTPS(g.tps)
	ebiten.SetWindowClosingHandled(true)

	now := time.Now()
	g.lastUpdate = now
	g.lastDraw = now
	g.running = true
	defer func() {
		g.running = false
		g.open = false
		g.gpuCv.dispose()
	}()

	err := ebiten.RunGame(g)
	if g.runErr != nil {
		return g.runErr
	}
	if err != nil && err != ebiten.Termination {
		return err
	}
	return nil
}

func checkGPUWindow(L *lua.LState, idx int) *GPUWindow {
	ud := L.CheckUserData(idx)
	if w, ok := ud.Value.(*GPUWindow); ok {
		return w
	}
	L.ArgError(idx, "gpu_window expected")
	return nil
}

func registerGPUWindowMT(L *lua.LState) {
	if L.GetTypeMetatable(gpuWindowTypeName) != lua.LNil {
		return
	}
	mt := L.NewTypeMetatable(gpuWindowTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		w := checkGPUWindow(L, 1)
		state := "open"
		if !w.open {
			state = "closed"
		}
		L.Push(lua.LString(fmt.Sprintf("window (gpu, %q, %dx%d, %s)", w.title, w.width, w.height, state)))
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"backend": func(L *lua.LState) int {
			L.Push(lua.LString("gpu"))
			return 1
		},
		"is_open": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			L.Push(lua.LBool(w.open && !w.closing))
			return 1
		},
		"close": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			w.closing = true
			if !w.running {
				w.open = false
			}
			L.Push(lua.LTrue)
			return 1
		},
		"title": func(L *lua.LState) int {
			L.Push(lua.LString(checkGPUWindow(L, 1).title))
			return 1
		},
		"set_title": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			w.title = L.CheckString(2)
			if w.running {
				ebiten.SetWindowTitle(w.title)
			}
			return 0
		},
		"size": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			L.Push(lua.LNumber(w.width))
			L.Push(lua.LNumber(w.height))
			return 2
		},
		"width": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkGPUWindow(L, 1).width))
			return 1
		},
		"height": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkGPUWindow(L, 1).height))
			return 1
		},
		"set_size": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			nw, nh := L.CheckInt(2), L.CheckInt(3)
			if nw < 1 {
				nw = 1
			}
			if nh < 1 {
				nh = 1
			}
			w.width, w.height = nw, nh
			if w.running {
				ebiten.SetWindowSize(nw, nh)
			}
			return 0
		},
		"set_fullscreen": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			w.fullscreen = L.CheckBool(2)
			if w.running {
				ebiten.SetFullscreen(w.fullscreen)
			}
			return 0
		},
		"is_fullscreen": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			if w.running {
				L.Push(lua.LBool(ebiten.IsFullscreen()))
				return 1
			}
			L.Push(lua.LBool(w.fullscreen))
			return 1
		},
		"set_vsync": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			w.vsync = L.CheckBool(2)
			if w.running {
				ebiten.SetVsyncEnabled(w.vsync)
			}
			return 0
		},
		"is_vsync": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			if w.running {
				L.Push(lua.LBool(ebiten.IsVsyncEnabled()))
				return 1
			}
			L.Push(lua.LBool(w.vsync))
			return 1
		},
		"fps": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			if !w.running {
				L.Push(lua.LNumber(0))
				return 1
			}
			L.Push(lua.LNumber(ebiten.ActualFPS()))
			return 1
		},
		"tps": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			if !w.running {
				L.Push(lua.LNumber(w.tps))
				return 1
			}
			L.Push(lua.LNumber(ebiten.ActualTPS()))
			return 1
		},
		"is_key_down": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			if !w.running {
				L.Push(lua.LFalse)
				return 1
			}
			k, ok := nameToEbitenKey(L.CheckString(2))
			if !ok {
				L.Push(lua.LFalse)
				return 1
			}
			L.Push(lua.LBool(ebiten.IsKeyPressed(k)))
			return 1
		},
		"is_key_just_pressed": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			if !w.running {
				L.Push(lua.LFalse)
				return 1
			}
			k, ok := nameToEbitenKey(L.CheckString(2))
			if !ok {
				L.Push(lua.LFalse)
				return 1
			}
			L.Push(lua.LBool(inpututil.IsKeyJustPressed(k)))
			return 1
		},
		"mouse_pos": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			if !w.running {
				L.Push(lua.LNumber(0))
				L.Push(lua.LNumber(0))
				return 2
			}
			x, y := ebiten.CursorPosition()
			L.Push(lua.LNumber(x))
			L.Push(lua.LNumber(y))
			return 2
		},
		"is_mouse_down": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			if !w.running {
				L.Push(lua.LFalse)
				return 1
			}
			switch strings.ToLower(L.CheckString(2)) {
			case "left":
				L.Push(lua.LBool(ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)))
			case "right":
				L.Push(lua.LBool(ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight)))
			case "middle":
				L.Push(lua.LBool(ebiten.IsMouseButtonPressed(ebiten.MouseButtonMiddle)))
			default:
				L.Push(lua.LFalse)
			}
			return 1
		},
		"gamepads": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			tbl := L.NewTable()
			if !w.running {
				L.Push(tbl)
				return 1
			}
			ids := ebiten.AppendGamepadIDs(nil)
			for i, id := range ids {
				tbl.RawSetInt(i+1, lua.LNumber(id))
			}
			L.Push(tbl)
			return 1
		},
		"gamepad_name": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			if !w.running {
				L.Push(lua.LString(""))
				return 1
			}
			L.Push(lua.LString(ebiten.GamepadName(ebiten.GamepadID(L.CheckInt(2)))))
			return 1
		},
		"gamepad_axis": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			if !w.running {
				L.Push(lua.LNumber(0))
				return 1
			}
			id := ebiten.GamepadID(L.CheckInt(2))
			axis := L.CheckInt(3)
			L.Push(lua.LNumber(ebiten.GamepadAxisValue(id, axis)))
			return 1
		},
		"gamepad_button": func(L *lua.LState) int {
			w := checkGPUWindow(L, 1)
			if !w.running {
				L.Push(lua.LFalse)
				return 1
			}
			id := ebiten.GamepadID(L.CheckInt(2))
			btn := ebiten.GamepadButton(L.CheckInt(3))
			L.Push(lua.LBool(ebiten.IsGamepadButtonPressed(id, btn)))
			return 1
		},
	})
	mt.RawSetString("__index", index)
}

var ebitenKeyNames = map[ebiten.Key]string{
	ebiten.KeyA: "a", ebiten.KeyB: "b", ebiten.KeyC: "c", ebiten.KeyD: "d", ebiten.KeyE: "e",
	ebiten.KeyF: "f", ebiten.KeyG: "g", ebiten.KeyH: "h", ebiten.KeyI: "i", ebiten.KeyJ: "j",
	ebiten.KeyK: "k", ebiten.KeyL: "l", ebiten.KeyM: "m", ebiten.KeyN: "n", ebiten.KeyO: "o",
	ebiten.KeyP: "p", ebiten.KeyQ: "q", ebiten.KeyR: "r", ebiten.KeyS: "s", ebiten.KeyT: "t",
	ebiten.KeyU: "u", ebiten.KeyV: "v", ebiten.KeyW: "w", ebiten.KeyX: "x", ebiten.KeyY: "y",
	ebiten.KeyZ:          "z",
	ebiten.Key0:          "0",
	ebiten.Key1:          "1",
	ebiten.Key2:          "2",
	ebiten.Key3:          "3",
	ebiten.Key4:          "4",
	ebiten.Key5:          "5",
	ebiten.Key6:          "6",
	ebiten.Key7:          "7",
	ebiten.Key8:          "8",
	ebiten.Key9:          "9",
	ebiten.KeyF1:         "f1",
	ebiten.KeyF2:         "f2",
	ebiten.KeyF3:         "f3",
	ebiten.KeyF4:         "f4",
	ebiten.KeyF5:         "f5",
	ebiten.KeyF6:         "f6",
	ebiten.KeyF7:         "f7",
	ebiten.KeyF8:         "f8",
	ebiten.KeyF9:         "f9",
	ebiten.KeyF10:        "f10",
	ebiten.KeyF11:        "f11",
	ebiten.KeyF12:        "f12",
	ebiten.KeyBackspace:  "backspace",
	ebiten.KeyTab:        "tab",
	ebiten.KeyEnter:      "enter",
	ebiten.KeyShift:      "shift",
	ebiten.KeyShiftLeft:  "shift",
	ebiten.KeyShiftRight: "shift",
	ebiten.KeyControl:    "ctrl",
	ebiten.KeyControlLeft:  "ctrl",
	ebiten.KeyControlRight: "ctrl",
	ebiten.KeyAlt:        "alt",
	ebiten.KeyAltLeft:    "alt",
	ebiten.KeyAltRight:   "alt",
	ebiten.KeyEscape:     "escape",
	ebiten.KeySpace:      "space",
	ebiten.KeyPageUp:     "page_up",
	ebiten.KeyPageDown:   "page_down",
	ebiten.KeyEnd:        "end",
	ebiten.KeyHome:       "home",
	ebiten.KeyArrowLeft:  "left",
	ebiten.KeyArrowUp:    "up",
	ebiten.KeyArrowRight: "right",
	ebiten.KeyArrowDown:  "down",
	ebiten.KeyInsert:     "insert",
	ebiten.KeyDelete:     "delete",
}

var nameToKey = func() map[string]ebiten.Key {
	m := make(map[string]ebiten.Key, len(ebitenKeyNames))
	for k, name := range ebitenKeyNames {
		if _, exists := m[name]; !exists {
			m[name] = k
		}
	}
	return m
}()

func ebitenKeyToName(k ebiten.Key) string {
	if name, ok := ebitenKeyNames[k]; ok {
		return name
	}
	return strings.ToLower(k.String())
}

func nameToEbitenKey(name string) (ebiten.Key, bool) {
	k, ok := nameToKey[strings.ToLower(name)]
	return k, ok
}
