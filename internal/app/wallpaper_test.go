package app

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func wallpaperFile(t *testing.T, width, height int) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "original.png")
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// 设置 MM_FRAMES 后保存壁纸主界面、设置模态即时预览与关闭确认，用于人工检查覆盖和控件布局。
func TestWallpaperFrames(t *testing.T) {
	dir := framesDir(t)
	windowMaterialOn(t)
	glassFallbackOn(t)
	a := newTestApp()
	a.wallpaper.bmp = ui.NewBitmap(coverImage(s.RGB(15, 90, 160), s.RGB(230, 130, 70)))
	a.settings.Wallpaper = "preview.jpg"
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	saveFrame(t, dir, "wallpaper-main.png", tt.Image())
	a.requestMainClose()
	settled(tt)
	saveFrame(t, dir, "close-main.png", tt.Image())
	standalone := newTester(t, a.settingsView, 640, 640)
	settled(standalone)
	saveFrame(t, dir, "wallpaper-settings.png", standalone.Image())

	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		main := shellTestApp(t)
		main.settings.Wallpaper = "preview.jpg"
		main.wallpaper.bmp = ui.NewBitmap(glassTexture())
		main.wallpaper.tint, main.wallpaper.hasTint = s.RGB(72, 88, 124), true
		mt := newTesterWith(t, main.view, 1180, 780, ui.TesterOptions{Dark: dark})
		mt.SetVibrancy(true)
		settled(mt)
		saveFrame(t, dir, "wallpaper-page-"+theme+".png", mt.Image())

		modal := shellTestApp(t)
		modal.settings.Wallpaper = "preview.jpg"
		modal.wallpaper.bmp = ui.NewBitmap(glassTexture())
		modal.wallpaper.tint, modal.wallpaper.hasTint = s.RGB(72, 88, 124), true
		modal.settingsOpen = true
		modal.settingsPage = "general"
		modal.settingsQuery = "Wallpaper"
		st := newTesterWith(t, modal.view, 1180, 780, ui.TesterOptions{Dark: dark})
		st.SetVibrancy(true)
		settled(st)
		saveFrame(t, dir, "wallpaper-modal-"+theme+".png", st.Image())
	}
}

// 选择壁纸后保存副本，原图删除后可恢复，移除操作只删除应用副本。
func TestWallpaperChooseAndRemove(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	path := wallpaperFile(t, 40, 20)
	real := pickWallpaper
	defer func() { pickWallpaper = real }()
	pickWallpaper = func(_ *app, got func(string)) { got(path) }
	a.settingsQuery = "Wallpaper"
	tt := newTester(t, a.settingsView, 1100, 780)
	settled(tt)
	if err := tt.Click("Choose Wallpaper"); err != nil {
		t.Fatal(err)
	}
	runPost(t, ch)
	stored := a.settings.Wallpaper
	if a.wallpaper.bmp == nil || !a.wallpaper.hasTint || stored == "" || stored == path {
		t.Fatal("未导入独立壁纸副本或缺少平均色")
	}
	defer os.Remove(stored)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	a.wallpaper.bmp = nil
	a.loadWallpaper(stored, false)
	runPost(t, ch)
	if a.wallpaper.bmp == nil {
		t.Fatalf("删除原图后无法恢复：%s", a.wallpaper.err)
	}
	before := a.wallpaper.bmp
	a.loadWallpaper(filepath.Join(t.TempDir(), "missing.png"), true)
	runPost(t, ch)
	if a.wallpaper.bmp != before || a.settings.Wallpaper != stored || a.wallpaper.err == "" {
		t.Fatal("加载失败没有保留上一张壁纸")
	}
	settled(tt)
	if err := tt.Click("Remove Wallpaper"); err != nil {
		t.Fatal(err)
	}
	if a.wallpaper.bmp != nil || a.wallpaper.hasTint || a.settings.Wallpaper != "" {
		t.Fatal("移除后仍有壁纸")
	}
	if _, err := os.Stat(stored); !os.IsNotExist(err) {
		t.Fatalf("应用副本未移除：%v", err)
	}
}

// 默认可见度下壁纸也应让外壳明显带上照片色相，而不是被玻璃染色洗成主题纯色。
func TestWallpaperShowsThroughShellByDefault(t *testing.T) {
	windowMaterialOn(t)
	glassFallbackOn(t)
	a := newTestApp()
	a.settings.WindowMaterial = "glass"
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	before := tt.Image().RGBAAt(100, 400)
	a.wallpaper.bmp = ui.NewBitmap(coverImage(s.RGB(20, 60, 200), s.RGB(20, 60, 200)))
	a.settings.Wallpaper = "preview.jpg"
	a.modelChanged()
	settled(tt)
	after := tt.Image().RGBAAt(100, 400)
	if after.A != 255 {
		t.Fatalf("壁纸外壳未覆盖窗口：alpha=%d", after.A)
	}
	beforeBlue := int(before.B) - int(before.R)
	afterBlue := int(after.B) - int(after.R)
	if afterBlue < beforeBlue+12 {
		t.Fatalf("壁纸色相未透出外壳：before=%v after=%v", before, after)
	}
}

// 调整壁纸可见度会更新并保存设置，键盘操作也受可见度上限约束。
func TestWallpaperVisibilityInput(t *testing.T) {
	a := newTestApp()
	a.settings.Wallpaper = "wallpaper.jpg"
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsQuery = "Wallpaper Visibility"
	tt := newTester(t, a.settingsView, 900, 700)
	settled(tt)
	if err := tt.Click("Adjust Wallpaper Visibility"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	if a.settings.WallpaperOpacity != wallpaperMaxOpacity {
		t.Fatalf("可见度未更新：%v", a.settings.WallpaperOpacity)
	}
	data, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.WallpaperOpacity != wallpaperMaxOpacity || saved.Wallpaper != a.settings.Wallpaper {
		t.Fatalf("可见度未保存或改变了图片：%+v", saved)
	}
}

// 清除时丢弃尚未返回的加载，避免壁纸在移除后重新出现。
func TestWallpaperClearDuringLoad(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	path := wallpaperFile(t, 16, 16)
	a.loadWallpaper(path, true)
	a.clearWallpaper()
	runPost(t, ch)
	if a.wallpaper.bmp != nil || a.settings.Wallpaper != "" || a.wallpaper.busy {
		t.Fatal("过期加载覆盖了清除操作")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("用户原图被删除：%v", err)
	}
}

// 壁纸导入限制长边、文件体积和像素数，损坏文件不能替换当前背景。
func TestWallpaperDecodeLimits(t *testing.T) {
	path := wallpaperFile(t, 2600, 20)
	data, err := prepareWallpaper(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != wallpaperEdge || cfg.Height < 1 {
		t.Fatalf("图片没有缩小：%+v", cfg)
	}
	f, err := os.Create(filepath.Join(t.TempDir(), "large.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(wallpaperBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err := prepareWallpaper(f.Name()); err == nil {
		t.Fatal("接受了超大文件")
	}
	// 只改 PNG 头即可验证在分配像素内存前拒绝解码炸弹。
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint32(data[16:20], 100000)
	binary.BigEndian.PutUint32(data[20:24], 100000)
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareWallpaper(path); err == nil {
		t.Fatal("接受了超大像素图片")
	}
	if err := os.WriteFile(path, []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareWallpaper(path); err == nil {
		t.Fatal("接受了损坏图片")
	}
}

// 自定义壁纸铺满整窗，默认可见度下侧栏与内容纸面都明显带出壁纸色相。
func TestWallpaperFillsWholePageWithGlass(t *testing.T) {
	windowMaterialOn(t)
	glassFallbackOn(t)
	a := shellTestApp(t)
	a.settings.WallpaperOpacity = wallpaperDefaultOpacity
	tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{})
	tt.SetVibrancy(true)
	settled(tt)
	before := tt.Image()
	a.wallpaper.bmp = ui.NewBitmap(coverImage(s.RGB(20, 60, 200), s.RGB(20, 60, 200)))
	a.settings.Wallpaper = "preview.jpg"
	a.modelChanged()
	settled(tt)
	after := tt.Image()
	regions := []struct {
		name           string
		x0, y0, x1, y1 int
	}{
		{"sidebar", 20, 400, 210, 650},
		{"content", 520, 450, 1140, 630},
	}
	for _, region := range regions {
		beforeBlue, afterBlue := 0, 0
		n := 0
		for y := region.y0; y < region.y1; y++ {
			for x := region.x0; x < region.x1; x++ {
				b := before.RGBAAt(x, y)
				a := after.RGBAAt(x, y)
				beforeBlue += int(b.B) - int(b.R)
				afterBlue += int(a.B) - int(a.R)
				n++
			}
		}
		if delta := afterBlue/n - beforeBlue/n; delta < 12 {
			t.Fatalf("%s wallpaper tint too weak: delta=%d", region.name, delta)
		}
	}
}

// 设置模态中选图后立即透出整窗壁纸，不需要关闭设置再查看。
func TestWallpaperChooseShowsImmediatelyInSettings(t *testing.T) {
	windowMaterialOn(t)
	glassFallbackOn(t)
	a := shellTestApp(t)
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	path := filepath.Join(t.TempDir(), "blue.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, coverImage(s.RGB(20, 60, 200), s.RGB(20, 60, 200))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	realPick := pickWallpaper
	defer func() { pickWallpaper = realPick }()
	pickWallpaper = func(_ *app, got func(string)) { got(path) }
	a.settingsOpen = true
	a.settingsPage = "general"
	a.settingsQuery = "Wallpaper"
	ch := posts(a)
	tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{})
	tt.SetVibrancy(true)
	settled(tt)
	panel, ok := tt.AccessByRole(ui.RoleDialog, T("Settings"))
	if !ok {
		t.Fatalf("settings dialog missing: %q", tt.Texts())
	}
	insideX, insideY := int(panel.Bounds.X+panel.Bounds.W*0.7), int(panel.Bounds.Y+panel.Bounds.H*0.75)
	beforeSR, beforeSG, beforeSB := pixelAt(tt.Image(), 100, 500)
	beforePR, beforePG, beforePB := pixelAt(tt.Image(), insideX, insideY)
	if err := tt.Click("Choose Wallpaper"); err != nil {
		t.Fatal(err)
	}
	until(t, ch, func() bool { return a.wallpaper.bmp != nil })
	settled(tt)
	stored := a.settings.Wallpaper
	if stored == "" {
		t.Fatal("wallpaper was not stored")
	}
	defer os.Remove(stored)
	img := tt.Image()
	afterSR, afterSG, afterSB := pixelAt(img, 100, 500)
	afterPR, afterPG, afterPB := pixelAt(img, insideX, insideY)
	if colorDistance(s.RGB(afterSR, afterSG, afterSB), s.RGB(beforeSR, beforeSG, beforeSB)) < 8 {
		t.Fatalf("sidebar did not repaint for chosen wallpaper: %d,%d,%d -> %d,%d,%d", beforeSR, beforeSG, beforeSB, afterSR, afterSG, afterSB)
	}
	if colorDistance(s.RGB(afterPR, afterPG, afterPB), s.RGB(beforePR, beforePG, beforePB)) < 3 {
		t.Fatalf("settings panel did not show chosen wallpaper: %d,%d,%d -> %d,%d,%d", beforePR, beforePG, beforePB, afterPR, afterPG, afterPB)
	}
}

// 壁纸均色只作为中性表面的少量协调色：深色玻璃不能沿用青蓝侧栏色，
// 浅色纸面与卡片也不能被铺成耀眼纯白。
func TestWallpaperTintNeutralizesGlassAndGlare(t *testing.T) {
	windowMaterialOn(t)
	glassFallbackOn(t)
	tint := s.RGB(45, 25, 55)
	load := func(dark bool) *app {
		a := shellTestApp(t)
		a.wallpaper.bmp = ui.NewBitmap(coverImage(s.RGB(45, 25, 55), s.RGB(45, 25, 55)))
		a.wallpaper.tint, a.wallpaper.hasTint = tint, true
		a.settings.Wallpaper = "preview.jpg"
		tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
		tt.SetVibrancy(true)
		settled(tt)
		return a
	}
	dark := load(true)
	wash := dark.pal.wallpaperWash()
	if cast := int(wash.B) - int(wash.R); cast > 10 {
		t.Fatalf("dark wallpaper glass still blue-shifted: %v cast=%d", wash, cast)
	}
	light := load(false)
	if !light.pal.dark {
		t.Fatal("dark wallpaper did not switch light-mode glass to dark tone")
	}
	paper := light.pal.paper()
	if paper.R > 240 || paper.G > 240 || paper.B > 240 {
		t.Fatalf("light wallpaper paper is glaring white: %v", paper)
	}
	raised := light.pal.raised
	if raised.R == 255 && raised.G == 255 && raised.B == 255 {
		t.Fatalf("light wallpaper cards stayed pure white: %v", raised)
	}
	// 反向：深色模式配亮色壁纸时玻璃跟随壁纸切到浅色，而不是继续铺深色。
	bright := shellTestApp(t)
	bright.wallpaper.bmp = ui.NewBitmap(coverImage(s.RGB(238, 232, 224), s.RGB(238, 232, 224)))
	bright.wallpaper.tint, bright.wallpaper.hasTint = s.RGB(238, 232, 224), true
	bright.settings.Wallpaper = "preview.jpg"
	bt := newTesterWith(t, bright.view, 880, 580, ui.TesterOptions{Dark: true})
	bt.SetVibrancy(true)
	settled(bt)
	if bright.pal.dark {
		t.Fatal("bright wallpaper did not switch dark-mode glass to light tone")
	}
	if bright.pal.contentPaper().A > 32 {
		t.Fatalf("bright wallpaper paper still too opaque: alpha=%d", bright.pal.contentPaper().A)
	}
}
