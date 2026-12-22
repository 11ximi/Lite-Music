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

// 设置 MM_FRAMES 后保存窄窗口的壁纸、关闭确认与设置页面，用于人工检查覆盖和控件布局。
func TestWallpaperFrames(t *testing.T) {
	dir := framesDir(t)
	a := newTestApp()
	a.wallpaper.bmp = ui.NewBitmap(coverImage(s.RGB(15, 90, 160), s.RGB(230, 130, 70)))
	a.settings.Wallpaper = "preview.jpg"
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	saveFrame(t, dir, "wallpaper-main.png", tt.Image())
	a.requestMainClose()
	settled(tt)
	saveFrame(t, dir, "close-main.png", tt.Image())
	settings := newTester(t, a.settingsView, 640, 640)
	settled(settings)
	saveFrame(t, dir, "wallpaper-settings.png", settings.Image())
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
	if a.wallpaper.bmp == nil || stored == "" || stored == path {
		t.Fatal("未导入独立壁纸副本")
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
	if a.wallpaper.bmp != nil || a.settings.Wallpaper != "" {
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
	if a.settings.WallpaperOpacity != 0.5 {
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
	if saved.WallpaperOpacity != 0.5 || saved.Wallpaper != a.settings.Wallpaper {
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
