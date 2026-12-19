//go:build windows

package clipboard

import (
	"fmt"
	"time"
	"unicode/utf16"
	"unsafe"

	lua "github.com/yuin/gopher-lua"
	"golang.org/x/sys/windows"
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	kernel32                     = windows.NewLazySystemDLL("kernel32.dll")
	procOpenClipboard            = user32.NewProc("OpenClipboard")
	procCloseClipboard           = user32.NewProc("CloseClipboard")
	procEmptyClipboard           = user32.NewProc("EmptyClipboard")
	procGetClipboardData         = user32.NewProc("GetClipboardData")
	procSetClipboardData         = user32.NewProc("SetClipboardData")
	procIsClipboardFormatAvail   = user32.NewProc("IsClipboardFormatAvailable")
	procGlobalAlloc              = kernel32.NewProc("GlobalAlloc")
	procGlobalLock               = kernel32.NewProc("GlobalLock")
	procGlobalUnlock             = kernel32.NewProc("GlobalUnlock")
	procGlobalFree               = kernel32.NewProc("GlobalFree")
	procLstrlenW                 = kernel32.NewProc("lstrlenW")
	procRtlMoveMemory            = kernel32.NewProc("RtlMoveMemory")
)

// Loader returns the Lua module loader for `require("clipboard")`.
func Loader() lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()
		L.SetField(mod, "available", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LTrue)
			return 1
		}))
		L.SetField(mod, "has_text", L.NewFunction(clipHasText))
		L.SetField(mod, "get_text", L.NewFunction(clipGetText))
		L.SetField(mod, "set_text", L.NewFunction(clipSetText))
		L.SetField(mod, "clear", L.NewFunction(clipClear))
		L.Push(mod)
		return 1
	}
}

func pushError(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func openClipboard() error {
	var lastErr error
	for i := 0; i < 10; i++ {
		r1, _, err := procOpenClipboard.Call(0)
		if r1 != 0 {
			return nil
		}
		lastErr = err
		time.Sleep(5 * time.Millisecond)
	}
	return fmt.Errorf("OpenClipboard failed: %w", lastErr)
}

func clipHasText(L *lua.LState) int {
	r1, _, _ := procIsClipboardFormatAvail.Call(cfUnicodeText)
	L.Push(lua.LBool(r1 != 0))
	return 1
}

func clipGetText(L *lua.LState) int {
	avail, _, _ := procIsClipboardFormatAvail.Call(cfUnicodeText)
	if avail == 0 {
		L.Push(lua.LString(""))
		return 1
	}
	if err := openClipboard(); err != nil {
		return pushError(L, err)
	}
	defer procCloseClipboard.Call()

	hMem, _, err := procGetClipboardData.Call(cfUnicodeText)
	if hMem == 0 {
		return pushError(L, fmt.Errorf("GetClipboardData failed: %w", err))
	}
	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return pushError(L, fmt.Errorf("GlobalLock failed: %w", err))
	}
	defer procGlobalUnlock.Call(hMem)

	// Read UTF-16 length and copy into Go-owned slice without casting uintptr to unsafe.Pointer.
	n, _, _ := procLstrlenW.Call(ptr)
	if n == 0 {
		L.Push(lua.LString(""))
		return 1
	}
	u16 := make([]uint16, n)
	_, _, _ = procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&u16[0])), ptr, n*2)
	text := string(utf16.Decode(u16))
	L.Push(lua.LString(text))
	return 1
}

func clipSetText(L *lua.LState) int {
	text := L.CheckString(1)
	u16 := append(utf16.Encode([]rune(text)), 0)
	byteLen := uintptr(len(u16) * 2)

	hMem, _, err := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return pushError(L, fmt.Errorf("GlobalAlloc failed: %w", err))
	}

	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return pushError(L, fmt.Errorf("GlobalLock failed: %w", err))
	}
	_, _, _ = procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&u16[0])), byteLen)
	_, _, _ = procGlobalUnlock.Call(hMem)

	if err := openClipboard(); err != nil {
		_, _, _ = procGlobalFree.Call(hMem)
		return pushError(L, err)
	}
	defer procCloseClipboard.Call()

	if r1, _, err := procEmptyClipboard.Call(); r1 == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return pushError(L, fmt.Errorf("EmptyClipboard failed: %w", err))
	}
	if r1, _, err := procSetClipboardData.Call(cfUnicodeText, hMem); r1 == 0 {
		// Free hMem only on failure; on success Windows takes ownership.
		_, _, _ = procGlobalFree.Call(hMem)
		return pushError(L, fmt.Errorf("SetClipboardData failed: %w", err))
	}

	L.Push(lua.LTrue)
	return 1
}

func clipClear(L *lua.LState) int {
	if err := openClipboard(); err != nil {
		return pushError(L, err)
	}
	defer procCloseClipboard.Call()

	if r1, _, err := procEmptyClipboard.Call(); r1 == 0 {
		return pushError(L, fmt.Errorf("EmptyClipboard failed: %w", err))
	}
	L.Push(lua.LTrue)
	return 1
}
