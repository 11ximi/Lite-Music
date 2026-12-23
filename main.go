package main

import (
	"log"
	"strings"

	"github.com/egoist/mygo"

	"github.com/11ximi/lite-music/internal/app"
)

func main() {
	// 内部程序名为 LiteMusic；运行时显示名与数据目录使用带空格的 Lite Music，
	// 与 LiteWsl / "Lite WSL" 的命名方式一致。开发构建保留 " Dev" 后缀以隔离数据。
	name := "Lite Music"
	if strings.HasSuffix(mygo.App.Name(), " Dev") {
		name += " Dev"
	}
	mygo.App.SetName(name)
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
