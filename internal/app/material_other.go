//go:build !windows

package app

import "runtime"

// systemVibrancy 在非 Windows 上按平台判断：macOS 有系统材质，Linux 没有。
func systemVibrancy() bool {
	return systemMaterial(runtime.GOOS, 0)
}
