package app

import (
	_ "embed"

	"github.com/11ximi/lite-ui/setupui"
)

// 安装器使用与主程序相同的应用图标；内嵌 256px 版本并复用 lite-ui/setupui.BrandBitmapIcon 懒解码。
//
//go:embed tray/app-icon.png
var setupIconPNG []byte

var setupAppIcon = setupui.BrandBitmapIcon(setupIconPNG, "music")
