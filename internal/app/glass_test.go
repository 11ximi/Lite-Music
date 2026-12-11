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

// 设置 MM_FRAMES 后保存有无壁纸、深浅主题、系统材质与低高不透明度的玻璃画面，用于人工检查观感。
func TestGlassFrames(t *testing.T) {
	dir := framesDir(t)
	glassFallbackOn(t)
	windowMaterialOn(t)
	for _, dark := range []bool{false, true} {
		for _, vib := range []bool{false, true} {
			for _, wp := range []bool{false, true} {
				for _, op := range []struct {
					suffix string
					val    float64
				}{{"-low", materialMinOpacity}, {"", materialDefaultOpacity}, {"-high", materialMaxOpacity}} {
					a := newTestApp()
					a.settings.WindowMaterial = "glass"
					a.settings.MaterialOpacity = op.val
					name := "glass-light"
					if dark {
						name = "glass-dark"
					}
					if vib {
						name += "-system"
					}
					if wp {
						a.wallpaper.bmp = ui.NewBitmap(glassTexture())
						a.settings.Wallpaper = "preview.jpg"
						name += "-wallpaper"
					}
					name += op.suffix
					tt := ui.NewTesterWith(a.view, 1180, 780, ui.TesterOptions{Dark: dark})
					tt.SetVibrancy(vib)
					settled(tt)
					saveFrame(t, dir, name+".png", tt.Image())
				}
			}
		}
	}
	a := newTestApp()
	a.settings.WindowMaterial = "glass"
	a.settings.MaterialOpacity = materialDefaultOpacity
	st := ui.NewTester(a.settingsView, 780, 640)
	st.SetVibrancy(true)
	settled(st)
	saveFrame(t, dir, "glass-settings.png", st.Image())
}

// 即使材质不透明度调到下限，玻璃侧栏仍保持足够模糊和完全覆盖，避免壁纸干扰侧栏文字。
func TestSidebarGlassLowestOpacityStillBlursWallpaper(t *testing.T) {
	glassFallbackOn(t)
	a := newTestApp()
	a.settings.WindowMaterial = "glass"
	a.settings.MaterialOpacity = materialMinOpacity
	a.wallpaper.bmp = ui.NewBitmap(stripes())
	a.settings.Wallpaper = "preview.jpg"
	a.settings.WallpaperOpacity = 0.5
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)
	img := tt.Image()
	side := contrast(img, image.Rect(10, 400, 220, 700))
	content := contrast(img, image.Rect(850, 500, 1100, 700))
	if content < 500 {
		t.Fatalf("内容区的壁纸反差只有 %.0f，测试的壁纸没有画出来", content)
	}
	if side*4 > content {
		t.Fatalf("最低不透明度下侧栏反差 %.0f、内容区 %.0f：玻璃模糊不足", side, content)
	}
	_, _, _, al := img.At(100, 500).RGBA()
	if al>>8 != 255 {
		t.Fatalf("最低不透明度下侧栏出现透明区域：alpha=%d", al>>8)
	}
}

// 壁纸画在页面后面，侧栏的玻璃才能模糊它，壁纸的细节不能在侧栏里清晰可见。
// 曾有段时间页面按普通布局先画、壁纸作为定位元素后画，壁纸盖住侧栏，
// 侧栏只剩一层染色，画面看上去和内容区一样清楚。
func TestSidebarGlassBlursWallpaper(t *testing.T) {
	glassFallbackOn(t)
	a := newTestApp()
	a.wallpaper.bmp = ui.NewBitmap(stripes())
	a.settings.Wallpaper = "preview.jpg"
	a.settings.WallpaperOpacity = 0.5
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)
	img := tt.Image()
	side := contrast(img, image.Rect(10, 400, 220, 700))
	content := contrast(img, image.Rect(850, 500, 1100, 700))
	if content < 500 {
		t.Fatalf("内容区的壁纸反差只有 %.0f，测试的壁纸没有画出来", content)
	}
	if side*4 > content {
		t.Fatalf("侧栏的壁纸反差是 %.0f，内容区是 %.0f：玻璃没有模糊壁纸", side, content)
	}
}

// 有系统材质的窗口（Windows 11 22H2 起）有壁纸时，侧栏同样模糊壁纸。系统材质
// 模糊的是窗口后面的桌面，壁纸画在窗口里，全交给系统的话侧栏只剩一层染色，
// 和没有系统材质的 Windows 10 看起来不一样。
func TestSystemMaterialSidebarBlursWallpaper(t *testing.T) {
	glassFallbackOn(t)
	a := newTestApp()
	a.settings.WindowMaterial = "glass"
	a.wallpaper.bmp = ui.NewBitmap(stripes())
	a.settings.Wallpaper = "preview.jpg"
	a.settings.WallpaperOpacity = 0.5
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetVibrancy(true)
	settled(tt)
	img := tt.Image()
	side := contrast(img, image.Rect(10, 400, 220, 700))
	content := contrast(img, image.Rect(850, 500, 1100, 700))
	if content < 500 {
		t.Fatalf("内容区的壁纸反差只有 %.0f，测试的壁纸没有画出来", content)
	}
	if side*4 > content {
		t.Fatalf("侧栏的壁纸反差是 %.0f，内容区是 %.0f：玻璃没有模糊壁纸", side, content)
	}
}

// contrast 是区域内亮度的方差，条纹清晰时高，被模糊后趋近于零。
func contrast(img *image.RGBA, r image.Rectangle) float64 {
	sum, sum2, n := 0.0, 0.0, 0.0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			g, _, _, _ := img.At(x, y).RGBA()
			v := float64(g >> 8)
			sum += v
			sum2 += v * v
			n++
		}
	}
	mean := sum / n
	return sum2/n - mean*mean
}

// stripes 是条纹壁纸：模糊后条纹被抹平，不模糊时条纹清晰。
func stripes() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for y := range 300 {
		for x := range 400 {
			c := color.RGBA{250, 250, 250, 255}
			if x%120 < 60 {
				c = color.RGBA{10, 10, 10, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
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
