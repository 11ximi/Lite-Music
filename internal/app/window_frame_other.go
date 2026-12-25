//go:build !windows

package app

import "github.com/egoist/mygo"

// removeWindowBorder 只在 Windows 有系统绘制的强调色窗口边框；其它平台
// 由窗口管理器按应用主题绘制外缘，无需处理。
func removeWindowBorder(*mygo.Window) {}

// removeWindowBorderWhenReady 在其它平台无需处理窗口边框。
func removeWindowBorderWhenReady(*mygo.Window) {}
