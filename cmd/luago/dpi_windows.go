//go:build windows

package main

import "golang.org/x/sys/windows"

// initDPIAwareness enables Per-Monitor v2 DPI awareness on Windows so Win32 UI,
// canvas, and GPU windows render crisply on HiDPI displays.
// Falls back to SetProcessDpiAwareness (shcore.dll) and SetProcessDPIAware (user32.dll).
func initDPIAwareness() {
	user32 := windows.NewLazySystemDLL("user32.dll")

	setCtx := user32.NewProc("SetProcessDpiAwarenessContext")
	if setCtx.Find() == nil {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (DPI_AWARENESS_CONTEXT)-4
		const dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3)
		if r1, _, _ := setCtx.Call(dpiAwarenessContextPerMonitorAwareV2); r1 != 0 {
			return
		}
	}

	shcore := windows.NewLazySystemDLL("shcore.dll")
	setAwareness := shcore.NewProc("SetProcessDpiAwareness")
	if setAwareness.Find() == nil {
		// PROCESS_PER_MONITOR_DPI_AWARE = 2, S_OK = 0
		const processPerMonitorDPIAware = 2
		if r1, _, _ := setAwareness.Call(processPerMonitorDPIAware); r1 == 0 {
			return
		}
	}

	setLegacy := user32.NewProc("SetProcessDPIAware")
	if setLegacy.Find() == nil {
		_, _, _ = setLegacy.Call()
	}
}
