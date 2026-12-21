package app

import (
	"image"
	"image/color"
	"math/rand"
	"testing"

	"github.com/egoist/mygo/style"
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
	tt := newTester(t, a.view, 1180, 780)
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
					tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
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
	st := newTester(t, a.settingsView, 780, 640)
	st.SetVibrancy(true)
	settled(st)
	saveFrame(t, dir, "glass-settings.png", st.Image())
}

// 即使材质不透明度调到下限，玻璃侧栏仍保持足够模糊和完全覆盖，避免壁纸干扰侧栏文字。
func TestSidebarGlassLowestOpacityStillBlursWallpaper(t *testing.T) {
	glassFallbackOn(t)
	assertShellWallpaperIsolation(t, "glass", materialMinOpacity, false)
}

// 壁纸先画、共享外壳随后模糊它，内容纸面最后遮住壁纸。
func TestSidebarGlassBlursWallpaper(t *testing.T) {
	glassFallbackOn(t)
	assertShellWallpaperIsolation(t, "opaque", materialDefaultOpacity, false)
}

// 有系统材质的窗口（Windows 11 22H2 起）有壁纸时，侧栏同样模糊壁纸。系统材质
// 模糊的是窗口后面的桌面，壁纸画在窗口里，全交给系统的话侧栏只剩一层染色，
// 和没有系统材质的 Windows 10 看起来不一样。
func TestSystemMaterialSidebarBlursWallpaper(t *testing.T) {
	glassFallbackOn(t)
	assertShellWallpaperIsolation(t, "glass", materialDefaultOpacity, true)
}

// assertShellWallpaperIsolation 同时证明壁纸可见、外壳模糊与纸面隔离，不能用
// 将整窗涂实色的实现通过此测试。独立对照仍需呈现足够明显的条纹。
func assertShellWallpaperIsolation(t *testing.T, material string, opacity float64, vibrancy bool) {
	t.Helper()
	a := newTestApp()
	a.settings.WindowMaterial = material
	a.settings.MaterialOpacity = opacity
	a.settings.WallpaperOpacity = 0.5
	tt := newTester(t, a.view, 1180, 780)
	tt.SetVibrancy(vibrancy)
	settled(tt)
	before := tt.Image()
	a.wallpaper.bmp = ui.NewBitmap(stripes())
	a.settings.Wallpaper = "preview.jpg"
	a.modelChanged()
	settled(tt)
	img := tt.Image()

	ref := newTester(t, func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(a.pal.paper())).Children(a.wallpaperBackground)
	}, 1180, 780)
	settled(ref)
	region := image.Rect(10, 400, 220, 700)
	raw := contrast(ref.Image(), region)
	side := contrast(img, region)
	if raw < 500 || side*4 > raw {
		t.Fatalf("外壳模糊不足或对照无效：raw=%.0f shell=%.0f", raw, side)
	}
	if before.RGBAAt(100, 500) == img.RGBAAt(100, 500) || img.RGBAAt(100, 500).A != 255 {
		t.Fatal("外壳没有清楚呈现壁纸，或未完全覆盖背景")
	}
	for _, point := range [][2]int{{50, 500}, {150, 500}, {50, 650}, {200, 650}} {
		pixel := img.RGBAAt(point[0], point[1])
		if ratio := arcContrast(a.pal.muted, style.RGB(pixel.R, pixel.G, pixel.B)); ratio < 4.5 {
			t.Fatalf("壁纸外壳的次级文字对比度不足：point=%v contrast=%.2f", point, ratio)
		}
	}
	if a.pal.contentPaper().A == 255 {
		for y := 500; y < 700; y++ {
			for x := 850; x < 1100; x++ {
				pixel := img.RGBAAt(x, y)
				if pixel != before.RGBAAt(x, y) || pixel.A != 255 {
					t.Fatalf("壁纸渗入不透明纸面 (%d,%d)：%v", x, y, pixel)
				}
			}
		}
		return
	}
	// 玻璃材质下纸面保留主题染色并轻透出模糊后的壁纸：覆盖完整、无锐利条纹，
	// 次级文字对比度仍需达到 4.5:1。只比较原先的空白纸面像素，跳过文字与播放栏。
	blank := before.RGBAAt(860, 520)
	changed := false
	minL, maxL := 999, -1
	for y := 500; y < 660; y++ {
		for x := 850; x < 1100; x++ {
			pixel := img.RGBAAt(x, y)
			if pixel.A != 255 {
				t.Fatalf("玻璃纸面未覆盖背景 (%d,%d)：alpha=%d", x, y, pixel.A)
			}
			if before.RGBAAt(x, y) != blank {
				continue
			}
			if pixel != blank {
				changed = true
			}
			l := int(pixel.R) + int(pixel.G) + int(pixel.B)
			minL, maxL = min(minL, l), max(maxL, l)
		}
	}
	if !changed {
		t.Fatal("玻璃纸面没有透出模糊壁纸的环境色")
	}
	if maxL >= 0 && maxL-minL > 72 {
		t.Fatalf("壁纸条纹未被纸面柔化：亮度范围 %d", maxL-minL)
	}
	for _, point := range [][2]int{{860, 510}, {950, 600}, {1080, 650}} {
		pixel := img.RGBAAt(point[0], point[1])
		if ratio := arcContrast(a.pal.muted, style.RGB(pixel.R, pixel.G, pixel.B)); ratio < 4.5 {
			t.Fatalf("玻璃纸面次级文字对比度不足：point=%v contrast=%.2f", point, ratio)
		}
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
