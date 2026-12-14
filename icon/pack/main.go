// Command pack 从 resources/icon.png 生成 Windows 快捷方式用的 resources/app.ico。
//
// 从仓库根目录执行：
//
//	go run ./icon/pack
//
// 生成的 .ico 已提交；internal/appicon 的测试会在图标或尺寸变化时提醒重新生成。
package main

import (
	"flag"
	"log"
	"os"

	"github.com/YisuCoder/Lite-Music/internal/appicon"
)

func main() {
	in := flag.String("in", "resources/icon.png", "the app's PNG icon")
	out := flag.String("o", "resources/app.ico", "where to write the .ico")
	flag.Parse()
	src, err := os.ReadFile(*in)
	if err != nil {
		log.Fatal(err)
	}
	ico, err := appicon.ICO(src)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, ico, 0o644); err != nil {
		log.Fatal(err)
	}
}
