package app

import (
	_ "embed"
	"log"

	"github.com/egoist/mygo/ui"
)

// 界面字体随应用打包，未安装 0xProto Nerd Font 的系统也能保持同一套字形。
// 中文仍由系统字体补全。
//
//go:embed fonts/0xProtoNerdFont-Regular.ttf
var fontRegular []byte

//go:embed fonts/0xProtoNerdFont-Bold.ttf
var fontBold []byte

//go:embed fonts/0xProtoNerdFont-Italic.ttf
var fontItalic []byte

func registerFonts() {
	for _, f := range []struct {
		name string
		data []byte
	}{{"0xProtoNerdFont-Regular.ttf", fontRegular}, {"0xProtoNerdFont-Bold.ttf", fontBold}, {"0xProtoNerdFont-Italic.ttf", fontItalic}} {
		if err := ui.RegisterFont(f.data, brandFont); err != nil {
			log.Printf("lite-music: could not register %s: %v", f.name, err)
		}
	}
}
