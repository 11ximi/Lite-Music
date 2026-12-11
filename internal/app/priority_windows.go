//go:build windows

package app

import "golang.org/x/sys/windows"

// raisePriority 让播放与界面线程在语音转写等 CPU 突发时仍能按时调度。
// AboveNormal 足以压过普通优先级的转写进程，又不会像 High 那样抢占系统线程。
func raisePriority() {
	_ = windows.SetPriorityClass(windows.CurrentProcess(), windows.ABOVE_NORMAL_PRIORITY_CLASS)
}
