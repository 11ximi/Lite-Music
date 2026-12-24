package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/11ximi/lite-kit/platform"
	"github.com/egoist/mygo"

	"github.com/11ximi/lite-music/internal/app"
	"github.com/11ximi/lite-music/internal/setup"
)

func hasMinimizedFlag(args []string) bool {
	for _, a := range args {
		if strings.EqualFold(strings.TrimSpace(a), platform.DefaultSilentFlag) {
			return true
		}
	}
	return false
}

func main() {
	// 内部程序名为 LiteMusic；运行时显示名与数据目录使用带空格的 Lite Music，
	// 与 LiteWsl / "Lite WSL" 的命名方式一致。开发构建保留 " Dev" 后缀以隔离数据。
	name := "Lite Music"
	if strings.HasSuffix(mygo.App.Name(), " Dev") {
		name += " Dev"
	}
	mygo.App.SetName(name)
	// 安装器与卸载器只在显式参数下进入，正常启动不承担任何额外开销。
	// 安装目录里的 Uninstall.exe 是主程序副本，按文件名直接进入卸载界面。
	args := os.Args[1:]
	if setup.IsUninstallerName(os.Args[0]) {
		args = append([]string{"--uninstall"}, args...)
	}
	if opts, ok, err := setup.Parse(args); ok || err != nil {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if err := runSetupMode(opts); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := app.RunWithOptions(app.RunOptions{Minimized: hasMinimizedFlag(args)}); err != nil {
		log.Fatal(err)
	}
}

// runSetupMode 分发静默安装、图形安装器、图形卸载器与后台卸载清理进程。
func runSetupMode(opts setup.Options) error {
	setup.SetVersion(app.Version())
	switch opts.Mode {
	case setup.ModeInstall:
		if opts.Silent {
			eng := setup.New(nil)
			if strings.TrimSpace(opts.Dir) == "" {
				opts.Dir = eng.DefaultDir()
			}
			return eng.Install(opts, nil)
		}
		return app.RunSetup(opts)
	case setup.ModeUninstall:
		if opts.Silent {
			eng := setup.New(nil)
			if strings.TrimSpace(opts.Dir) == "" {
				opts.Dir = eng.DefaultDir()
			}
			return eng.HandOffUninstall(opts)
		}
		return app.RunUninstall(opts)
	case setup.ModeUninstallWorker:
		return setup.RunWorker(opts)
	default:
		return nil
	}
}
