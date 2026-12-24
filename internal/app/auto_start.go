package app

import (
	"os"
	"runtime"

	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/setup"
)

// 安装器与设置页共用同一套开机自启注册表读写；测试可替换这些入口以覆盖 UI。
var (
	autoStartSupported    = runtime.GOOS == "windows"
	autoStartEnabledFn    = setup.AutoStartEnabled
	autoStartSetFn        = setup.SetAutoStart
	autoStartExecutableFn = os.Executable
)

// settingsAutoStart 绘制 General > Behavior 里的开机自启开关。
func (a *app) settingsAutoStart(pal *ui.Signal[palette]) {
	if !autoStartSupported {
		return
	}
	a.settingsSwitch(pal, "auto-start", T("Start with Windows"), func() bool {
		return autoStartEnabledFn()
	}, nil, func(on bool) {
		exe, err := autoStartExecutableFn()
		if err == nil {
			err = autoStartSetFn(exe, on)
		}
		if err != nil {
			a.showSettingsToast(i18n.Tf("Couldn't change startup: %s", err), true)
			// 开关先切到了目标状态；写入失败后刷新模型让它回到注册表实际状态。
			a.modelChanged()
		}
	})
}
