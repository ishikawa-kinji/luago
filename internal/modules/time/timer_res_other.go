//go:build !windows

package luatime

func beginHighResTimer() bool { return true }
func endHighResTimer() {}
