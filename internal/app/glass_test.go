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

// 即使材质不透明度调到下限，玻璃侧栏仍呈现清晰壁纸并保持足够覆盖，文字可读。
func TestSidebarGlassLowestOpacityStillShowsWallpaper(t *testing.T) {
	glassFallbackOn(t)
	assertShellWallpaperIsolation(t, "glass", materialMinOpacity, false)
}

// 壁纸先画，共享外壳只叠半透明主题染色，内容纸面留薄主题染色并透出整页清晰壁纸。
func TestWallpaperShowsWithOpaqueMaterial(t *testing.T) {
	glassFallbackOn(t)
	assertShellWallpaperIsolation(t, "opaque", materialDefaultOpacity, false)
}

// 有系统材质的窗口（Windows 11 22H2 起）有壁纸时，也由窗口内薄染色呈现清晰壁纸；
// 系统材质处理的是窗口后面的桌面，不应遮住画在窗口里的壁纸。
func TestSystemMaterialShowsWallpaper(t *testing.T) {
	glassFallbackOn(t)
	assertShellWallpaperIsolation(t, "glass", materialDefaultOpacity, true)
}

// assertShellWallpaperIsolation 同时证明壁纸清晰可见、外壳半透明染色与整页纸面透出壁纸，
// 不能用将整窗涂实色或模糊壁纸的实现通过此测试。独立对照仍需呈现足够明显的条纹。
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
		t.Fatalf("外壳染色过重或对照无效：raw=%.0f shell=%.0f", raw, side)
	}
	if before.RGBAAt(100, 500) == img.RGBAAt(100, 500) || img.RGBAAt(100, 500).A != 255 {
		t.Fatal("外壳没有清楚呈现壁纸，或未完全覆盖背景")
	}
	for _, point := range [][2]int{{50, 500}, {150, 500}, {50, 650}, {200, 650}} {
		pixel := img.RGBAAt(point[0], point[1])
		if ratio := arcContrast(a.pal.text, style.RGB(pixel.R, pixel.G, pixel.B)); ratio < 4.5 {
			t.Fatalf("壁纸外壳的主文字对比度不足：point=%v contrast=%.2f", point, ratio)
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
	// 壁纸模式下整页纸面只保留薄主题染色并透出清晰壁纸：覆盖完整，条纹边缘仍然清晰，
	// 主文字对比度仍需达到 4.5:1。只比较原先的空白纸面像素，跳过文字与播放栏。
	blank := before.RGBAAt(860, 520)
	changed := false
	maxStep := uint8(0)
	for y := 500; y < 660; y++ {
		prev := blank
		hasPrev := false
		for x := 850; x < 1100; x++ {
			pixel := img.RGBAAt(x, y)
			if pixel.A != 255 {
				t.Fatalf("玻璃纸面未覆盖背景 (%d,%d)：alpha=%d", x, y, pixel.A)
			}
			if before.RGBAAt(x, y) != blank {
				hasPrev = false
				continue
			}
			if pixel != blank {
				changed = true
			}
			if hasPrev {
				maxStep = max(maxStep, absDiff(pixel.R, prev.R), absDiff(pixel.G, prev.G), absDiff(pixel.B, prev.B))
			}
			prev, hasPrev = pixel, true
		}
	}
	if !changed {
		t.Fatal("玻璃纸面没有透出壁纸色")
	}
	// 自定义壁纸不叠加整窗模糊，黑白条纹边缘应在纸面上保持清晰跳变。
	if maxStep < 10 {
		t.Fatalf("壁纸条纹被过度模糊：相邻像素最大跳变 %d", maxStep)
	}
	for _, point := range [][2]int{{860, 510}, {950, 600}, {1080, 650}} {
		pixel := img.RGBAAt(point[0], point[1])
		if ratio := arcContrast(a.pal.text, style.RGB(pixel.R, pixel.G, pixel.B)); ratio < 4.5 {
			t.Fatalf("玻璃纸面主文字对比度不足：point=%v contrast=%.2f", point, ratio)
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
