//go:build windows

package window

import (
	"fmt"
	goruntime "runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	lua "github.com/yuin/gopher-lua"
	"golang.org/x/sys/windows"

	"luago/internal/eventloop"
	"luago/internal/modules/canvas"
	luatime "luago/internal/modules/time"
)

const windowTypeName = "luago.window"
const windowClassName = "LuaGoWin32WindowClass"

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procGetModuleHandleW  = kernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW  = user32.NewProc("RegisterClassExW")
	procCreateWindowExW   = user32.NewProc("CreateWindowExW")
	procDestroyWindow     = user32.NewProc("DestroyWindow")
	procDefWindowProcW    = user32.NewProc("DefWindowProcW")
	procShowWindow        = user32.NewProc("ShowWindow")
	procUpdateWindow      = user32.NewProc("UpdateWindow")
	procSetWindowTextW    = user32.NewProc("SetWindowTextW")
	procSetWindowPos      = user32.NewProc("SetWindowPos")
	procAdjustWindowRectE = user32.NewProc("AdjustWindowRectEx")
	procPeekMessageW      = user32.NewProc("PeekMessageW")
	procTranslateMessage  = user32.NewProc("TranslateMessage")
	procDispatchMessageW  = user32.NewProc("DispatchMessageW")
	procLoadCursorW       = user32.NewProc("LoadCursorW")
	procGetDC             = user32.NewProc("GetDC")
	procReleaseDC         = user32.NewProc("ReleaseDC")
	procBeginPaint        = user32.NewProc("BeginPaint")
	procEndPaint          = user32.NewProc("EndPaint")
	procMessageBoxW       = user32.NewProc("MessageBoxW")
	procStretchDIBits     = gdi32.NewProc("StretchDIBits")
)

const (
	csHRedraw    = 0x0002
	csVRedraw    = 0x0001
	idcArrow     = 32512
	cwUseDefault = 0x80000000

	wsOverlapped       = 0x00000000
	wsCaption          = 0x00C00000
	wsSysMenu          = 0x00080000
	wsThickFrame       = 0x00040000
	wsMinimizeBox      = 0x00020000
	wsMaximizeBox      = 0x00010000
	wsOverlappedWindow = wsOverlapped | wsCaption | wsSysMenu | wsThickFrame | wsMinimizeBox | wsMaximizeBox

	swHide = 0
	swShow = 5

	swpNoSize   = 0x0001
	swpNoMove   = 0x0002
	swpNoZOrder = 0x0004

	pmRemove = 0x0001

	wmDestroy     = 0x0002
	wmSize        = 0x0005
	wmSetFocus    = 0x0007
	wmKillFocus   = 0x0008
	wmPaint       = 0x000F
	wmClose       = 0x0010
	wmEraseBkgnd  = 0x0014
	wmKeyDown     = 0x0100
	wmKeyUp       = 0x0101
	wmChar        = 0x0102
	wmSysKeyDown  = 0x0104
	wmSysKeyUp    = 0x0105
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmRButtonDown = 0x0204
	wmRButtonUp   = 0x0205
	wmMButtonDown = 0x0207
	wmMButtonUp   = 0x0208
	wmMouseWheel  = 0x020A

	biRGB         = 0
	dibRGBColors  = 0
	srccopy       = 0x00CC0020
	mbOk          = 0x00000000
	mbOkCancel    = 0x00000001
	mbYesNo       = 0x00000004
	mbYesNoCancel = 0x00000003
	idOK          = 1
	idCancel      = 2
	idYes         = 6
	idNo          = 7
)

type winPoint struct {
	X int32
	Y int32
}

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type winMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}

type paintStruct struct {
	HDC         uintptr
	FErase      int32
	RcPaint     winRect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type bitmapInfo struct {
	BmiHeader bitmapInfoHeader
	BmiColors [1]uint32
}

type winEvent struct {
	kind   string
	key    string
	vk     int
	repeat bool
	text   string
	x      int
	y      int
	button string
	delta  float64
	width  int
	height int
}

// Win32Window represents a native Win32 window paired with a software 2D Canvas.
type Win32Window struct {
	hwnd         uintptr
	style        uint32
	title        string
	width        int
	height       int
	open         bool
	focused      bool
	cv           *canvas.Canvas
	cvUD         *lua.LUserData
	bgraBuf      []byte
	events       []winEvent
	keysDown     map[string]bool
	mouseButtons map[string]bool
	mouseX       int
	mouseY       int
	highSurrog   uint16
}

var (
	regOnce     sync.Once
	regErr      error
	wndProcCB   uintptr
	hInstance   uintptr
	winRegistry sync.RWMutex
	windowsByID = make(map[uintptr]*Win32Window)
)

func registerWindowClass() error {
	regOnce.Do(func() {
		inst, _, _ := procGetModuleHandleW.Call(0)
		hInstance = inst
		cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
		classNamePtr, err := windows.UTF16PtrFromString(windowClassName)
		if err != nil {
			regErr = err
			return
		}
		wndProcCB = syscall.NewCallback(wndProc)
		wc := wndClassExW{
			CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			Style:         csHRedraw | csVRedraw,
			LpfnWndProc:   wndProcCB,
			HInstance:     hInstance,
			HCursor:       cursor,
			LpszClassName: classNamePtr,
		}
		atom, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			regErr = fmt.Errorf("RegisterClassExW failed: %w", callErr)
		}
	})
	return regErr
}

func getWindow(hwnd uintptr) *Win32Window {
	winRegistry.RLock()
	w := windowsByID[hwnd]
	winRegistry.RUnlock()
	return w
}

func loword(v uintptr) int16  { return int16(v & 0xFFFF) }
func hiword(v uintptr) int16  { return int16((v >> 16) & 0xFFFF) }
func vkToName(vk int) string {
	if vk >= 'A' && vk <= 'Z' {
		return strings.ToLower(string(rune(vk)))
	}
	if vk >= '0' && vk <= '9' {
		return string(rune(vk))
	}
	if vk >= 0x70 && vk <= 0x7B {
		return fmt.Sprintf("f%d", vk-0x70+1)
	}
	switch vk {
	case 0x08:
		return "backspace"
	case 0x09:
		return "tab"
	case 0x0D:
		return "enter"
	case 0x10, 0xA0, 0xA1:
		return "shift"
	case 0x11, 0xA2, 0xA3:
		return "ctrl"
	case 0x12, 0xA4, 0xA5:
		return "alt"
	case 0x1B:
		return "escape"
	case 0x20:
		return "space"
	case 0x21:
		return "page_up"
	case 0x22:
		return "page_down"
	case 0x23:
		return "end"
	case 0x24:
		return "home"
	case 0x25:
		return "left"
	case 0x26:
		return "up"
	case 0x27:
		return "right"
	case 0x28:
		return "down"
	case 0x2D:
		return "insert"
	case 0x2E:
		return "delete"
	default:
		return fmt.Sprintf("vk_%d", vk)
	}
}

func (w *Win32Window) ensureBGRABuf() {
	need := w.width * w.height * 4
	if cap(w.bgraBuf) < need {
		w.bgraBuf = make([]byte, need)
	} else {
		w.bgraBuf = w.bgraBuf[:need]
	}
}

func (w *Win32Window) blitToDC(hdc uintptr) {
	if w.width <= 0 || w.height <= 0 || len(w.bgraBuf) < w.width*w.height*4 {
		return
	}
	var bi bitmapInfo
	bi.BmiHeader = bitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:       int32(w.width),
		BiHeight:      -int32(w.height), // negative height = top-down DIB
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: biRGB,
	}
	_, _, _ = procStretchDIBits.Call(
		hdc,
		0, 0, uintptr(w.width), uintptr(w.height),
		0, 0, uintptr(w.width), uintptr(w.height),
		uintptr(unsafe.Pointer(&w.bgraBuf[0])),
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColors,
		srccopy,
	)
}

func wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	w := getWindow(hwnd)
	if w == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return ret
	}

	switch msg {
	case wmClose:
		w.events = append(w.events, winEvent{kind: "close"})
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0

	case wmDestroy:
		w.open = false
		winRegistry.Lock()
		delete(windowsByID, hwnd)
		winRegistry.Unlock()
		return 0

	case wmSize:
		nw := int(uint16(lParam & 0xFFFF))
		nh := int(uint16((lParam >> 16) & 0xFFFF))
		if nw > 0 && nh > 0 && (nw != w.width || nh != w.height) {
			w.width = nw
			w.height = nh
			w.cv.Resize(nw, nh)
			w.ensureBGRABuf()
			w.cv.CopyBGRA(w.bgraBuf)
			w.events = append(w.events, winEvent{kind: "resize", width: nw, height: nh})
		}
		return 0

	case wmEraseBkgnd:
		return 1

	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			w.ensureBGRABuf()
			w.cv.CopyBGRA(w.bgraBuf)
			w.blitToDC(hdc)
			_, _, _ = procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0

	case wmKeyDown, wmSysKeyDown:
		vk := int(wParam)
		key := vkToName(vk)
		repeat := (lParam & (1 << 30)) != 0
		w.keysDown[key] = true
		w.events = append(w.events, winEvent{kind: "key_down", key: key, vk: vk, repeat: repeat})
		if msg == wmKeyDown {
			return 0
		}

	case wmKeyUp, wmSysKeyUp:
		vk := int(wParam)
		key := vkToName(vk)
		delete(w.keysDown, key)
		w.events = append(w.events, winEvent{kind: "key_up", key: key, vk: vk})
		if msg == wmKeyUp {
			return 0
		}

	case wmChar:
		u := uint16(wParam)
		if u >= 0xD800 && u <= 0xDBFF {
			w.highSurrog = u
			return 0
		}
		var r rune
		if u >= 0xDC00 && u <= 0xDFFF && w.highSurrog != 0 {
			r = utf16.DecodeRune(rune(w.highSurrog), rune(u))
			w.highSurrog = 0
		} else {
			w.highSurrog = 0
			r = rune(u)
		}
		if r >= 0x20 && r != 0x7F {
			w.events = append(w.events, winEvent{kind: "text", text: string(r)})
		}
		return 0

	case wmMouseMove:
		x := int(loword(lParam))
		y := int(hiword(lParam))
		w.mouseX = x
		w.mouseY = y
		w.events = append(w.events, winEvent{kind: "mouse_move", x: x, y: y})
		return 0

	case wmLButtonDown:
		w.mouseX, w.mouseY = int(loword(lParam)), int(hiword(lParam))
		w.mouseButtons["left"] = true
		w.events = append(w.events, winEvent{kind: "mouse_down", button: "left", x: w.mouseX, y: w.mouseY})
		return 0

	case wmLButtonUp:
		w.mouseX, w.mouseY = int(loword(lParam)), int(hiword(lParam))
		delete(w.mouseButtons, "left")
		w.events = append(w.events, winEvent{kind: "mouse_up", button: "left", x: w.mouseX, y: w.mouseY})
		return 0

	case wmRButtonDown:
		w.mouseX, w.mouseY = int(loword(lParam)), int(hiword(lParam))
		w.mouseButtons["right"] = true
		w.events = append(w.events, winEvent{kind: "mouse_down", button: "right", x: w.mouseX, y: w.mouseY})
		return 0

	case wmRButtonUp:
		w.mouseX, w.mouseY = int(loword(lParam)), int(hiword(lParam))
		delete(w.mouseButtons, "right")
		w.events = append(w.events, winEvent{kind: "mouse_up", button: "right", x: w.mouseX, y: w.mouseY})
		return 0

	case wmMButtonDown:
		w.mouseX, w.mouseY = int(loword(lParam)), int(hiword(lParam))
		w.mouseButtons["middle"] = true
		w.events = append(w.events, winEvent{kind: "mouse_down", button: "middle", x: w.mouseX, y: w.mouseY})
		return 0

	case wmMButtonUp:
		w.mouseX, w.mouseY = int(loword(lParam)), int(hiword(lParam))
		delete(w.mouseButtons, "middle")
		w.events = append(w.events, winEvent{kind: "mouse_up", button: "middle", x: w.mouseX, y: w.mouseY})
		return 0

	case wmMouseWheel:
		delta := float64(hiword(wParam)) / 120.0
		w.events = append(w.events, winEvent{kind: "mouse_wheel", delta: delta, x: w.mouseX, y: w.mouseY})
		return 0

	case wmSetFocus:
		w.focused = true
		w.events = append(w.events, winEvent{kind: "focus"})
		return 0

	case wmKillFocus:
		w.focused = false
		for k := range w.keysDown {
			delete(w.keysDown, k)
		}
		for b := range w.mouseButtons {
			delete(w.mouseButtons, b)
		}
		w.events = append(w.events, winEvent{kind: "blur"})
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func (w *Win32Window) Present() {
	if !w.open || w.hwnd == 0 {
		return
	}
	w.ensureBGRABuf()
	w.cv.CopyBGRA(w.bgraBuf)
	hdc, _, _ := procGetDC.Call(w.hwnd)
	if hdc != 0 {
		w.blitToDC(hdc)
		_, _, _ = procReleaseDC.Call(w.hwnd, hdc)
	}
}

func (w *Win32Window) pumpMessages() []winEvent {
	var msg winMsg
	for {
		ret, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmRemove)
		if ret == 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	if len(w.events) == 0 {
		return nil
	}
	out := make([]winEvent, len(w.events))
	copy(out, w.events)
	w.events = w.events[:0]
	return out
}

func (w *Win32Window) Close() {
	if !w.open || w.hwnd == 0 {
		return
	}
	_, _, _ = procDestroyWindow.Call(w.hwnd)
}

func eventToLua(L *lua.LState, ev winEvent) *lua.LTable {
	tbl := L.NewTable()
	tbl.RawSetString("type", lua.LString(ev.kind))
	switch ev.kind {
	case "key_down", "key_up":
		tbl.RawSetString("key", lua.LString(ev.key))
		tbl.RawSetString("vk", lua.LNumber(ev.vk))
		if ev.kind == "key_down" {
			tbl.RawSetString("repeat", lua.LBool(ev.repeat))
		}
	case "text":
		tbl.RawSetString("text", lua.LString(ev.text))
	case "mouse_move":
		tbl.RawSetString("x", lua.LNumber(ev.x))
		tbl.RawSetString("y", lua.LNumber(ev.y))
	case "mouse_down", "mouse_up":
		tbl.RawSetString("button", lua.LString(ev.button))
		tbl.RawSetString("x", lua.LNumber(ev.x))
		tbl.RawSetString("y", lua.LNumber(ev.y))
	case "mouse_wheel":
		tbl.RawSetString("delta", lua.LNumber(ev.delta))
		tbl.RawSetString("x", lua.LNumber(ev.x))
		tbl.RawSetString("y", lua.LNumber(ev.y))
	case "gamepad_connected", "gamepad_disconnected":
		tbl.RawSetString("id", lua.LNumber(ev.vk))
	case "resize":
		tbl.RawSetString("width", lua.LNumber(ev.width))
		tbl.RawSetString("height", lua.LNumber(ev.height))
	}
	return tbl
}

func checkWindow(L *lua.LState, idx int) *Win32Window {
	ud := L.CheckUserData(idx)
	if w, ok := ud.Value.(*Win32Window); ok {
		return w
	}
	L.ArgError(idx, "window expected")
	return nil
}

func adjustOuterSize(width, height int, style uint32) (int, int) {
	rc := winRect{Left: 0, Top: 0, Right: int32(width), Bottom: int32(height)}
	_, _, _ = procAdjustWindowRectE.Call(uintptr(unsafe.Pointer(&rc)), uintptr(style), 0, 0)
	return int(rc.Right - rc.Left), int(rc.Bottom - rc.Top)
}

func pushErr(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

// Loader returns the Lua module loader for `require("window")` on Windows.
func Loader(loop *eventloop.Loop, timeMgr *luatime.Manager) lua.LGFunction {
	return func(L *lua.LState) int {
		canvas.EnsureMetatable(L)
		registerWindowMT(L, loop)

		mod := L.NewTable()
		L.SetField(mod, "create", L.NewFunction(func(L *lua.LState) int {
			goruntime.LockOSThread()
			if err := registerWindowClass(); err != nil {
				return pushErr(L, err)
			}

			title := "LuaGo"
			width, height := 800, 600
			posX, posY := int(cwUseDefault), int(cwUseDefault)
			resizable := true
			visible := true

			if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
				opts := L.CheckTable(1)
				if b := opts.RawGetString("backend"); b != lua.LNil && strings.ToLower(b.String()) == "gpu" {
					gw := newGPUWindow(L, loop, opts)
					L.Push(wrapGPUWindow(L, gw))
					return 1
				}
				if v := opts.RawGetString("title"); v != lua.LNil {
					title = v.String()
				}
				if v := opts.RawGetString("width"); v != lua.LNil {
					width = int(lua.LVAsNumber(v))
				}
				if v := opts.RawGetString("height"); v != lua.LNil {
					height = int(lua.LVAsNumber(v))
				}
				if v := opts.RawGetString("x"); v != lua.LNil {
					posX = int(lua.LVAsNumber(v))
				}
				if v := opts.RawGetString("y"); v != lua.LNil {
					posY = int(lua.LVAsNumber(v))
				}
				if v := opts.RawGetString("resizable"); v != lua.LNil {
					resizable = lua.LVAsBool(v)
				}
				if v := opts.RawGetString("visible"); v != lua.LNil {
					visible = lua.LVAsBool(v)
				}
			}
			if width < 1 {
				width = 1
			}
			if height < 1 {
				height = 1
			}

			style := uint32(wsOverlappedWindow)
			if !resizable {
				style = wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox
			}
			outerW, outerH := adjustOuterSize(width, height, style)

			classPtr, err := windows.UTF16PtrFromString(windowClassName)
			if err != nil {
				return pushErr(L, err)
			}
			titlePtr, err := windows.UTF16PtrFromString(title)
			if err != nil {
				return pushErr(L, err)
			}

			hwnd, _, callErr := procCreateWindowExW.Call(
				0,
				uintptr(unsafe.Pointer(classPtr)),
				uintptr(unsafe.Pointer(titlePtr)),
				uintptr(style),
				uintptr(int32(posX)),
				uintptr(int32(posY)),
				uintptr(int32(outerW)),
				uintptr(int32(outerH)),
				0, 0,
				hInstance,
				0,
			)
			if hwnd == 0 {
				return pushErr(L, fmt.Errorf("CreateWindowExW failed: %w", callErr))
			}

			cv := canvas.New(width, height)
			w := &Win32Window{
				hwnd:         hwnd,
				style:        style,
				title:        title,
				width:        width,
				height:       height,
				open:         true,
				cv:           cv,
				cvUD:         canvas.Wrap(L, cv),
				keysDown:     make(map[string]bool),
				mouseButtons: make(map[string]bool),
			}
			w.ensureBGRABuf()

			winRegistry.Lock()
			windowsByID[hwnd] = w
			winRegistry.Unlock()

			if visible {
				_, _, _ = procShowWindow.Call(hwnd, swShow)
				_, _, _ = procUpdateWindow.Call(hwnd)
			}

			ud := L.NewUserData()
			ud.Value = w
			L.SetMetatable(ud, L.GetTypeMetatable(windowTypeName))
			L.Push(ud)
			return 1
		}))

		L.SetField(mod, "run", L.NewFunction(makeRunLoop(loop, timeMgr)))

		L.SetField(mod, "run_gpu", L.NewFunction(func(L *lua.LState) int {
			opts := L.CheckTable(1)
			callbacks := L.CheckTable(2)
			gw := newGPUWindow(L, loop, opts)
			if err := gw.run(callbacks, opts); err != nil {
				return pushErr(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		}))

		L.SetField(mod, "message_box", L.NewFunction(func(L *lua.LState) int {
			title := L.CheckString(1)
			text := L.CheckString(2)
			kind := strings.ToLower(L.OptString(3, "ok"))

			flags := uintptr(mbOk)
			switch kind {
			case "ok_cancel":
				flags = mbOkCancel
			case "yes_no":
				flags = mbYesNo
			case "yes_no_cancel":
				flags = mbYesNoCancel
			}

			titlePtr, _ := windows.UTF16PtrFromString(title)
			textPtr, _ := windows.UTF16PtrFromString(text)
			res, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(titlePtr)), flags)
			switch res {
			case idYes:
				L.Push(lua.LString("yes"))
			case idNo:
				L.Push(lua.LString("no"))
			case idCancel:
				L.Push(lua.LString("cancel"))
			case idOK:
				L.Push(lua.LString("ok"))
			default:
				L.Push(lua.LString("ok"))
			}
			return 1
		}))

		L.Push(mod)
		return 1
	}
}

func makeRunLoop(loop *eventloop.Loop, timeMgr *luatime.Manager) lua.LGFunction {
	return func(L *lua.LState) int {
		ud := L.CheckUserData(1)
		callbacks := L.CheckTable(2)
		var opts *lua.LTable
		if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
			opts = L.CheckTable(3)
		}
		if gw, ok := ud.Value.(*GPUWindow); ok {
			if err := gw.run(callbacks, opts); err != nil {
				return pushErr(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		}
		w, ok := ud.Value.(*Win32Window)
		if !ok {
			L.ArgError(1, "window expected")
		}
		fps := 60.0
		if opts != nil {
			if v := opts.RawGetString("fps"); v != lua.LNil {
				if num, ok := v.(lua.LNumber); ok && num > 0 {
					fps = float64(num)
				}
			}
		}

		onEvent := callbacks.RawGetString("on_event")
		onUpdate := callbacks.RawGetString("on_update")
		onDraw := callbacks.RawGetString("on_draw")

		prevHR := timeMgr.IsHighResolution()
		timeMgr.SetHighResolution(true)
		defer timeMgr.SetHighResolution(prevHR)

		frameBudget := time.Duration(float64(time.Second) / fps)
		lastFrame := time.Now()

		for w.open {
			frameStart := time.Now()
			dt := frameStart.Sub(lastFrame).Seconds()
			lastFrame = frameStart
			if dt > 0.1 {
				dt = 0.1
			}

			// 1. Pump Win32 events & dispatch to Lua
			evs := w.pumpMessages()
			if onEvent != lua.LNil {
				for _, ev := range evs {
					if err := L.CallByParam(lua.P{
						Fn:      onEvent,
						NRet:    0,
						Protect: true,
					}, eventToLua(L, ev)); err != nil {
						return pushErr(L, err)
					}
				}
			}

			// 2. Non-blocking tick of async event loop & timers
			loop.Step()

			if !w.open {
				break
			}

			// 3. Update callback
			if onUpdate != lua.LNil {
				if err := L.CallByParam(lua.P{
					Fn:      onUpdate,
					NRet:    0,
					Protect: true,
				}, lua.LNumber(dt)); err != nil {
					return pushErr(L, err)
				}
			}

			if !w.open {
				break
			}

			// 4. Draw callback + blit
			if onDraw != lua.LNil {
				if err := L.CallByParam(lua.P{
					Fn:      onDraw,
					NRet:    0,
					Protect: true,
				}, w.cvUD, lua.LNumber(dt)); err != nil {
					return pushErr(L, err)
				}
				w.Present()
			}

			// 5. Frame pacing
			elapsed := time.Since(frameStart)
			if elapsed < frameBudget {
				time.Sleep(frameBudget - elapsed)
			}
		}

		L.Push(lua.LTrue)
		return 1
	}
}

func registerWindowMT(L *lua.LState, loop *eventloop.Loop) {
	mt := L.NewTypeMetatable(windowTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		w := checkWindow(L, 1)
		state := "open"
		if !w.open {
			state = "closed"
		}
		L.Push(lua.LString(fmt.Sprintf("window (%q, %dx%d, %s)", w.title, w.width, w.height, state)))
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"backend": func(L *lua.LState) int {
			L.Push(lua.LString("win32"))
			return 1
		},
		"canvas": func(L *lua.LState) int {
			L.Push(checkWindow(L, 1).cvUD)
			return 1
		},
		"present": func(L *lua.LState) int {
			checkWindow(L, 1).Present()
			L.Push(lua.LTrue)
			return 1
		},
		"poll_events": func(L *lua.LState) int {
			w := checkWindow(L, 1)
			evs := w.pumpMessages()
			loop.Step()
			tbl := L.CreateTable(len(evs), 0)
			for i, ev := range evs {
				tbl.RawSetInt(i+1, eventToLua(L, ev))
			}
			L.Push(tbl)
			return 1
		},
		"is_open": func(L *lua.LState) int {
			L.Push(lua.LBool(checkWindow(L, 1).open))
			return 1
		},
		"close": func(L *lua.LState) int {
			checkWindow(L, 1).Close()
			L.Push(lua.LTrue)
			return 1
		},
		"title": func(L *lua.LState) int {
			L.Push(lua.LString(checkWindow(L, 1).title))
			return 1
		},
		"set_title": func(L *lua.LState) int {
			w := checkWindow(L, 1)
			t := L.CheckString(2)
			w.title = t
			if w.open && w.hwnd != 0 {
				if ptr, err := windows.UTF16PtrFromString(t); err == nil {
					_, _, _ = procSetWindowTextW.Call(w.hwnd, uintptr(unsafe.Pointer(ptr)))
				}
			}
			return 0
		},
		"size": func(L *lua.LState) int {
			w := checkWindow(L, 1)
			L.Push(lua.LNumber(w.width))
			L.Push(lua.LNumber(w.height))
			return 2
		},
		"width": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkWindow(L, 1).width))
			return 1
		},
		"height": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkWindow(L, 1).height))
			return 1
		},
		"set_size": func(L *lua.LState) int {
			w := checkWindow(L, 1)
			nw := L.CheckInt(2)
			nh := L.CheckInt(3)
			if nw < 1 {
				nw = 1
			}
			if nh < 1 {
				nh = 1
			}
			if w.open && w.hwnd != 0 {
				outerW, outerH := adjustOuterSize(nw, nh, w.style)
				_, _, _ = procSetWindowPos.Call(w.hwnd, 0, 0, 0, uintptr(outerW), uintptr(outerH), swpNoMove|swpNoZOrder)
			}
			return 0
		},
		"set_pos": func(L *lua.LState) int {
			w := checkWindow(L, 1)
			x := L.CheckInt(2)
			y := L.CheckInt(3)
			if w.open && w.hwnd != 0 {
				_, _, _ = procSetWindowPos.Call(w.hwnd, 0, uintptr(int32(x)), uintptr(int32(y)), 0, 0, swpNoSize|swpNoZOrder)
			}
			return 0
		},
		"show": func(L *lua.LState) int {
			w := checkWindow(L, 1)
			if w.open && w.hwnd != 0 {
				_, _, _ = procShowWindow.Call(w.hwnd, swShow)
			}
			return 0
		},
		"hide": func(L *lua.LState) int {
			w := checkWindow(L, 1)
			if w.open && w.hwnd != 0 {
				_, _, _ = procShowWindow.Call(w.hwnd, swHide)
			}
			return 0
		},
		"is_key_down": func(L *lua.LState) int {
			w := checkWindow(L, 1)
			key := strings.ToLower(L.CheckString(2))
			L.Push(lua.LBool(w.keysDown[key]))
			return 1
		},
		"mouse_pos": func(L *lua.LState) int {
			w := checkWindow(L, 1)
			L.Push(lua.LNumber(w.mouseX))
			L.Push(lua.LNumber(w.mouseY))
			return 2
		},
		"is_mouse_down": func(L *lua.LState) int {
			w := checkWindow(L, 1)
			btn := strings.ToLower(L.CheckString(2))
			L.Push(lua.LBool(w.mouseButtons[btn]))
			return 1
		},
	})
	mt.RawSetString("__index", index)
}
