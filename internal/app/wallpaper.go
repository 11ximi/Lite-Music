package app

import (
	"bytes"
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// wallpaperState 仅在主线程访问，序号用于丢弃清除或换图前发起的加载。
type wallpaperState struct {
	bmp  *ui.Bitmap
	busy bool
	gen  uint64
	err  string
}

const (
	wallpaperBytes  = 32 << 20
	wallpaperPixels = 32 << 20
	wallpaperEdge   = 2560
)

// pickWallpaper 可由测试替换，文件选择器不阻塞界面。
var pickWallpaper = func(a *app, got func(string)) {
	parent := a.settingsWin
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
func importWallpaper(path, dir string) (string, *ui.Bitmap, error) {
	data, err := prepareWallpaper(path)
	if err != nil {
		return "", nil, err
	}
	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		return "", nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, err
	}
	f, err := os.CreateTemp(dir, "wallpaper-*.jpg")
	if err != nil {
		return "", nil, err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", nil, err
	}
	return f.Name(), bmp, nil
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
		var err error
		stored := path
		if importing {
			stored, bmp, err = importWallpaper(path, dir)
		} else {
			var data []byte
			data, err = prepareWallpaper(path)
			if err == nil {
				bmp, err = ui.DecodeBitmap(data)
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
	a.ensureSignals()
	ui.Image(a.wallpaper.bmp).
		Fit(ui.Cover).Key("wallpaper").Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
		s.Opacity(func() float32 {
			a.sigUI.settingsRev.Get()
			return float32(max(0, min(a.settings.WallpaperOpacity, 0.5)))
		}),
	).IgnoreInput(true)
}
