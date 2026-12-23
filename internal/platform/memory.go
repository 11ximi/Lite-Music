// Package platform 封装各平台系统调用，供应用层调用。
package platform

import (
	"runtime"
	"runtime/debug"
)

// TrimProcessMemory 在归还堆内存后请求系统回收工作集。
// Windows 额外调用 SetProcessWorkingSetSizeEx，把空闲页交还内核。
func TrimProcessMemory() {
	runtime.GC()
	debug.FreeOSMemory()
	trimWorkingSet()
}
