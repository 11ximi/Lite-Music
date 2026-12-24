package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/setup"
)

const (
	setupWindowWidth  = 560
	setupWindowHeight = 480
)

type setupStage int

const (
	setupStageReady setupStage = iota
	setupStageBusy
	setupStageDone
)

// setupEngine 隔离图形界面与真实安装引擎，测试可注入同步实现。
type setupEngine interface {
	DefaultDir() string
	Install(setup.Options, func(setup.Progress)) error
	Uninstall(setup.Options, func(setup.Progress)) error
	HandOffUninstall(setup.Options) error
	Launch(exe, dir string) error
}

type engineAdapter struct{ eng *setup.Engine }

func (a engineAdapter) DefaultDir() string { return a.eng.DefaultDir() }
func (a engineAdapter) Install(o setup.Options, fn func(setup.Progress)) error {
	return a.eng.Install(o, fn)
}
func (a engineAdapter) Uninstall(o setup.Options, fn func(setup.Progress)) error {
	return a.eng.Uninstall(o, fn)
}
func (a engineAdapter) HandOffUninstall(o setup.Options) error { return a.eng.HandOffUninstall(o) }
func (a engineAdapter) Launch(exe, dir string) error           { return a.eng.Sys.Launch(exe, dir) }

// setupUI 是安装器与卸载器共用的紧凑原生窗口状态。
type setupUI struct {
	opts     setup.Options
	eng      setupEngine
	settings settings
	themeApp *app

	win     *mygo.Window
	ctx     *ui.Context
	dir     string
	upgrade bool

	stage  setupStage
	busy   bool
	errMsg string
	closed bool

	rev          *ui.Signal[uint64]
	progress     *ui.Signal[float64]
	progressText *ui.Signal[string]
	theme        *ui.Signal[*ui.Theme]
	pal          *ui.Signal[palette]
	desktop      *ui.Signal[bool]
	startMenu    *ui.Signal[bool]
	autoStart    *ui.Signal[bool]
	removeData   *ui.Signal[bool]
	launch       *ui.Signal[bool]

	// 以下回调可由测试替换，生产环境使用系统对话框、窗口退出与真实文件系统检查。
	closeFn          func()
	post             func(func())
	pickDir          func(done func(string, error))
	isInstalled      func(string) bool
	autoStartEnabled func() bool
	runAsync         func(func())
	quit             func()
}

func newSetupUI(opts setup.Options, eng setupEngine) *setupUI {
	if eng == nil {
		eng = engineAdapter{setup.New(nil)}
	}
	u := &setupUI{
		opts:         opts,
		eng:          eng,
		dir:          strings.TrimSpace(opts.Dir),
		rev:          ui.NewSignal(uint64(0)),
		progress:     ui.NewSignal(float64(0)),
		progressText: ui.NewSignal(""),
		desktop:      ui.NewSignal(opts.Desktop),
		startMenu:    ui.NewSignal(opts.StartMenu),
		autoStart:    ui.NewSignal(opts.AutoStart),
		removeData:   ui.NewSignal(opts.RemoveUserData),
		launch:       ui.NewSignal(true),
	}
	if !opts.DesktopSet && opts.Mode != setup.ModeInstall {
		u.desktop.Set(true)
	}
	if opts.Mode == setup.ModeInstall {
		if !opts.DesktopSet {
			u.desktop.Set(true)
		}
		if !opts.StartMenuSet {
			u.startMenu.Set(true)
		}
	}
	u.isInstalled = setup.IsInstalled
	u.autoStartEnabled = setup.AutoStartEnabled
	u.runAsync = func(fn func()) { go fn() }
	u.post = func(fn func()) {
		if u.ctx != nil {
			u.ctx.Post(fn)
			return
		}
		fn()
	}
	u.closeFn = func() {
		if u.quit != nil {
			u.quit()
			return
		}
		mygo.App.Quit()
	}
	u.pickDir = func(done func(string, error)) {
		parent := u.win
		title := i18n.T("Choose Install Location")
		start := u.dir
		go func() {
			dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:      parent,
				Title:       title,
				DefaultPath: start,
				Directory:   true,
			})
			dir := ""
			if len(dirs) > 0 {
				dir = dirs[0]
			}
			u.post(func() { done(dir, err) })
		}()
	}
	u.themeApp = &app{settings: defaultSettings()}
	return u
}

// refreshInstallState 在启动或改目录后更新“全新安装/升级”判断。
func (u *setupUI) refreshInstallState() {
	u.upgrade = u.isInstalled != nil && u.isInstalled(u.dir)
}

// initAutoStart 在升级时沿用现有开机自启状态；全新安装默认关闭。
func (u *setupUI) initAutoStart() {
	if u.opts.AutoStartSet {
		u.autoStart.Set(u.opts.AutoStart)
		return
	}
	u.autoStart.Set(u.upgrade && u.autoStartEnabled != nil && u.autoStartEnabled())
}

func (u *setupUI) bump() {
	u.rev.Set(u.rev.Peek() + 1)
}

func (u *setupUI) setError(msg string) {
	u.errMsg = msg
	u.bump()
}

func setupErrorMessage(err error) string {
	var running *setup.ErrProcessesRunning
	switch {
	case errors.As(err, &running):
		return i18n.T("Lite Music is running. Close it, then try again.")
	case errors.Is(err, setup.ErrInvalidDir):
		return i18n.T("Choose a valid install folder.")
	case errors.Is(err, setup.ErrNotInstalled):
		return i18n.T("Lite Music isn't installed in this folder.")
	default:
		return err.Error()
	}
}

func (u *setupUI) startInstall() {
	if u.busy {
		return
	}
	dir, err := setup.ResolveInstallDir(u.dir)
	if err != nil {
		u.setError(i18n.T("Choose a valid install folder."))
		return
	}
	u.dir = dir
	u.errMsg = ""
	u.busy = true
	u.stage = setupStageBusy
	u.progress.Set(0)
	u.progressText.Set(i18n.T("Copying files…"))
	u.bump()
	opts := setup.Options{
		Mode:         setup.ModeInstall,
		Source:       u.opts.Source,
		Dir:          dir,
		Desktop:      u.desktop.Peek(),
		DesktopSet:   true,
		StartMenu:    u.startMenu.Peek(),
		StartMenuSet: true,
		AutoStart:    u.autoStart.Peek(),
		AutoStartSet: true,
	}
	u.runAsync(func() {
		err := u.eng.Install(opts, func(p setup.Progress) {
			frac := p.Fraction
			if frac < 0 {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			u.post(func() {
				u.progress.Set(frac)
			})
		})
		u.post(func() { u.finishInstall(err) })
	})
}

func (u *setupUI) finishInstall(err error) {
	u.busy = false
	if err != nil {
		u.stage = setupStageReady
		u.errMsg = setupErrorMessage(err)
		u.bump()
		return
	}
	u.progress.Set(1)
	u.stage = setupStageDone
	u.errMsg = ""
	u.bump()
}

func (u *setupUI) startUninstall() {
	if u.busy {
		return
	}
	dir, err := setup.ValidateInstallDir(u.dir)
	if err != nil {
		u.setError(i18n.T("Choose a valid install folder."))
		return
	}
	u.dir = dir
	u.errMsg = ""
	u.busy = true
	u.stage = setupStageBusy
	u.progress.Set(-1)
	u.progressText.Set(i18n.T("Removing Lite Music…"))
	u.bump()
	opts := setup.Options{
		Mode:           setup.ModeUninstall,
		Dir:            dir,
		Silent:         u.opts.Silent,
		RemoveUserData: u.removeData.Peek(),
	}
	u.runAsync(func() {
		err := u.eng.HandOffUninstall(opts)
		u.post(func() {
			if err != nil {
				u.busy = false
				u.stage = setupStageReady
				u.errMsg = setupErrorMessage(err)
				u.bump()
				return
			}
			u.closeWindow()
		})
	})
}

func (u *setupUI) finish() {
	if u.busy {
		return
	}
	if !u.launch.Peek() {
		u.closeWindow()
		return
	}
	dir := u.dir
	exe := filepath.Join(dir, setup.AppExeName)
	u.busy = true
	u.bump()
	u.runAsync(func() {
		err := u.eng.Launch(exe, dir)
		u.post(func() {
			u.busy = false
			if err != nil {
				u.errMsg = i18n.Tf("Couldn't launch Lite Music: %s", err)
				u.bump()
				return
			}
			u.closeWindow()
		})
	})
}

func (u *setupUI) closeWindow() {
	if u.closed {
		return
	}
	u.closed = true
	// 卸载成功后窗口是由 busy 状态主动关闭的；不先清掉 busy，窗口关闭事件会被
	// “进行中禁止关闭”的拦截挡回去，进程卡在卸载页无法退出。
	u.busy = false
	u.closeFn()
}

// preventClose 阻止进行中的安装或卸载被用户关掉；closeWindow 主动结束时闭门放行。
func (u *setupUI) preventClose() bool { return u.busy && !u.closed }

func (u *setupUI) chooseDir() {
	if u.busy || u.pickDir == nil {
		return
	}
	u.pickDir(func(dir string, err error) {
		if err != nil {
			u.setError(i18n.T("Couldn't open the folder picker."))
			return
		}
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		clean, err := setup.ResolveInstallDir(dir)
		if err != nil {
			u.setError(i18n.T("Choose a valid install folder."))
			return
		}
		u.dir = clean
		u.errMsg = ""
		u.refreshInstallState()
		u.bump()
	})
}

func (u *setupUI) toggleLanguage() {
	next := i18n.English
	if i18n.Language() == i18n.English {
		next = i18n.Chinese
	}
	i18n.SetLanguage(next)
	u.bump()
}

// view 只运行一次；页面内容随 rev 与主题变化由 DynamicOn 重建，
// 进度条与百分比通过独立信号细粒度更新。
func (u *setupUI) view(c *ui.Context) {
	u.ctx = c
	// 安装器独自运行时没有主应用初始化主题缓存；首帧主题按当前外观计算，
	// 之后由 Watch 在系统深浅、材质或文本缩放变化时刷新。
	if u.theme == nil {
		initPair := ui.Untrack(func() struct {
			t *ui.Theme
			p palette
		} {
			t, p := u.themeApp.computeThemeOf(c, c.Theme(), false)
			return struct {
				t *ui.Theme
				p palette
			}{t, p}
		})
		u.theme = ui.NewSignal(initPair.t)
		u.pal = ui.NewSignal(initPair.p)
	}
	ui.Watch(func() struct {
		dark               bool
		vibrancy           bool
		highContrast       bool
		reduceTransparency bool
		textScale          float32
	} {
		prefs := c.Preferences()
		return struct {
			dark               bool
			vibrancy           bool
			highContrast       bool
			reduceTransparency bool
			textScale          float32
		}{c.Theme().Dark, c.Vibrancy().Get(), prefs.HighContrast, prefs.ReduceTransparency, prefs.TextScale}
	}, func(next, prev struct {
		dark               bool
		vibrancy           bool
		highContrast       bool
		reduceTransparency bool
		textScale          float32
	}) {
		if next == prev {
			return
		}
		t, p := u.themeApp.computeThemeOf(c, c.Theme(), false)
		u.theme.Set(t)
		u.pal.Set(p)
		u.bump()
	})

	ui.Themed(u.theme).Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Background(func() s.Color { return u.pal.Get().contentPaper() }),
	).Children(func() {
		bar := c.TitleBar()
		ui.DynamicOn(func() struct {
			rev uint64
			pal palette
			bar ui.TitleBar
		} {
			return struct {
				rev uint64
				pal palette
				bar ui.TitleBar
			}{u.rev.Get(), u.pal.Get(), bar.Get()}
		}, func(k struct {
			rev uint64
			pal palette
			bar ui.TitleBar
		}) {
			u.header(c, k.pal, k.bar)
			u.body(c, k.pal, k.bar)
		})
	})
}

func (u *setupUI) header(c *ui.Context, p palette, bar ui.TitleBar) {
	ui.Row().Key("setup-drag").DragWindow().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(8),
		s.Height(s.Px(max(float32(40), bar.Height))),
		s.Padding(0, max(float32(22), bar.Right+10), 0, max(float32(22), bar.Left+10)),
	).Children(func() {
		setupAppIcon(16)
		ui.Text("Lite Music").Style(s.FontSize(libraryTextSize(12.5)), s.FontWeight(600), s.TextColor(p.muted), s.SingleLine(true))
		ui.Box().Style(s.Grow(1))
		ui.Text(i18n.Tf("Version %s", appVersion())).Style(
			s.FontSize(libraryTextSize(11.5)), s.TextColor(p.muted), s.SingleLine(true), s.NoShrink(true),
		)
	})
}

func (u *setupUI) body(c *ui.Context, p palette, bar ui.TitleBar) {
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Padding(22, 22, 8, 22), s.Gap(10),
		).Children(func() {
			if u.opts.Mode == setup.ModeUninstall {
				if u.busy {
					u.busyBody(c, p)
					return
				}
				u.uninstallBody(c, p)
				return
			}
			switch u.stage {
			case setupStageReady:
				u.installReadyBody(c, p)
			case setupStageBusy:
				u.busyBody(c, p)
			case setupStageDone:
				u.installDoneBody(c, p)
			}
		})
		u.footer(c, p)
	})
}

func setupTitle(text string, p palette) ui.Element {
	return ui.Text(text).Role(ui.RoleHeading).Level(1).Style(
		s.FontSize(libraryTextSize(21)), s.FontWeight(650), s.LineHeight(1.25),
		s.TextColor(p.text), s.SingleLine(true),
	)
}

func setupSubtitle(text string, p palette) ui.Element {
	return ui.Text(text).Style(
		s.FontSize(libraryTextSize(13)), s.LineHeight(1.45), s.TextColor(p.muted), s.MaxLines(3),
	)
}

func (u *setupUI) errorSlot(p palette) ui.Element {
	return ui.Box().Key("setup-error-slot").Style(
		s.Width(s.Fill), s.MinHeight(20), s.NoShrink(true), s.Align(s.Center),
	).Children(func() {
		if u.errMsg == "" {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Icon(iconX).Style(s.Width(14), s.Height(14), s.TextColor(p.danger), s.NoShrink(true))
			ui.Text(u.errMsg).Style(
				s.FontSize(libraryTextSize(12.5)), s.LineHeight(1.35), s.TextColor(p.danger),
				s.MaxLines(2), s.Shrink(1), s.MinWidth(0),
			)
		})
	})
}

func setupDivider(p palette) ui.Element {
	return ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
}

// optionRow 是带标题、说明和右侧开关的一行；整行内容不依赖说明换行。
func (u *setupUI) optionRow(p palette, key, title, desc string, on *ui.Signal[bool]) ui.Element {
	return ui.Row().Key(key+"-row").Style(
		s.Width(s.Fill), s.MinHeight(44), s.Padding(0, 12), s.Gap(12), s.Align(s.Center), s.NoShrink(true),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(title).Style(
				s.FontSize(libraryTextSize(12.5)), s.FontWeight(560), s.TextColor(p.text), s.SingleLine(true),
			)
			if desc != "" {
				ui.Text(desc).Style(
					s.FontSize(libraryTextSize(11.5)), s.LineHeight(1.3), s.TextColor(p.muted), s.SingleLine(true),
				)
			}
		})
		ui.Switch(on, "").Key(key).Label(title).Style(s.NoShrink(true))
	})
}

func (u *setupUI) installReadyBody(c *ui.Context, p palette) {
	title := i18n.T("Install Lite Music")
	subtitle := i18n.T("Installs Lite Music on this computer.")
	if u.upgrade {
		title = i18n.T("Update Lite Music")
		subtitle = i18n.T("Your music, playlists, and settings stay untouched.")
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		setupAppIcon(40)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			setupTitle(title, p)
			setupSubtitle(subtitle, p)
		})
	})

	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
		ui.Text(i18n.T("Install location")).Style(s.FontSize(libraryTextSize(12)), s.FontWeight(500), s.TextColor(p.muted))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Row().Style(
				s.Grow(1), s.MinWidth(0), s.Height(36), s.Padding(0, 12),
				s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.hairline),
				s.Radius(uiControlRadius), s.Align(s.Center),
			).Children(func() {
				ui.Text(u.dir).TruncateStart().TooltipTruncated().Style(
					s.Width(s.Fill), s.MinWidth(0), s.FontSize(libraryTextSize(12.5)),
					s.SingleLine(true), s.TextColor(p.text),
				)
			})
			u.button(p, "setup-change-dir", i18n.T("Change…"), iconFolder, false, false, u.chooseDir)
		})
	})

	ui.Column().Style(
		s.Width(s.Fill), s.NoShrink(true),
		s.Background(p.raised), s.BorderWidth(1), s.BorderColor(p.hairline), s.Radius(uiControlRadius),
	).Children(func() {
		u.optionRow(p, "setup-desktop", i18n.T("Desktop shortcut"), i18n.T("Add a shortcut on your desktop"), u.desktop)
		setupDivider(p)
		u.optionRow(p, "setup-start-menu", i18n.T("Start menu shortcut"), i18n.T("Add Lite Music to the Start menu"), u.startMenu)
		setupDivider(p)
		u.optionRow(p, "setup-auto-start", i18n.T("Start with Windows"), i18n.T("Open Lite Music when you sign in"), u.autoStart)
	})

	u.errorSlot(p)
}

func (u *setupUI) busyBody(c *ui.Context, p palette) {
	title := i18n.T("Installing Lite Music…")
	subtitle := i18n.T("Copying files…")
	switch {
	case u.opts.Mode == setup.ModeUninstall:
		title, subtitle = i18n.T("Removing Lite Music…"), ""
	case u.upgrade:
		title = i18n.T("Updating Lite Music…")
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
		setupTitle(title, p)
		if subtitle != "" {
			setupSubtitle(subtitle, p)
		}
	})
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Margin(4, 0, 0, 0)).Children(func() {
		ui.ProgressBar(u.progress).Key("setup-progress").Label(i18n.T("Installation progress")).Style(
			s.Width(s.Fill), s.Height(8), s.Radius(4), s.Background(p.surface), s.TextColor(p.accent),
		)
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return u.progressText.Get() }).Style(
				s.FontSize(libraryTextSize(12)), s.TextColor(p.muted),
			)
			ui.Text(func() string {
				v := u.progress.Get()
				if v < 0 {
					return ""
				}
				return fmt.Sprintf("%d%%", int(v*100+0.5))
			}).Style(s.FontSize(libraryTextSize(12)), s.FontWeight(500), s.TextColor(p.text))
		})
	})
	ui.Box().Style(s.Grow(1))
}

func (u *setupUI) installDoneBody(c *ui.Context, p palette) {
	title := i18n.T("Lite Music is ready")
	subtitle := i18n.T("Lite Music has been installed successfully.")
	if u.upgrade {
		title = i18n.T("Update complete")
		subtitle = i18n.T("Lite Music has been updated successfully.")
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
		setupAppIcon(58)
		ui.Text(title).Role(ui.RoleHeading).Level(1).Style(
			s.FontSize(libraryTextSize(20)), s.FontWeight(650), s.TextColor(p.text), s.TextAlign(s.Center),
		)
		ui.Text(subtitle).Style(
			s.FontSize(libraryTextSize(13)), s.LineHeight(1.45), s.TextColor(p.muted), s.TextAlign(s.Center),
		)
		ui.Box().Style(s.Height(2))
		ui.Switch(u.launch, i18n.T("Launch Lite Music")).Key("setup-launch")
	})
	u.errorSlot(p)
}

func (u *setupUI) uninstallBody(c *ui.Context, p palette) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		setupAppIcon(40)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			setupTitle(i18n.T("Uninstall Lite Music"), p)
			setupSubtitle(i18n.T("This removes Lite Music and its shortcuts. Your music files are never deleted."), p)
		})
	})

	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
		ui.Text(i18n.T("Install location")).Style(s.FontSize(libraryTextSize(12)), s.FontWeight(500), s.TextColor(p.muted))
		ui.Row().Style(
			s.Width(s.Fill), s.Height(36), s.Padding(0, 12),
			s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.hairline),
			s.Radius(uiControlRadius), s.Align(s.Center),
		).Children(func() {
			ui.Text(u.dir).TruncateStart().TooltipTruncated().Style(
				s.Width(s.Fill), s.MinWidth(0), s.FontSize(libraryTextSize(12.5)),
				s.SingleLine(true), s.TextColor(p.text),
			)
		})
	})

	ui.Column().Style(
		s.Width(s.Fill), s.NoShrink(true),
		s.Background(p.raised), s.BorderWidth(1), s.BorderColor(p.hairline), s.Radius(uiControlRadius),
	).Children(func() {
		u.optionRow(p, "setup-remove-data", i18n.T("Also delete settings and cache"), i18n.T("Removes saved sign-ins and local cache."), u.removeData)
	})

	ui.Box().Style(s.Grow(1))
	u.errorSlot(p)
}

func (u *setupUI) footer(c *ui.Context, p palette) {
	isUninstall := u.opts.Mode == setup.ModeUninstall
	busy := u.busy
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(12, 22, 18, 22),
		s.Align(s.Center), s.Gap(8),
	).Children(func() {
		if !busy {
			langName := i18n.Languages[1].Name
			if i18n.Language() == i18n.Chinese {
				langName = i18n.Languages[0].Name
			}
			u.button(p, "setup-language", langName, iconGlobe, false, false, u.toggleLanguage)
		}
		ui.Box().Style(s.Grow(1))
		switch {
		case busy:
			// 进行中禁止关闭与取消，避免半安装状态。
		case isUninstall:
			u.button(p, "setup-cancel", i18n.T("Cancel"), nil, false, false, u.closeWindow)
			u.button(p, "setup-uninstall", i18n.T("Uninstall"), nil, false, true, u.startUninstall)
		case u.stage == setupStageReady:
			u.button(p, "setup-cancel", i18n.T("Cancel"), nil, false, false, u.closeWindow)
			label := i18n.T("Install")
			if u.upgrade {
				label = i18n.T("Update")
			}
			u.button(p, "setup-install", label, nil, true, false, u.startInstall)
		case u.stage == setupStageDone:
			u.button(p, "setup-finish", i18n.T("Finish"), nil, true, false, u.finish)
		}
	})
}

func (u *setupUI) button(p palette, key, label string, icon func() *ui.SVG, primary, danger bool, onClick func()) ui.Element {
	bg := p.surface
	fg := p.text
	attrs := []s.Attr{
		s.Height(s.Auto), s.MinHeight(32), s.Padding(4, 12), s.Gap(6),
		s.Radius(uiControlRadius), s.Align(s.Center), s.Justify(s.Center),
		s.NoShrink(true), ui.Animate(hoverTransition),
	}
	switch {
	case danger:
		bg, fg = p.danger, p.onAccent
		attrs = append(attrs,
			s.Background(bg), s.TextColor(fg),
			s.Hover(s.Background(bg.Mix(s.RGB(255, 255, 255), 0.12))),
			s.Pressed(s.Background(bg.Mix(s.RGB(0, 0, 0), 0.12)), s.Scale(0.97)),
		)
	case primary:
		bg, fg = p.accent, p.onAccent
		attrs = append(attrs,
			s.Background(bg), s.TextColor(fg),
			s.Hover(s.Background(bg.Mix(s.RGB(255, 255, 255), 0.12))),
			s.Pressed(s.Background(bg.Mix(s.RGB(0, 0, 0), 0.12)), s.Scale(0.97)),
		)
	default:
		attrs = append(attrs,
			s.Background(bg), s.TextColor(fg), s.BorderWidth(1), s.BorderColor(p.hairline),
			s.Hover(s.Background(p.hover)),
			s.Pressed(s.Background(p.press), s.Scale(0.97)),
		)
	}
	b := ui.ButtonBase().Key(key).Label(label).Style(attrs...).OnClick(onClick)
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(14), s.Height(14), s.NoShrink(true))
		}
		ui.Text(label).Style(
			s.FontSize(libraryTextSize(12.5)), s.FontWeight(500), s.LineHeight(1.3),
			s.TextAlign(s.Center), s.SingleLine(true),
		)
	})
	return b
}

// runSetupWindow 启动安装或卸载图形窗口；静默流程由 main 直接调用引擎。
func runSetupWindow(opts setup.Options) error {
	u := newSetupUI(opts, nil)
	mygo.App.WhenReady(func() {
		u.settings = loadSettings()
		u.settings.applyAppearance()
		i18n.SetLanguage(i18n.Resolve(u.settings.Language, systemLanguages()))
		u.themeApp.settings = u.settings
		if u.dir == "" {
			u.dir = u.eng.DefaultDir()
		}
		u.refreshInstallState()
		u.initAutoStart()
		bg := materialBackground
		if windowMaterialAvailable && u.settings.windowVibrancy() != mygo.VibrancyNone {
			bg = "#00000000"
		}
		u.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           mygo.App.Name(),
			Width:           setupWindowWidth,
			Height:          setupWindowHeight,
			DisableResize:   true,
			DisableMaximize: true,
			TitleBarStyle:   mygo.TitleBarHidden,
			TitleBarHeight:  36,
			Vibrancy:        initialVibrancy(),
			Transparent:     true,
			BackgroundColor: bg,
			Content:         ui.View(func() { u.view(ui.Current()) }),
		})
		u.win.OnClose(func(e *mygo.CloseEvent) {
			if u.preventClose() {
				e.PreventDefault()
			}
		})
	})
	return mygo.App.Run()
}

// RunSetup 显示原生图形安装器。
func RunSetup(opts setup.Options) error {
	opts.Mode = setup.ModeInstall
	// 版本号来自主程序构建元数据，写入注册表与界面标题。
	setup.SetVersion(appVersion())
	return runSetupWindow(opts)
}

// RunUninstall 显示原生图形卸载器。
func RunUninstall(opts setup.Options) error {
	opts.Mode = setup.ModeUninstall
	return runSetupWindow(opts)
}
