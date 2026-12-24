package app

import (
	"context"
	"errors"

	kittheme "github.com/11ximi/lite-kit/theme"
	"github.com/11ximi/lite-ui/setupui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/setup"
)

// setupEngine 隔离图形界面与真实安装引擎，测试可注入同步实现。
type setupEngine interface {
	DefaultDir() string
	IsInstalled(dir string) bool
	ReadAutoStart() (enabled, silent bool)
	Install(setup.Options, func(setup.Progress)) error
	Uninstall(setup.Options, func(setup.Progress)) error
	HandOffUninstall(setup.Options) error
	Launch(exe, dir string) error
}

type engineAdapter struct{ eng *setup.Engine }

func (a engineAdapter) DefaultDir() string          { return a.eng.DefaultDir() }
func (a engineAdapter) IsInstalled(dir string) bool { return setup.IsInstalled(dir) }
func (a engineAdapter) ReadAutoStart() (bool, bool) { return setup.ReadAutoStart() }
func (a engineAdapter) Install(o setup.Options, fn func(setup.Progress)) error {
	return a.eng.Install(o, fn)
}
func (a engineAdapter) Uninstall(o setup.Options, fn func(setup.Progress)) error {
	return a.eng.Uninstall(o, fn)
}
func (a engineAdapter) HandOffUninstall(o setup.Options) error { return a.eng.HandOffUninstall(o) }
func (a engineAdapter) Launch(exe, dir string) error           { return a.eng.Sys.Launch(exe, dir) }

// musicSetupEngine 桥接 setupEngine 到共享的 lite-ui/setupui.Engine。
type musicSetupEngine struct {
	eng setupEngine
}

func (e musicSetupEngine) DefaultDir() string          { return e.eng.DefaultDir() }
func (e musicSetupEngine) IsInstalled(dir string) bool { return e.eng.IsInstalled(dir) }
func (e musicSetupEngine) ReadAutoStart() (bool, bool) { return e.eng.ReadAutoStart() }
func (e musicSetupEngine) Install(_ context.Context, opts setup.Options, progress func(setup.Progress)) error {
	return e.eng.Install(opts, progress)
}
func (e musicSetupEngine) Uninstall(_ context.Context, opts setup.Options, progress func(setup.Progress)) error {
	return e.eng.Uninstall(opts, progress)
}
func (e musicSetupEngine) HandOffUninstall(_ context.Context, opts setup.Options) error {
	return e.eng.HandOffUninstall(opts)
}
func (e musicSetupEngine) Launch(exe, dir string) error {
	return e.eng.Launch(exe, dir)
}

func localizedSetupText(key string) setupui.LocalizedText {
	return setupui.LocalizedText{
		EN: i18n.Translate(i18n.English, key),
		ZH: i18n.Translate(i18n.Chinese, key),
	}
}

func buildSetupUIConfig(opts setup.Options, eng setupEngine, cfg settings) setupui.Config {
	if eng == nil {
		eng = engineAdapter{setup.New(nil)}
	}
	lang := i18n.Language()
	if lang == "" {
		lang = i18n.Resolve(cfg.Language, systemLanguages())
	}
	return setupui.Config{
		AppName:             setup.DisplayName,
		AppExeName:          setup.AppExeName,
		InstallDirName:      setup.InstallDirName,
		Version:             appVersion(),
		FallbackIcon:        "music",
		BrandIcon:           setupAppIcon,
		Appearance:          cfg.Appearance,
		AccentHex:           cfg.AccentColor,
		UIFont:              kittheme.AlwaysFallbackUIFontStack(cfg.InterfaceFont),
		Lang:                lang,
		Options:             opts,
		Engine:              musicSetupEngine{eng: eng},
		ShowRemoveData:      true,
		SupportsSilentStart: true,
		UseHandOffUninstall: true,
		UpgradeSubtitle:     localizedSetupText(i18n.N("Your music, playlists, and settings stay untouched.")),
		UninstallSubtitle:   localizedSetupText(i18n.N("This removes Lite Music and its shortcuts. Your music files are never deleted.")),
		RemoveDataTitle:     localizedSetupText(i18n.N("Also delete settings and cache")),
		RemoveDataSubtitle:  localizedSetupText(i18n.N("Removes saved sign-ins and local cache.")),
		OnLanguageChange: func(next string) {
			i18n.SetLanguage(next)
		},
		FormatError: func(err error, lang string) string {
			var running *setup.ErrProcessesRunning
			if errors.As(err, &running) {
				return i18n.Translate(lang, i18n.N("Lite Music is running. Close it, then try again."))
			}
			return ""
		},
	}
}

// runSetupWindow 启动由 lite-ui/setupui 驱动的统一原生安装或卸载窗口。
func runSetupWindow(opts setup.Options) error {
	st := loadSettings()
	i18n.SetLanguage(i18n.Resolve(st.Language, systemLanguages()))
	cfg := buildSetupUIConfig(opts, nil, st)
	return setupui.RunWindow(cfg)
}

// RunSetup 显示原生图形安装器。
func RunSetup(opts setup.Options) error {
	opts.Mode = setup.ModeInstall
	setup.SetVersion(appVersion())
	return runSetupWindow(opts)
}

// RunUninstall 显示原生图形卸载器。
func RunUninstall(opts setup.Options) error {
	opts.Mode = setup.ModeUninstall
	return runSetupWindow(opts)
}
