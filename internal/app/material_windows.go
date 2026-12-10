package app

import "golang.org/x/sys/windows"

// systemVibrancy 使用真实系统版本，避免兼容性清单影响 Windows 版本判断。
func systemVibrancy() bool {
	version := windows.RtlGetVersion()
	return version.MajorVersion >= 10 && systemMaterial("windows", version.BuildNumber)
}
