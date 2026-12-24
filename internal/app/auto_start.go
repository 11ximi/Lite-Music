package app

import (
	"os"
	"runtime"

	"github.com/11ximi/lite-ui/startupui"
	litetokens "github.com/11ximi/lite-ui/tokens"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/setup"
)

// 安装器与设置页共用同一套开机自启与静默启动注册表读写；测试可替换这些入口以覆盖 UI。
var (
	autoStartSupported    = runtime.GOOS == "windows"
	autoStartReadFn       = setup.ReadAutoStart
	autoStartEnabledFn    = func() bool { en, _ := autoStartReadFn(); return en }
	autoStartSetSilentFn  = setup.SetAutoStartWithSilent
	autoStartSetFn        = func(exe string, on bool) error { return autoStartSetSilentFn(exe, on, false) }
	autoStartExecutableFn = os.Executable
)

func currentAutoStartState() (enabled, silent bool) {
	en := autoStartEnabledFn()
	if !en {
		return false, false
	}
	_, sil := autoStartReadFn()
	return true, sil
}

// settingsStartupBlock 复用 lite-ui/startupui 渲染「开机自动启动 + 静默启动」联动行，
// 点击即刻写入 Windows Run 注册表，失败时自动回滚开关并弹出错误提示。
func (a *app) settingsStartupBlock(pal *ui.Signal[palette]) {
	if !autoStartSupported {
		return
	}
	p := ui.Untrack(func() palette { return pal.Get() })
	d := litetokens.ForMode(a.settings.Appearance, p.dark, a.settings.AccentColor)
	startupui.Rows(startupui.Config{
		Tokens:       d,
		Lang:         i18n.Language(),
		StartupTitle: T("Start with Windows"),
		StartupDesc:  T("Open Lite Music when you sign in"),
		StartupKey:   "auto-start",
		SilentTitle:  T("Start minimized"),
		SilentDesc:   T("Stay in the system tray without opening the main window"),
		SilentKey:    "auto-start-silent",
		Enabled: func() bool {
			en, _ := currentAutoStartState()
			return en
		},
		Silent: func() bool {
			_, sil := currentAutoStartState()
			return sil
		},
		Watch: func() uint64 { return a.watchModel() },
		OnChange: func(enabled, silent bool) error {
			exe, err := autoStartExecutableFn()
			if err != nil {
				return err
			}
			if enabled && silent {
				return autoStartSetSilentFn(exe, true, true)
			}
			return autoStartSetFn(exe, enabled)
		},
		OnError: func(err error) {
			a.showSettingsToast(i18n.Tf("Couldn't change startup: %s", err), true)
			a.modelChanged()
		},
	})
}
