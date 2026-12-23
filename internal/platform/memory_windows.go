//go:build windows

package platform

import "golang.org/x/sys/windows"

// trimWorkingSet 使用 -1/-1 让内核尽量移除本进程的工作集页面。
func trimWorkingSet() {
	_ = windows.SetProcessWorkingSetSizeEx(windows.CurrentProcess(), ^uintptr(0), ^uintptr(0), 0)
}
