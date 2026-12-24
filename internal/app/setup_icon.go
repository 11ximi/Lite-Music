package app

import (
	_ "embed"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 安装器使用与主程序相同的应用图标；内嵌 256px 版本避免打包资源路径依赖。
//
//go:embed tray/app-icon.png
var setupIconPNG []byte

var setupIconBitmap = sync.OnceValue(func() *ui.Bitmap {
	bmp, err := ui.DecodeBitmapScaled(setupIconPNG, 256)
	if err != nil {
		return nil
	}
	return bmp
})

func setupAppIcon(size float32) ui.Element {
	if bmp := setupIconBitmap(); bmp != nil {
		return ui.Image(bmp).Fit(ui.Cover).Style(
			s.Width(size), s.Height(size), s.Radius(size*0.22), s.NoShrink(true),
		)
	}
	return ui.Icon(iconNote).Style(s.Width(size*0.55), s.Height(size*0.55), s.NoShrink(true))
}
