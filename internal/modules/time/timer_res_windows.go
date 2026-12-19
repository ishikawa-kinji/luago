//go:build windows

package luatime

import "golang.org/x/sys/windows"

var (
	winmmDLL            = windows.NewLazySystemDLL("winmm.dll")
	procTimeBeginPeriod = winmmDLL.NewProc("timeBeginPeriod")
	procTimeEndPeriod   = winmmDLL.NewProc("timeEndPeriod")
)

func beginHighResTimer() bool {
	r1, _, _ := procTimeBeginPeriod.Call(1)
	return r1 == 0
}

func endHighResTimer() {
	_, _, _ = procTimeEndPeriod.Call(1)
}
