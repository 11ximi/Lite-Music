package app

import (
	"image"
	"image/color"
	"math/rand"
	"testing"

	"github.com/egoist/mygo/ui"
)

// glassFallbackOn 让测试走没有系统材质的 Windows 路径。
func glassFallbackOn(t *testing.T) {
	t.Helper()
	old := glassFallback
	glassFallback = true
	t.Cleanup(func() { glassFallback = old })
}

// 没有系统材质时侧栏铺玻璃面板，不会在窗口左侧留下透明区域。
func TestGlassSidebarCovers(t *testing.T) {
	glassFallbackOn(t)
	a := newTestApp()
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)
	img := tt.Image()
	for _, pt := range [][2]int{{4, 300}, {100, 400}, {200, 700}} {
		_, _, _, al := img.At(pt[0], pt[1]).RGBA()
		if al>>8 != 255 {
			t.Fatalf("侧栏 (%d,%d) 的 alpha 是 %d，不是不透明", pt[0], pt[1], al>>8)
		}
	}
}

// 设置 MM_FRAMES 后保存有无壁纸、深浅主题的玻璃侧栏，用于人工检查观感。
func TestGlassFrames(t *testing.T) {
	dir := framesDir(t)
	glassFallbackOn(t)
	for _, dark := range []bool{false, true} {
		for _, wp := range []bool{false, true} {
			a := newTestApp()
			name := "glass-light"
			if dark {
				name = "glass-dark"
			}
			if wp {
				a.wallpaper.bmp = ui.NewBitmap(glassTexture())
				a.settings.Wallpaper = "preview.jpg"
				name += "-wallpaper"
			}
			tt := ui.NewTesterWith(a.view, 1180, 780, ui.TesterOptions{Dark: dark})
			settled(tt)
			saveFrame(t, dir, name+".png", tt.Image())
		}
	}
}

// glassTexture 生成带细噪声的图片，模拟照片壁纸，便于看清玻璃的模糊。
func glassTexture() *image.RGBA {
	const w, h = 320, 220
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewSource(7))
	for y := range h {
		for x := range w {
			n := r.Intn(40) - 20
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(40 + x + n), G: uint8(70 + y/2 + n), B: uint8(150 - x/3 + n), A: 255,
			})
		}
	}
	return img
}
