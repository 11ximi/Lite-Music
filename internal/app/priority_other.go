//go:build !windows

package app

// raisePriority 只在 Windows 上调整调度优先级；其他平台保持系统默认。
func raisePriority() {}
