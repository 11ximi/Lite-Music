package app

import (
	"bytes"
	"errors"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// wallpaperState 仅在主线程访问，序号用于丢弃清除或换图前发起的加载。
type wallpaperState struct {
	bmp     *ui.Bitmap
	tint    s.Color // 壁纸平均色，用于给中性玻璃染色提供少量协调色。
	hasTint bool
	busy    bool
	gen     uint64
	err     string
}

const (
	wallpaperBytes  = 32 << 20
	wallpaperPixels = 32 << 20
	wallpaperEdge   = 2560
)

// pickWallpaper 可由测试替换，文件选择器不阻塞界面。
var pickWallpaper = func(a *app, got func(string)) {
	parent := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  parent,
			Title:   T("Choose Wallpaper"),
			Filters: []mygo.FileFilter{{Name: T("Images"), Extensions: []string{"jpg", "jpeg", "png", "webp"}}},
		})
		a.post(func() {
			if err != nil {
				a.wallpaper.err = Tf("Couldn't load wallpaper: %s", err)
			} else if len(paths) > 0 {
				got(paths[0])
			}
		})
	}()
}

// prepareWallpaper 限制输入体积和解码像素，并只保留一张长边不超过 2560 的静态图片。
func prepareWallpaper(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, wallpaperBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > wallpaperBytes {
		return nil, errors.New(T("Wallpaper must be smaller than 32 MB"))
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || uint64(cfg.Width)*uint64(cfg.Height) > wallpaperPixels {
		return nil, errors.New(T("Wallpaper must not exceed 32 million pixels"))
	}
	img, err := decodeImage(stillCover(data))
	if err != nil {
		return nil, err
	}
	_, data, err = shrinkArt(img, min(wallpaperEdge, max(cfg.Width, cfg.Height)))
	return data, err
}

// importWallpaper 在应用目录保存副本，原图移动或删除后仍可使用。
func importWallpaper(path, dir string) (string, *ui.Bitmap, s.Color, error) {
	data, err := prepareWallpaper(path)
	if err != nil {
		return "", nil, s.Color{}, err
	}
	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		return "", nil, s.Color{}, err
	}
	tint, err := wallpaperTint(data)
	if err != nil {
		return "", nil, s.Color{}, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, s.Color{}, err
	}
	f, err := os.CreateTemp(dir, "wallpaper-*.jpg")
	if err != nil {
		return "", nil, s.Color{}, err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", nil, s.Color{}, err
	}
	return f.Name(), bmp, tint, nil
}

// wallpaperTint 取壁纸的平均色，作为中性玻璃的少量协调色；不直接调用 dominantColor，
// 避免高饱和局部色相把整窗染色。
func wallpaperTint(data []byte) (s.Color, error) {
	img, err := decodeImage(data)
	if err != nil {
		return s.Color{}, err
	}
	return wallpaperAverageColor(img), nil
}

// wallpaperAverageColor 在 24×24 缩略图上求平均色，不随原图尺寸增加开销。
// wallpaperToneDark 判断壁纸整体是否偏暗，用于让浮在壁纸上的中性表面跟随壁纸明暗，
// 而不是强制沿用应用浅色/深色外观。
func wallpaperToneDark(c s.Color) bool {
	channel := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	lum := 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
	return lum < 0.22
}

// wallpaperLightTone 报告已加载壁纸是否为亮色，浅色玻璃需要更少的白色覆盖。
func (a *app) wallpaperLightTone() bool {
	return a.wallpaper.hasTint && !wallpaperToneDark(a.wallpaper.tint)
}

func wallpaperAverageColor(img image.Image) s.Color {
	small := shrink(img, 24)
	var r, g, b uint64
	for i := 0; i < len(small.Pix); i += 4 {
		r, g, b = r+uint64(small.Pix[i]), g+uint64(small.Pix[i+1]), b+uint64(small.Pix[i+2])
	}
	n := uint64(len(small.Pix) / 4)
	if n == 0 {
		return s.RGB(0, 0, 0)
	}
	return s.RGB(uint8(r/n), uint8(g/n), uint8(b/n))
}

func (a *app) chooseWallpaper() {
	pickWallpaper(a, func(path string) { a.loadWallpaper(path, true) })
}

// loadWallpaper 失败时保留上一张壁纸；应用启动时也在后台加载。
func (a *app) loadWallpaper(path string, importing bool) {
	if path == "" {
		return
	}
	a.wallpaper.gen++
	gen := a.wallpaper.gen
	a.wallpaper.busy = true
	a.wallpaper.err = ""
	dir := userDataDir("wallpapers")
	go func() {
		var bmp *ui.Bitmap
		var tint s.Color
		var err error
		stored := path
		if importing {
			stored, bmp, tint, err = importWallpaper(path, dir)
		} else {
			var data []byte
			data, err = prepareWallpaper(path)
			if err == nil {
				bmp, err = ui.DecodeBitmap(data)
			}
			if err == nil {
				tint, err = wallpaperTint(data)
			}
		}
		a.post(func() {
			if a.wallpaper.gen != gen {
				if importing && err == nil {
					removeWallpaperCopy(stored, dir)
				}
				return
			}
			a.wallpaper.busy = false
			if err != nil {
				a.wallpaper.err = Tf("Couldn't load wallpaper: %s", err)
				return
			}
			old := a.settings.Wallpaper
			a.wallpaper.bmp = bmp
			a.wallpaper.tint = tint
			a.wallpaper.hasTint = true
			a.settings.Wallpaper = stored
			if importing {
				a.changed()
				if old != stored {
					removeWallpaperCopy(old, dir)
				}
			}
		})
	}()
}

// removeWallpaperCopy 只移除本应用生成的副本，不能删除用户的原始图片。
func removeWallpaperCopy(path, dir string) {
	if filepath.Dir(path) == dir && filepath.Ext(path) == ".jpg" && strings.HasPrefix(filepath.Base(path), "wallpaper-") {
		os.Remove(path)
	}
}

func (a *app) clearWallpaper() {
	a.wallpaper.gen++
	a.wallpaper.busy = false
	a.wallpaper.bmp = nil
	a.wallpaper.tint = s.Color{}
	a.wallpaper.hasTint = false
	a.wallpaper.err = ""
	old := a.settings.Wallpaper
	a.settings.Wallpaper = ""
	a.changed()
	removeWallpaperCopy(old, userDataDir("wallpapers"))
}

// wallpaperBackground 每帧仅合成一张静态位图，不主动请求动画帧。
func (a *app) wallpaperBackground() {
	if a.wallpaper.bmp == nil {
		return
	}
	ui.Image(a.wallpaper.bmp).
		Fit(ui.Cover).Key("wallpaper").Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
	).IgnoreInput(true)
}
