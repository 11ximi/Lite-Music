package app

import "github.com/egoist/mygo"

// windowMaterial 在不支持系统材质的平台上完全关闭材质，避免 DWM 扩展出透明区域。
func windowMaterial(platform string, build uint32) mygo.Vibrancy {
	if platform == "darwin" || platform == "windows" && build >= 22621 {
		return mygo.VibrancySidebar
	}
	return mygo.VibrancyNone
}
