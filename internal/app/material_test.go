package app

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Windows 10 和早期 Windows 11 不启用 DWM 材质，避免扩展框架后出现局部透明。
func TestWindowMaterialCompatibility(t *testing.T) {
	for _, tc := range []struct {
		platform string
		build    uint32
		want     mygo.Vibrancy
	}{
		{"windows", 19045, mygo.VibrancyNone},
		{"windows", 22000, mygo.VibrancyNone},
		{"windows", 22621, mygo.VibrancySidebar},
		{"windows", 26100, mygo.VibrancySidebar},
		{"darwin", 0, mygo.VibrancySidebar},
		{"linux", 0, mygo.VibrancyNone},
	} {
		if got := windowMaterial(tc.platform, tc.build); got != tc.want {
			t.Errorf("%s/%d：材质 %q，期望 %q", tc.platform, tc.build, got, tc.want)
		}
	}
}

// 材质不可用时根背景重新铺满，不能沿用前一帧的透明背景。
func TestMainBackgroundFallbackCoverage(t *testing.T) {
	a := newTestApp()
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetVibrancy(true)
	settled(tt)
	tt.SetVibrancy(false)
	settled(tt)
	img := tt.Image()
	for _, point := range [][2]int{{8, 400}, {sidebarWidth - 8, 400}, {600, 400}} {
		_, _, _, alpha := img.At(point[0], point[1]).RGBA()
		if alpha != 0xffff {
			t.Errorf("背景在 %v 未完全覆盖：alpha=%d", point, alpha)
		}
	}
}
