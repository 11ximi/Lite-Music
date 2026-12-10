package app

import (
	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

// mainWindowMaterial 使用真实系统版本，避免兼容性清单影响 Windows 版本判断。
func mainWindowMaterial() mygo.Vibrancy {
	version := windows.RtlGetVersion()
	if version.MajorVersion < 10 {
		return mygo.VibrancyNone
	}
	return windowMaterial("windows", version.BuildNumber)
}
