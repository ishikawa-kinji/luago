//go:build windows

package ui

import (
	"fmt"
	goruntime "runtime"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	uiWindowClassName = "LuaGoUIWindowClass"
	uiCanvasClassName = "LuaGoUICanvasClass"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	comctl32 = windows.NewLazySystemDLL("comctl32.dll")
	comdlg32 = windows.NewLazySystemDLL("comdlg32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
	procInitCommonControls  = comctl32.NewProc("InitCommonControlsEx")
	procRegisterClassExW    = user32.NewProc("RegisterClassExW")
	procCreateWindowExW     = user32.NewProc("CreateWindowExW")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procDefWindowProcW      = user32.NewProc("DefWindowProcW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procUpdateWindow        = user32.NewProc("UpdateWindow")
	procSetWindowTextW      = user32.NewProc("SetWindowTextW")
	procGetWindowTextW      = user32.NewProc("GetWindowTextW")
	procGetWindowTextLenW   = user32.NewProc("GetWindowTextLengthW")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procMoveWindow          = user32.NewProc("MoveWindow")
	procEnableWindow        = user32.NewProc("EnableWindow")
	procAdjustWindowRectEx  = user32.NewProc("AdjustWindowRectEx")
	procPeekMessageW        = user32.NewProc("PeekMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procSendMessageW        = user32.NewProc("SendMessageW")
	procLoadCursorW         = user32.NewProc("LoadCursorW")
	procGetSysColorBrush    = user32.NewProc("GetSysColorBrush")
	procGetDC               = user32.NewProc("GetDC")
	procReleaseDC           = user32.NewProc("ReleaseDC")
	procBeginPaint          = user32.NewProc("BeginPaint")
	procEndPaint            = user32.NewProc("EndPaint")
	procInvalidateRect      = user32.NewProc("InvalidateRect")
	procSetFocus            = user32.NewProc("SetFocus")
	procMessageBoxW         = user32.NewProc("MessageBoxW")
	procCreateFontW         = gdi32.NewProc("CreateFontW")
	procGetStockObject      = gdi32.NewProc("GetStockObject")
	procSetBkMode           = gdi32.NewProc("SetBkMode")
	procStretchDIBits       = gdi32.NewProc("StretchDIBits")
	procGetOpenFileNameW    = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileNameW    = comdlg32.NewProc("GetSaveFileNameW")
	procSHBrowseForFolderW  = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDList = shell32.NewProc("SHGetPathFromIDListW")
	procCoInitializeEx      = ole32.NewProc("CoInitializeEx")
	procCoTaskMemFree       = ole32.NewProc("CoTaskMemFree")
)

const (
	csHRedraw    = 0x0002
	csVRedraw    = 0x0001
	idcArrow     = 32512
	cwUseDefault = 0x80000000

	wsOverlapped       = 0x00000000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsTabStop          = 0x00010000
	wsVScroll          = 0x00200000
	wsCaption          = 0x00C00000
	wsSysMenu          = 0x00080000
	wsThickFrame       = 0x00040000
	wsMinimizeBox      = 0x00020000
	wsMaximizeBox      = 0x00010000
	wsOverlappedWindow = wsOverlapped | wsCaption | wsSysMenu | wsThickFrame | wsMinimizeBox | wsMaximizeBox
	wsExClientEdge     = 0x00000200

	swHide      = 0
	swShow      = 5
	swpNoSize   = 0x0001
	swpNoMove   = 0x0002
	swpNoZOrder = 0x0004
	pmRemove    = 0x0001

	colorBtnFace    = 15
	transparentMode = 1
	defaultGUIFont  = 17
	fwNormal        = 400
	clearTypeQual   = 5

	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmEraseBkgnd    = 0x0014
	wmSetFont       = 0x0030
	wmKeyDown       = 0x0100
	wmKeyUp         = 0x0101
	wmCommand       = 0x0111
	wmHScroll       = 0x0114
	wmCtlColorStat  = 0x0138
	wmMouseMove     = 0x0200
	wmLButtonDown   = 0x0201
	wmLButtonUp     = 0x0202
	wmRButtonDown   = 0x0204
	wmRButtonUp     = 0x0205
	wmMButtonDown   = 0x0207
	wmMButtonUp     = 0x0208
	wmMouseWheel    = 0x020A
	wmUser          = 0x0400
	ssLeft          = 0x0000
	ssCenter        = 0x0001
	ssRight         = 0x0002
	ssEtchedHorz    = 0x0010
	ssEtchedVert    = 0x0011
	bsPushButton    = 0x0000
	bsAutoCheckbox  = 0x0003
	bnClicked       = 0
	bmGetCheck      = 0x00F0
	bmSetCheck      = 0x00F1
	bstUnchecked    = 0
	bstChecked      = 1
	esMultiline     = 0x0004
	esAutoVScroll   = 0x0040
	esAutoHScroll   = 0x0080
	esPassword      = 0x0020
	esReadOnly      = 0x0800
	esWantReturn    = 0x1000
	enChange        = 0x0300
	emSetCueBanner  = 0x1501
	tbsHorz         = 0x0000
	tbsAutoTicks    = 0x0001
	tbmGetPos       = wmUser
	tbmSetPos       = wmUser + 5
	tbmSetRangeMin  = wmUser + 7
	tbmSetRangeMax  = wmUser + 8
	pbmSetPos       = wmUser + 2
	pbmSetRange32   = wmUser + 6
	cbsDropdownList = 0x0003
	cbnSelChange    = 1
	cbAddString     = 0x0143
	cbResetContent  = 0x014B
	cbGetCurSel     = 0x0147
	cbSetCurSel     = 0x014E
	lbsNotify       = 0x0001
	lbsNoIntHeight  = 0x0100
	lbnSelChange    = 1
	lbnDblClk       = 2
	lbAddString     = 0x0180
	lbResetContent  = 0x0184
	lbGetCurSel     = 0x0188
	lbSetCurSel     = 0x0186

	iccStandardClasses = 0x00004000
	iccBarClasses      = 0x00000004
	iccProgressClass   = 0x00000020

	biRGB        = 0
	dibRGBColors = 0
	srcCopy      = 0x00CC0020

	mbOK          = 0x00000000
	mbOKCancel    = 0x00000001
	mbYesNoCancel = 0x00000003
	mbYesNo       = 0x00000004
	mbIconError   = 0x00000010
	mbIconQuest   = 0x00000020
	mbIconWarn    = 0x00000030
	mbIconInfo    = 0x00000040
	idOK          = 1
	idCancel      = 2
	idYes         = 6
	idNo          = 7

	ofnExplorer        = 0x00080000
	ofnNoChangeDir     = 0x00000008
	ofnFileMustExist   = 0x00001000
	ofnOverwritePrompt = 0x00000002
	bifReturnOnlyDirs  = 0x00000001
	bifNewDialogStyle  = 0x00000040
	coinitApartment    = 0x2
	maxPathUTF16       = 32768
)

type initCommonControlsEx struct {
	DwSize uint32
	DwICC  uint32
}

type uiPoint struct {
	X int32
	Y int32
}

type uiRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type uiMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      uiPoint
}

type uiPaintStruct struct {
	HDC         uintptr
	FErase      int32
	RcPaint     uiRect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type uiWndClassExW struct {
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

type uiBitmapInfoHeader struct {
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

type uiBitmapInfo struct {
	BmiHeader uiBitmapInfoHeader
	BmiColors [1]uint32
}

type openFileNameW struct {
	LStructSize       uint32
	HwndOwner         uintptr
	HInstance         uintptr
	LpstrFilter       *uint16
	LpstrCustomFilter *uint16
	NMaxCustFilter    uint32
	NFilterIndex      uint32
	LpstrFile         *uint16
	NMaxFile          uint32
	LpstrFileTitle    *uint16
	NMaxFileTitle     uint32
	LpstrInitialDir   *uint16
	LpstrTitle        *uint16
	Flags             uint32
	NFileOffset       uint16
	NFileExtension    uint16
	LpstrDefExt       *uint16
	LCustData         uintptr
	LpfnHook          uintptr
	LpTemplateName    *uint16
	PvReserved        unsafe.Pointer
	DwReserved        uint32
	FlagsEx           uint32
}

type browseInfoW struct {
	HwndOwner      uintptr
	PidlRoot       uintptr
	PszDisplayName *uint16
	LpszTitle      *uint16
	UlFlags        uint32
	Lpfn           uintptr
	LParam         uintptr
	IImage         int32
}

type win32WindowState struct {
	hwnd   uintptr
	style  uint32
	events []UIEvent
}

type win32WidgetState struct {
	hwnd           uintptr
	suppressNotify bool
	bgraBuf        []byte
}

type win32Backend struct{}

func newPlatformBackend() Backend {
	return &win32Backend{}
}

func (b *win32Backend) Name() string { return "win32" }

var (
	uiInitOnce    sync.Once
	uiInitErr     error
	uiHInstance   uintptr
	uiFont        uintptr
	uiWndProcCB   uintptr
	uiCanvasCB    uintptr
	uiRegMu       sync.RWMutex
	uiWinsByHWND  = make(map[uintptr]*Window)
	uiWidgByHWND  = make(map[uintptr]*Widget)
)

func ensureUIInitialized() error {
	uiInitOnce.Do(func() {
		icc := initCommonControlsEx{
			DwSize: uint32(unsafe.Sizeof(initCommonControlsEx{})),
			DwICC:  iccStandardClasses | iccBarClasses | iccProgressClass,
		}
		_, _, _ = procInitCommonControls.Call(uintptr(unsafe.Pointer(&icc)))

		inst, _, _ := procGetModuleHandleW.Call(0)
		uiHInstance = inst
		cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
		btnFaceBrush, _, _ := procGetSysColorBrush.Call(colorBtnFace)

		fontName, _ := windows.UTF16PtrFromString("Segoe UI")
		f, _, _ := procCreateFontW.Call(
			uintptr(^uint32(13)), // -14 px
			0, 0, 0,
			fwNormal, 0, 0, 0,
			1, 0, 0,
			clearTypeQual,
			0,
			uintptr(unsafe.Pointer(fontName)),
		)
		if f == 0 {
			f, _, _ = procGetStockObject.Call(defaultGUIFont)
		}
		uiFont = f

		clsName, err := windows.UTF16PtrFromString(uiWindowClassName)
		if err != nil {
			uiInitErr = err
			return
		}
		uiWndProcCB = syscall.NewCallback(uiWndProc)
		wc := uiWndClassExW{
			CbSize:        uint32(unsafe.Sizeof(uiWndClassExW{})),
			Style:         csHRedraw | csVRedraw,
			LpfnWndProc:   uiWndProcCB,
			HInstance:     uiHInstance,
			HCursor:       cursor,
			HbrBackground: btnFaceBrush,
			LpszClassName: clsName,
		}
		if atom, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
			uiInitErr = fmt.Errorf("RegisterClassExW(ui) failed: %w", callErr)
			return
		}

		cvClsName, err := windows.UTF16PtrFromString(uiCanvasClassName)
		if err != nil {
			uiInitErr = err
			return
		}
		uiCanvasCB = syscall.NewCallback(uiCanvasWndProc)
		cvWC := uiWndClassExW{
			CbSize:        uint32(unsafe.Sizeof(uiWndClassExW{})),
			Style:         csHRedraw | csVRedraw,
			LpfnWndProc:   uiCanvasCB,
			HInstance:     uiHInstance,
			HCursor:       cursor,
			LpszClassName: cvClsName,
		}
		if atom, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&cvWC))); atom == 0 {
			uiInitErr = fmt.Errorf("RegisterClassExW(canvas) failed: %w", callErr)
		}
	})
	return uiInitErr
}

func getUIWindow(hwnd uintptr) *Window {
	uiRegMu.RLock()
	w := uiWinsByHWND[hwnd]
	uiRegMu.RUnlock()
	return w
}

func getUIWidget(hwnd uintptr) *Widget {
	uiRegMu.RLock()
	w := uiWidgByHWND[hwnd]
	uiRegMu.RUnlock()
	return w
}

func queueUIEvent(win *Window, ev UIEvent) {
	if win == nil {
		return
	}
	st, ok := win.Native.(*win32WindowState)
	if !ok {
		return
	}
	st.events = append(st.events, ev)
}

func loword16(v uintptr) int16 { return int16(v & 0xFFFF) }
func hiword16(v uintptr) int16 { return int16((v >> 16) & 0xFFFF) }

func uiVKToName(vk int) string {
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
	case 0x25:
		return "left"
	case 0x26:
		return "up"
	case 0x27:
		return "right"
	case 0x28:
		return "down"
	default:
		return fmt.Sprintf("vk_%d", vk)
	}
}

func readWindowText(hwnd uintptr) string {
	length, _, _ := procGetWindowTextLenW.Call(hwnd)
	buf := make([]uint16, length+1)
	_, _, _ = procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), length+1)
	return windows.UTF16ToString(buf)
}

func setWindowText(hwnd uintptr, text string) {
	if ptr, err := windows.UTF16PtrFromString(text); err == nil {
		_, _, _ = procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(ptr)))
	}
}

func blitCanvasToDC(w *Widget, ws *win32WidgetState, hdc uintptr) {
	if w.Canvas == nil || hdc == 0 {
		return
	}
	cw, ch := w.Canvas.Width(), w.Canvas.Height()
	if cw <= 0 || ch <= 0 {
		return
	}
	need := cw * ch * 4
	if cap(ws.bgraBuf) < need {
		ws.bgraBuf = make([]byte, need)
	} else {
		ws.bgraBuf = ws.bgraBuf[:need]
	}
	w.Canvas.CopyBGRA(ws.bgraBuf)
	var bi uiBitmapInfo
	bi.BmiHeader = uiBitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(uiBitmapInfoHeader{})),
		BiWidth:       int32(cw),
		BiHeight:      -int32(ch),
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: biRGB,
	}
	_, _, _ = procStretchDIBits.Call(
		hdc,
		0, 0, uintptr(cw), uintptr(ch),
		0, 0, uintptr(cw), uintptr(ch),
		uintptr(unsafe.Pointer(&ws.bgraBuf[0])),
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColors,
		srcCopy,
	)
}

func uiCanvasWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	w := getUIWidget(hwnd)
	if w == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return ret
	}
	ws := w.Native.(*win32WidgetState)

	switch msg {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		var ps uiPaintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			blitCanvasToDC(w, ws, hdc)
			_, _, _ = procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case wmLButtonDown:
		_, _, _ = procSetFocus.Call(hwnd)
		queueUIEvent(w.Window, UIEvent{Kind: "mouse_down", Widget: w, Button: "left", X: int(loword16(lParam)), Y: int(hiword16(lParam))})
		return 0
	case wmLButtonUp:
		queueUIEvent(w.Window, UIEvent{Kind: "mouse_up", Widget: w, Button: "left", X: int(loword16(lParam)), Y: int(hiword16(lParam))})
		return 0
	case wmRButtonDown:
		_, _, _ = procSetFocus.Call(hwnd)
		queueUIEvent(w.Window, UIEvent{Kind: "mouse_down", Widget: w, Button: "right", X: int(loword16(lParam)), Y: int(hiword16(lParam))})
		return 0
	case wmRButtonUp:
		queueUIEvent(w.Window, UIEvent{Kind: "mouse_up", Widget: w, Button: "right", X: int(loword16(lParam)), Y: int(hiword16(lParam))})
		return 0
	case wmMButtonDown:
		_, _, _ = procSetFocus.Call(hwnd)
		queueUIEvent(w.Window, UIEvent{Kind: "mouse_down", Widget: w, Button: "middle", X: int(loword16(lParam)), Y: int(hiword16(lParam))})
		return 0
	case wmMButtonUp:
		queueUIEvent(w.Window, UIEvent{Kind: "mouse_up", Widget: w, Button: "middle", X: int(loword16(lParam)), Y: int(hiword16(lParam))})
		return 0
	case wmMouseMove:
		queueUIEvent(w.Window, UIEvent{Kind: "mouse_move", Widget: w, X: int(loword16(lParam)), Y: int(hiword16(lParam))})
		return 0
	case wmMouseWheel:
		delta := float64(hiword16(wParam)) / 120.0
		queueUIEvent(w.Window, UIEvent{Kind: "mouse_wheel", Widget: w, Delta: delta})
		return 0
	case wmKeyDown:
		queueUIEvent(w.Window, UIEvent{Kind: "key_down", Widget: w, Key: uiVKToName(int(wParam))})
		return 0
	case wmKeyUp:
		queueUIEvent(w.Window, UIEvent{Kind: "key_up", Widget: w, Key: uiVKToName(int(wParam))})
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func uiWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	win := getUIWindow(hwnd)
	if win == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return ret
	}

	switch msg {
	case wmClose:
		queueUIEvent(win, UIEvent{Kind: "close"})
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0

	case wmDestroy:
		win.Open = false
		cleanupWidgetHandles(win.Content)
		uiRegMu.Lock()
		delete(uiWinsByHWND, hwnd)
		uiRegMu.Unlock()
		return 0

	case wmSize:
		nw := int(uint16(lParam & 0xFFFF))
		nh := int(uint16((lParam >> 16) & 0xFFFF))
		if nw > 0 && nh > 0 {
			win.Width = nw
			win.Height = nh
			if win.Content != nil {
				p := win.Padding
				ComputeLayout(win.Content, p, p, nw-2*p, nh-2*p)
				win.Backend.ApplyBounds(win, win.Content)
			}
			queueUIEvent(win, UIEvent{Kind: "resize", W: nw, H: nh})
		}
		return 0

	case wmCtlColorStat:
		_, _, _ = procSetBkMode.Call(wParam, transparentMode)
		brush, _, _ := procGetSysColorBrush.Call(colorBtnFace)
		return brush

	case wmCommand:
		childHWND := lParam
		notif := int(uint16((wParam >> 16) & 0xFFFF))
		if w := getUIWidget(childHWND); w != nil {
			ws := w.Native.(*win32WidgetState)
			switch w.Kind {
			case KindButton:
				if notif == bnClicked {
					queueUIEvent(win, UIEvent{Kind: "click", Widget: w})
				}
			case KindCheckbox:
				if notif == bnClicked {
					r, _, _ := procSendMessageW.Call(childHWND, bmGetCheck, 0, 0)
					w.Checked = r == bstChecked
					queueUIEvent(win, UIEvent{Kind: "change", Widget: w, Checked: w.Checked})
				}
			case KindInput, KindTextarea:
				if notif == enChange && !ws.suppressNotify {
					w.Text = readWindowText(childHWND)
					queueUIEvent(win, UIEvent{Kind: "change", Widget: w, Text: w.Text})
				}
			case KindDropdown:
				if notif == cbnSelChange {
					idx, _, _ := procSendMessageW.Call(childHWND, cbGetCurSel, 0, 0)
					sel := int(int32(idx)) + 1
					if sel < 1 {
						sel = 0
					}
					w.Selected = sel
					txt := ""
					if sel >= 1 && sel <= len(w.Items) {
						txt = w.Items[sel-1]
					}
					queueUIEvent(win, UIEvent{Kind: "change", Widget: w, Selected: sel, Text: txt})
				}
			case KindListbox:
				if notif == lbnSelChange || notif == lbnDblClk {
					idx, _, _ := procSendMessageW.Call(childHWND, lbGetCurSel, 0, 0)
					sel := int(int32(idx)) + 1
					if sel < 1 {
						sel = 0
					}
					w.Selected = sel
					txt := ""
					if sel >= 1 && sel <= len(w.Items) {
						txt = w.Items[sel-1]
					}
					kind := "change"
					if notif == lbnDblClk {
						kind = "double_click"
					}
					queueUIEvent(win, UIEvent{Kind: kind, Widget: w, Selected: sel, Text: txt})
				}
			}
			return 0
		}

	case wmHScroll:
		childHWND := lParam
		if w := getUIWidget(childHWND); w != nil && w.Kind == KindSlider {
			pos, _, _ := procSendMessageW.Call(childHWND, tbmGetPos, 0, 0)
			val := int(int32(pos))
			if val != w.Value {
				w.Value = val
				queueUIEvent(win, UIEvent{Kind: "change", Widget: w, Value: val})
			}
			return 0
		}
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func cleanupWidgetHandles(w *Widget) {
	if w == nil {
		return
	}
	if ws, ok := w.Native.(*win32WidgetState); ok && ws.hwnd != 0 {
		uiRegMu.Lock()
		delete(uiWidgByHWND, ws.hwnd)
		uiRegMu.Unlock()
		w.Native = nil
	}
	for _, ch := range w.Children {
		cleanupWidgetHandles(ch)
	}
}

func adjustUIOuterSize(width, height int, style uint32) (int, int) {
	rc := uiRect{Left: 0, Top: 0, Right: int32(width), Bottom: int32(height)}
	_, _, _ = procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rc)), uintptr(style), 0, 0)
	return int(rc.Right - rc.Left), int(rc.Bottom - rc.Top)
}

func (b *win32Backend) CreateWindow(win *Window) error {
	goruntime.LockOSThread()
	if err := ensureUIInitialized(); err != nil {
		return err
	}
	style := uint32(wsOverlappedWindow)
	if !win.Resizable {
		style = wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox
	}
	outerW, outerH := adjustUIOuterSize(win.Width, win.Height, style)

	clsPtr, err := windows.UTF16PtrFromString(uiWindowClassName)
	if err != nil {
		return err
	}
	titlePtr, err := windows.UTF16PtrFromString(win.Title)
	if err != nil {
		return err
	}
	hwnd, _, callErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(clsPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		uintptr(style),
		uintptr(cwUseDefault),
		uintptr(cwUseDefault),
		uintptr(int32(outerW)),
		uintptr(int32(outerH)),
		0, 0,
		uiHInstance,
		0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW(ui) failed: %w", callErr)
	}

	win.Native = &win32WindowState{hwnd: hwnd, style: style}
	win.Open = true

	uiRegMu.Lock()
	uiWinsByHWND[hwnd] = win
	uiRegMu.Unlock()

	if win.Visible {
		_, _, _ = procShowWindow.Call(hwnd, swShow)
		_, _, _ = procUpdateWindow.Call(hwnd)
	}
	return nil
}

func (b *win32Backend) DestroyWindow(win *Window) {
	if st, ok := win.Native.(*win32WindowState); ok && win.Open && st.hwnd != 0 {
		_, _, _ = procDestroyWindow.Call(st.hwnd)
	}
}

func (b *win32Backend) ShowWindow(win *Window, visible bool) {
	win.Visible = visible
	if st, ok := win.Native.(*win32WindowState); ok && win.Open && st.hwnd != 0 {
		cmd := uintptr(swHide)
		if visible {
			cmd = swShow
		}
		_, _, _ = procShowWindow.Call(st.hwnd, cmd)
	}
}

func (b *win32Backend) SetWindowTitle(win *Window, title string) {
	win.Title = title
	if st, ok := win.Native.(*win32WindowState); ok && win.Open && st.hwnd != 0 {
		setWindowText(st.hwnd, title)
	}
}

func (b *win32Backend) SetWindowSize(win *Window, w, h int) {
	if st, ok := win.Native.(*win32WindowState); ok && win.Open && st.hwnd != 0 {
		ow, oh := adjustUIOuterSize(w, h, st.style)
		_, _, _ = procSetWindowPos.Call(st.hwnd, 0, 0, 0, uintptr(ow), uintptr(oh), swpNoMove|swpNoZOrder)
	}
}

func (b *win32Backend) MountWidgetTree(win *Window, root *Widget) error {
	if root == nil {
		return nil
	}
	st, ok := win.Native.(*win32WindowState)
	if !ok || st.hwnd == 0 {
		return nil
	}
	return mountWidgetRec(win, st.hwnd, root)
}

func mountWidgetRec(win *Window, parentHWND uintptr, w *Widget) error {
	w.Window = win
	if isContainer(w.Kind) {
		for _, ch := range w.Children {
			ch.Parent = w
			if err := mountWidgetRec(win, parentHWND, ch); err != nil {
				return err
			}
		}
		return nil
	}
	if w.Kind == KindSpacer {
		return nil
	}
	if _, already := w.Native.(*win32WidgetState); already {
		return nil
	}

	var (
		exStyle uint32
		cls     string
		style   uint32 = wsChild | wsVisible
		text           = w.Text
	)
	switch w.Kind {
	case KindLabel:
		cls = "STATIC"
		switch w.Align {
		case "center":
			style |= ssCenter
		case "end", "right":
			style |= ssRight
		default:
			style |= ssLeft
		}
	case KindButton:
		cls = "BUTTON"
		style |= wsTabStop | bsPushButton
	case KindCheckbox:
		cls = "BUTTON"
		style |= wsTabStop | bsAutoCheckbox
	case KindInput:
		cls = "EDIT"
		exStyle = wsExClientEdge
		style |= wsTabStop | esAutoHScroll
		if w.Password {
			style |= esPassword
		}
		if w.ReadOnly {
			style |= esReadOnly
		}
	case KindTextarea:
		cls = "EDIT"
		exStyle = wsExClientEdge
		style |= wsTabStop | wsVScroll | esMultiline | esAutoVScroll | esWantReturn
		if w.ReadOnly {
			style |= esReadOnly
		}
	case KindSlider:
		cls = "msctls_trackbar32"
		style |= wsTabStop | tbsHorz | tbsAutoTicks
	case KindProgress:
		cls = "msctls_progress32"
	case KindDropdown:
		cls = "COMBOBOX"
		style |= wsTabStop | wsVScroll | cbsDropdownList
		text = ""
	case KindListbox:
		cls = "LISTBOX"
		exStyle = wsExClientEdge
		style |= wsTabStop | wsVScroll | lbsNotify | lbsNoIntHeight
		text = ""
	case KindSeparator:
		cls = "STATIC"
		if w.Orientation == "vertical" {
			style |= ssEtchedVert
		} else {
			style |= ssEtchedHorz
		}
		text = ""
	case KindCanvas:
		cls = uiCanvasClassName
		style |= wsTabStop
		text = ""
	default:
		return nil
	}

	clsPtr, err := windows.UTF16PtrFromString(cls)
	if err != nil {
		return err
	}
	textPtr, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return err
	}

	hwnd, _, callErr := procCreateWindowExW.Call(
		uintptr(exStyle),
		uintptr(unsafe.Pointer(clsPtr)),
		uintptr(unsafe.Pointer(textPtr)),
		uintptr(style),
		0, 0, 10, 10,
		parentHWND,
		0,
		uiHInstance,
		0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW(%s) failed: %w", w.Kind, callErr)
	}

	ws := &win32WidgetState{hwnd: hwnd}
	w.Native = ws
	uiRegMu.Lock()
	uiWidgByHWND[hwnd] = w
	uiRegMu.Unlock()

	if w.Kind != KindCanvas && uiFont != 0 {
		_, _, _ = procSendMessageW.Call(hwnd, wmSetFont, uiFont, 1)
	}

	// Apply initial widget state
	switch w.Kind {
	case KindCheckbox:
		state := uintptr(bstUnchecked)
		if w.Checked {
			state = bstChecked
		}
		_, _, _ = procSendMessageW.Call(hwnd, bmSetCheck, state, 0)
	case KindInput:
		if w.Placeholder != "" {
			if pPtr, err := windows.UTF16PtrFromString(w.Placeholder); err == nil {
				_, _, _ = procSendMessageW.Call(hwnd, emSetCueBanner, 1, uintptr(unsafe.Pointer(pPtr)))
			}
		}
	case KindSlider:
		_, _, _ = procSendMessageW.Call(hwnd, tbmSetRangeMin, 0, uintptr(int32(w.Min)))
		_, _, _ = procSendMessageW.Call(hwnd, tbmSetRangeMax, 1, uintptr(int32(w.Max)))
		_, _, _ = procSendMessageW.Call(hwnd, tbmSetPos, 1, uintptr(int32(w.Value)))
	case KindProgress:
		_, _, _ = procSendMessageW.Call(hwnd, pbmSetRange32, uintptr(int32(w.Min)), uintptr(int32(w.Max)))
		_, _, _ = procSendMessageW.Call(hwnd, pbmSetPos, uintptr(int32(w.Value)), 0)
	case KindDropdown:
		for _, item := range w.Items {
			if ptr, err := windows.UTF16PtrFromString(item); err == nil {
				_, _, _ = procSendMessageW.Call(hwnd, cbAddString, 0, uintptr(unsafe.Pointer(ptr)))
			}
		}
		if w.Selected >= 1 && w.Selected <= len(w.Items) {
			_, _, _ = procSendMessageW.Call(hwnd, cbSetCurSel, uintptr(w.Selected-1), 0)
		}
	case KindListbox:
		for _, item := range w.Items {
			if ptr, err := windows.UTF16PtrFromString(item); err == nil {
				_, _, _ = procSendMessageW.Call(hwnd, lbAddString, 0, uintptr(unsafe.Pointer(ptr)))
			}
		}
		if w.Selected >= 1 && w.Selected <= len(w.Items) {
			_, _, _ = procSendMessageW.Call(hwnd, lbSetCurSel, uintptr(w.Selected-1), 0)
		}
	case KindCanvas:
		w.Dirty = true
		queueUIEvent(win, UIEvent{Kind: "draw", Widget: w})
	}

	if !w.Enabled {
		_, _, _ = procEnableWindow.Call(hwnd, 0)
	}
	if !w.Visible {
		_, _, _ = procShowWindow.Call(hwnd, swHide)
	}
	return nil
}

func (b *win32Backend) ApplyBounds(win *Window, root *Widget) {
	if root == nil {
		return
	}
	if ws, ok := root.Native.(*win32WidgetState); ok && ws.hwnd != 0 {
		h := root.Bounds.H
		if root.Kind == KindDropdown {
			// Win32 COMBOBOX MoveWindow height includes the dropped list box.
			h += 200
		}
		_, _, _ = procMoveWindow.Call(
			ws.hwnd,
			uintptr(int32(root.Bounds.X)),
			uintptr(int32(root.Bounds.Y)),
			uintptr(int32(root.Bounds.W)),
			uintptr(int32(h)),
			1,
		)
	}
	for _, ch := range root.Children {
		b.ApplyBounds(win, ch)
	}
}

func (b *win32Backend) SyncText(w *Widget) {
	if ws, ok := w.Native.(*win32WidgetState); ok && ws.hwnd != 0 {
		ws.suppressNotify = true
		setWindowText(ws.hwnd, w.Text)
		ws.suppressNotify = false
	}
}

func (b *win32Backend) ReadText(w *Widget) string {
	if ws, ok := w.Native.(*win32WidgetState); ok && ws.hwnd != 0 {
		if w.Kind == KindInput || w.Kind == KindTextarea {
			w.Text = readWindowText(ws.hwnd)
		}
	}
	return w.Text
}

func (b *win32Backend) SyncChecked(w *Widget) {
	if ws, ok := w.Native.(*win32WidgetState); ok && ws.hwnd != 0 && w.Kind == KindCheckbox {
		state := uintptr(bstUnchecked)
		if w.Checked {
			state = bstChecked
		}
		_, _, _ = procSendMessageW.Call(ws.hwnd, bmSetCheck, state, 0)
	}
}

func (b *win32Backend) ReadChecked(w *Widget) bool {
	if ws, ok := w.Native.(*win32WidgetState); ok && ws.hwnd != 0 && w.Kind == KindCheckbox {
		r, _, _ := procSendMessageW.Call(ws.hwnd, bmGetCheck, 0, 0)
		w.Checked = r == bstChecked
	}
	return w.Checked
}

func (b *win32Backend) SyncValue(w *Widget) {
	if ws, ok := w.Native.(*win32WidgetState); ok && ws.hwnd != 0 {
		switch w.Kind {
		case KindSlider:
			_, _, _ = procSendMessageW.Call(ws.hwnd, tbmSetPos, 1, uintptr(int32(w.Value)))
		case KindProgress:
			_, _, _ = procSendMessageW.Call(ws.hwnd, pbmSetPos, uintptr(int32(w.Value)), 0)
		}
	}
}

func (b *win32Backend) ReadValue(w *Widget) int {
	if ws, ok := w.Native.(*win32WidgetState); ok && ws.hwnd != 0 && w.Kind == KindSlider {
		pos, _, _ := procSendMessageW.Call(ws.hwnd, tbmGetPos, 0, 0)
		w.Value = int(int32(pos))
	}
	return w.Value
}

func (b *win32Backend) SyncItems(w *Widget) {
	ws, ok := w.Native.(*win32WidgetState)
	if !ok || ws.hwnd == 0 {
		return
	}
	switch w.Kind {
	case KindDropdown:
		_, _, _ = procSendMessageW.Call(ws.hwnd, cbResetContent, 0, 0)
		for _, item := range w.Items {
			if ptr, err := windows.UTF16PtrFromString(item); err == nil {
				_, _, _ = procSendMessageW.Call(ws.hwnd, cbAddString, 0, uintptr(unsafe.Pointer(ptr)))
			}
		}
		if w.Selected >= 1 && w.Selected <= len(w.Items) {
			_, _, _ = procSendMessageW.Call(ws.hwnd, cbSetCurSel, uintptr(w.Selected-1), 0)
		}
	case KindListbox:
		_, _, _ = procSendMessageW.Call(ws.hwnd, lbResetContent, 0, 0)
		for _, item := range w.Items {
			if ptr, err := windows.UTF16PtrFromString(item); err == nil {
				_, _, _ = procSendMessageW.Call(ws.hwnd, lbAddString, 0, uintptr(unsafe.Pointer(ptr)))
			}
		}
		if w.Selected >= 1 && w.Selected <= len(w.Items) {
			_, _, _ = procSendMessageW.Call(ws.hwnd, lbSetCurSel, uintptr(w.Selected-1), 0)
		}
	}
}

func (b *win32Backend) SyncSelected(w *Widget) {
	ws, ok := w.Native.(*win32WidgetState)
	if !ok || ws.hwnd == 0 {
		return
	}
	idx := ^uintptr(0)
	if w.Selected >= 1 && w.Selected <= len(w.Items) {
		idx = uintptr(w.Selected - 1)
	}
	switch w.Kind {
	case KindDropdown:
		_, _, _ = procSendMessageW.Call(ws.hwnd, cbSetCurSel, idx, 0)
	case KindListbox:
		_, _, _ = procSendMessageW.Call(ws.hwnd, lbSetCurSel, idx, 0)
	}
}

func (b *win32Backend) ReadSelected(w *Widget) int {
	ws, ok := w.Native.(*win32WidgetState)
	if !ok || ws.hwnd == 0 {
		return w.Selected
	}
	switch w.Kind {
	case KindDropdown:
		idx, _, _ := procSendMessageW.Call(ws.hwnd, cbGetCurSel, 0, 0)
		sel := int(int32(idx)) + 1
		if sel < 1 {
			sel = 0
		}
		w.Selected = sel
	case KindListbox:
		idx, _, _ := procSendMessageW.Call(ws.hwnd, lbGetCurSel, 0, 0)
		sel := int(int32(idx)) + 1
		if sel < 1 {
			sel = 0
		}
		w.Selected = sel
	}
	return w.Selected
}

func (b *win32Backend) SyncEnabled(w *Widget) {
	if ws, ok := w.Native.(*win32WidgetState); ok && ws.hwnd != 0 {
		flag := uintptr(0)
		if w.Enabled {
			flag = 1
		}
		_, _, _ = procEnableWindow.Call(ws.hwnd, flag)
	}
}

func (b *win32Backend) SyncVisible(w *Widget) {
	if ws, ok := w.Native.(*win32WidgetState); ok && ws.hwnd != 0 {
		cmd := uintptr(swHide)
		if w.Visible {
			cmd = swShow
		}
		_, _, _ = procShowWindow.Call(ws.hwnd, cmd)
	}
}

func (b *win32Backend) InvalidateCanvas(w *Widget) {
	ws, ok := w.Native.(*win32WidgetState)
	if !ok || ws.hwnd == 0 {
		return
	}
	hdc, _, _ := procGetDC.Call(ws.hwnd)
	if hdc != 0 {
		blitCanvasToDC(w, ws, hdc)
		_, _, _ = procReleaseDC.Call(ws.hwnd, hdc)
	} else {
		_, _, _ = procInvalidateRect.Call(ws.hwnd, 0, 0)
	}
}

func (b *win32Backend) PollEvents(win *Window) []UIEvent {
	var msg uiMsg
	for {
		ret, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmRemove)
		if ret == 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	st, ok := win.Native.(*win32WindowState)
	if !ok || len(st.events) == 0 {
		return nil
	}
	out := make([]UIEvent, len(st.events))
	copy(out, st.events)
	st.events = st.events[:0]
	return out
}

func ownerHWND(owner *Window) uintptr {
	if owner == nil {
		return 0
	}
	if st, ok := owner.Native.(*win32WindowState); ok && owner.Open {
		return st.hwnd
	}
	return 0
}

func (b *win32Backend) MessageBox(owner *Window, opts MessageBoxOpts) string {
	flags := uintptr(mbOK)
	switch strings.ToLower(opts.Buttons) {
	case "ok_cancel":
		flags = mbOKCancel
	case "yes_no":
		flags = mbYesNo
	case "yes_no_cancel":
		flags = mbYesNoCancel
	}
	switch strings.ToLower(opts.Icon) {
	case "info":
		flags |= mbIconInfo
	case "warning":
		flags |= mbIconWarn
	case "error":
		flags |= mbIconError
	case "question":
		flags |= mbIconQuest
	}
	titlePtr, _ := windows.UTF16PtrFromString(opts.Title)
	textPtr, _ := windows.UTF16PtrFromString(opts.Text)
	res, _, _ := procMessageBoxW.Call(ownerHWND(owner), uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(titlePtr)), flags)
	switch res {
	case idYes:
		return "yes"
	case idNo:
		return "no"
	case idCancel:
		return "cancel"
	case idOK:
		return "ok"
	default:
		return "ok"
	}
}

// buildFilterUTF16 formats Windows OPENFILENAMEW filter pairs terminated by a double NUL.
func buildFilterUTF16(filters []FileFilter) []uint16 {
	if len(filters) == 0 {
		return nil
	}
	var out []uint16
	for _, f := range filters {
		pat := f.Pattern
		if pat == "" {
			pat = "*.*"
		}
		name := f.Name
		if name == "" {
			name = pat
		}
		out = append(out, utf16.Encode([]rune(name))...)
		out = append(out, 0)
		out = append(out, utf16.Encode([]rune(pat))...)
		out = append(out, 0)
	}
	out = append(out, 0)
	return out
}

func (b *win32Backend) OpenFileDialog(owner *Window, opts FileDialogOpts) (string, bool, error) {
	return runFileDialog(owner, opts, false)
}

func (b *win32Backend) SaveFileDialog(owner *Window, opts FileDialogOpts) (string, bool, error) {
	return runFileDialog(owner, opts, true)
}

func runFileDialog(owner *Window, opts FileDialogOpts, save bool) (string, bool, error) {
	buf := make([]uint16, maxPathUTF16)
	if opts.DefaultName != "" {
		enc := utf16.Encode([]rune(opts.DefaultName))
		copy(buf, enc)
	}

	flags := uint32(ofnExplorer | ofnNoChangeDir)
	if save {
		flags |= ofnOverwritePrompt
	} else {
		flags |= ofnFileMustExist
	}

	ofn := openFileNameW{
		LStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		HwndOwner:   ownerHWND(owner),
		LpstrFile:   &buf[0],
		NMaxFile:    uint32(len(buf)),
		Flags:       flags,
	}

	var filterBuf []uint16
	if len(opts.Filters) > 0 {
		filterBuf = buildFilterUTF16(opts.Filters)
		ofn.LpstrFilter = &filterBuf[0]
		ofn.NFilterIndex = 1
	}
	if opts.Title != "" {
		if p, err := windows.UTF16PtrFromString(opts.Title); err == nil {
			ofn.LpstrTitle = p
		}
	}
	if opts.Dir != "" {
		if p, err := windows.UTF16PtrFromString(opts.Dir); err == nil {
			ofn.LpstrInitialDir = p
		}
	}
	if opts.DefaultExt != "" {
		if p, err := windows.UTF16PtrFromString(strings.TrimPrefix(opts.DefaultExt, ".")); err == nil {
			ofn.LpstrDefExt = p
		}
	}

	var ret uintptr
	if save {
		ret, _, _ = procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	} else {
		ret, _, _ = procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	}
	if ret == 0 {
		return "", false, nil
	}
	return windows.UTF16ToString(buf), true, nil
}

func (b *win32Backend) SelectFolderDialog(owner *Window, opts FolderDialogOpts) (string, bool, error) {
	_, _, _ = procCoInitializeEx.Call(0, coinitApartment)
	display := make([]uint16, 260)
	bi := browseInfoW{
		HwndOwner:      ownerHWND(owner),
		PszDisplayName: &display[0],
		UlFlags:        bifReturnOnlyDirs | bifNewDialogStyle,
	}
	if opts.Title != "" {
		if p, err := windows.UTF16PtrFromString(opts.Title); err == nil {
			bi.LpszTitle = p
		}
	}
	pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "", false, nil
	}
	defer procCoTaskMemFree.Call(pidl)

	pathBuf := make([]uint16, 1024)
	ok, _, _ := procSHGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&pathBuf[0])))
	if ok == 0 {
		return "", false, nil
	}
	return windows.UTF16ToString(pathBuf), true, nil
}
