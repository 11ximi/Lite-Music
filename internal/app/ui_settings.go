package app

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/local"
)

// fadeSettingsWindow 以 ease-out cubic 平滑插值设置窗口不透明度，并在打断或完成后立即停帧。
func (a *app) fadeSettingsWindow(w *mygo.Window, from, to float64, dur time.Duration, done func()) {
	if a.settingsFadeCancel != nil {
		a.settingsFadeCancel()
		a.settingsFadeCancel = nil
	}
	if w == nil {
		return
	}
	if dur <= 0 {
		w.SetOpacity(to)
		if done != nil {
			done()
		}
		return
	}
	var cancelled atomic.Bool
	a.settingsFadeCancel = func() { cancelled.Store(true) }
	w.SetOpacity(from)
	go func() {
		start := time.Now()
		tk := time.NewTicker(16 * time.Millisecond)
		defer tk.Stop()
		for {
			<-tk.C
			if cancelled.Load() {
				return
			}
			t := float64(time.Since(start)) / float64(dur)
			finished := t >= 1
			if finished {
				t = 1
			}
			// ease-out cubic
			inv := 1 - t
			eased := 1 - inv*inv*inv
			val := from + (to-from)*eased
			w.Update(func() {
				if cancelled.Load() || a.settingsWin != w {
					return
				}
				w.SetOpacity(val)
				if finished {
					a.settingsFadeCancel = nil
					if done != nil {
						done()
					}
				}
			})
			if finished {
				return
			}
		}
	}()
}

// openSettings 首次创建、之后显示设置窗口，带丝滑淡入与关闭淡出动画。
func (a *app) openSettings() {
	if a.win == nil {
		return // 测试中没有应用可显示窗口
	}
	if a.settingsWin != nil {
		a.settingsClosing = false
		w := a.settingsWin
		w.SetOpacity(0)
		w.Show()
		w.Focus()
		a.fadeSettingsWindow(w, 0, 1, 160*time.Millisecond, nil)
		a.measureCache()
		if a.settingsPage == "shortcuts" && len(a.globalShortcutFailed) > 0 && !a.shortcutRecording() {
			a.applyGlobalShortcuts()
			a.settingsShortcutSeen = false
		}
		return
	}
	a.measureCache()
	a.settingsClosing = false
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:     T("Settings"),
		Width:     780,
		Height:    640,
		MinWidth:  640,
		MinHeight: 420,
		// 侧栏与主窗口一样延伸到窗口按钮下方。
		TitleBarStyle:        mygo.TitleBarHidden,
		TitleBarHeight:       buttonsHeight,
		TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
		// 更换窗口键，避免复用旧窄窗口的尺寸。
		StateKey:        "settings-pages",
		DisableMaximize: true,
		DisableMinimize: true,
		// 设置窗口不使用应用菜单，Linux 和 Windows 下按 Alt 才显示。
		AutoHideMenuBar: true,
		// 与主窗口一样支持材质切换。
		Vibrancy:        mygo.VibrancyGlass,
		Transparent:     true,
		BackgroundColor: materialBackground,
		Content:         ui.View(a.settingsView),
	})
	a.settingsWin = w
	w.SetOpacity(0)
	w.OnReadyToShow(func() {
		a.fadeSettingsWindow(w, 0, 1, 160*time.Millisecond, nil)
	})
	if runtime.GOOS != "darwin" {
		// 设置窗口不使用应用菜单，显式清空以避免 Windows/Linux 继承主菜单加速键。
		w.SetMenu(mygo.NewMenu(nil))
	}
	a.applyWindowMaterial()
	w.OnBlur(func() {
		a.cancelShortcutRecordingOnBlur()
	})
	w.OnClose(func(e *mygo.CloseEvent) {
		if a.settingsClosing {
			return
		}
		a.settingsClosing = true
		e.PreventDefault()
		start := w.Opacity()
		if start <= 0.01 {
			start = 1
		}
		a.fadeSettingsWindow(w, start, 0, 130*time.Millisecond, func() {
			if a.settingsWin == w {
				w.Close()
			}
		})
	})
	w.OnClosed(func() {
		if a.settingsFadeCancel != nil {
			a.settingsFadeCancel()
			a.settingsFadeCancel = nil
		}
		a.settingsClosing = false
		a.settingsWin = nil
		if a.signIn.inSettings {
			a.signIn.open = false
		}
		a.endShortcutRecording(true)
		a.settingsToast, a.settingsToastErr = "", false
		a.syncDock()
	})
	a.syncDock()
}

// openSourceSettings 打开设置中的内置音源页。
func (a *app) openSourceSettings() {
	a.settingsPage = "sources"
	a.settingsQuery = ""
	a.openSettings()
	a.redraw()
}

// changed 应用并保存设置。
func (a *app) changed() {
	a.settings.save()
	a.settings.applyAppearance()
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	if a.settings.WindowMaterial != a.material {
		a.applyWindowMaterial()
	}
	if a.lyricsWin != nil {
		// 置顶和全屏避让在歌词窗口打开时立即生效。
		a.desktopApplyTop()
		a.desktopForegroundChanged()
	}
	a.redraw()
}

// systemLanguages 可由测试替换。
var systemLanguages = func() []string { return mygo.App.PreferredLanguages() }

// setLanguage 更新后续视图，并重建菜单及音源生成的本地化内容。
func (a *app) setLanguage(code string) {
	a.settings.Language = code
	i18n.SetLanguage(i18n.Resolve(code, systemLanguages()))
	a.changed()
	if a.win != nil {
		a.setMenu()
		a.refreshTray()
	}
	if a.settingsWin != nil {
		a.settingsWin.SetTitle(T("Settings"))
	}
	if lib := a.libOf(local.ID); lib != nil {
		a.libraryChanged(lib)
	}
	// 内置在线音源也会生成翻译后的标题，切换语言后重新加载。
	for _, lib := range a.allLibs {
		if lib.id == local.ID {
			continue
		}
		if lib == a.library {
			a.libraryChanged(lib)
		} else {
			lib.started = false
		}
	}
}

// settingChoice 翻译选项标签，用响应式信号绑定 Select，选择变化时调用 onChange。
func (a *app) settingChoice(key, label string, labels []string, current func() int, onChange func(int)) {
	names := make([]string, len(labels))
	for i, l := range labels {
		names[i] = T(l)
	}
	pick := func() string {
		at := current()
		if at < 0 || at >= len(names) {
			at = 0
		}
		return names[at]
	}
	sig := ui.NewSignal(pick())
	ui.Watch(func() uint64 {
		return a.sigUI.settingsRev.Get() + a.sigUI.rev.Get()
	}, func(_, _ uint64) {
		if want := pick(); sig.Peek() != want {
			sig.Set(want)
		}
	})
	ui.Select(sig, names).Key(key).Label(label).Style(style.Width(170)).OnChange(func() {
		chosen := sig.Peek()
		for i, n := range names {
			if n == chosen {
				onChange(i)
				return
			}
		}
	})
}

// settingSwitch 用响应式信号绑定无行内文字的开关，并在变化时回调 onChange。
func (a *app) settingSwitch(key, label string, get func() bool, disabled func() bool, onChange func(bool)) {
	sig := ui.NewSignal(get())
	ui.Watch(func() uint64 {
		return a.sigUI.settingsRev.Get() + a.sigUI.libRev.Get() + a.sigUI.rev.Get()
	}, func(_, _ uint64) {
		if want := get(); sig.Peek() != want {
			sig.Set(want)
		}
	})
	sw := ui.Switch(sig, "").Key(key).Label(label).OnChange(func() {
		onChange(sig.Peek())
	})
	if disabled != nil {
		sw.Disabled(func() bool {
			a.sigUI.settingsRev.Get()
			a.sigUI.libRev.Get()
			a.sigUI.rev.Get()
			return disabled()
		})
	}
}

// settingSlider 用响应式信号绑定步进滑块，并在浅色纯白卡片上保持清晰圆钮描边对比度。
func (a *app) settingSlider(key, label string, lo, hi, step float64, width float32, get func() float64, disabled func() bool, onChange func(float64)) {
	sig := ui.NewSignal(get())
	ui.Watch(func() uint64 {
		return a.sigUI.settingsRev.Get() + a.sigUI.rev.Get()
	}, func(_, _ uint64) {
		if want := get(); sig.Peek() != want {
			sig.Set(want)
		}
	})
	var opts []ui.SliderOptions
	if step > 0 {
		opts = append(opts, ui.SliderOptions{Step: step})
	}
	sl := ui.SliderBase(sig, lo, hi, opts...).Key(key).Label(label).OnChange(func() {
		onChange(sig.Peek())
	})
	ticks := 0
	if step > 0 && hi > lo {
		if n := int(math.Round((hi-lo)/step)) + 1; n >= 2 && n <= 21 {
			ticks = n
		}
	}
	height := float32(20)
	if ticks > 0 {
		height = 28
	}
	if width > 0 {
		sl.Style(style.Width(width), style.Height(height))
	} else {
		sl.Style(style.Grow(1), style.MinWidth(80), style.Height(height))
	}
	if disabled != nil {
		sl.Disabled(func() bool {
			a.sigUI.settingsRev.Get()
			a.sigUI.rev.Get()
			return disabled()
		})
	}
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		const (
			knobW = float32(20)
			knobH = float32(16)
			th    = float32(6)
		)
		dark := p.Theme().Dark
		f := float32(0)
		if hi > lo {
			f = float32(min(1, max(0, (sig.Peek()-lo)/(hi-lo))))
		}
		y := r.Y + 10
		x := r.X + knobW/2 + (r.W-knobW)*f
		trackCol := style.RGBA(28, 27, 25, 0.14)
		tickCol := style.RGBA(28, 27, 25, 0.24)
		knobFill := style.RGB(255, 255, 255)
		knobRim := style.RGBA(0, 0, 0, 0.20)
		knobShade := style.RGBA(0, 0, 0, 0.18)
		if dark {
			trackCol = style.RGBA(255, 255, 255, 0.16)
			tickCol = style.RGBA(255, 255, 255, 0.26)
			knobFill = style.RGB(228, 230, 234)
			knobRim = style.RGBA(0, 0, 0, 0.45)
			knobShade = style.RGBA(0, 0, 0, 0.42)
		}
		p.Fill(ui.Rect{X: r.X, Y: y - th/2, W: r.W, H: th}, trackCol, th/2)
		p.Fill(ui.Rect{X: r.X, Y: y - th/2, W: max(th, x-r.X), H: th}, p.Theme().Accent, th/2)
		if ticks > 1 {
			ty := y + knobH/2 + 4
			for i := range ticks {
				tx := r.X + knobW/2 + (r.W-knobW)*float32(i)/float32(ticks-1)
				p.Fill(ui.Rect{X: tx - 0.5, Y: ty, W: 1, H: 4}, tickCol, 0.5)
			}
		}
		k := ui.Rect{X: x - knobW/2, Y: y - knobH/2, W: knobW, H: knobH}
		rad := knobH / 2
		p.Shadow(k, rad, 0, 1.5, 5, 0, knobShade)
		p.Fill(k, knobFill, rad)
		p.Border(k, knobRim, 1, rad)
	})
	ui.Effect(func() {
		sig.Get()
		a.sigUI.settingsRev.Get()
		sl.Repaint()
	})
}

// settingsRow 描述可搜索的设置名称、说明和控件。
type settingsRow func(label, desc string, control func())

// settingsBlock 为其他设置内容提供搜索文本。
type settingsBlock func(text string, draw func())

// settingsBuilder 为分区提供行、自定义块和语义分组拆分，搜索时可遍历而不绘制。
type settingsBuilder struct {
	row   settingsRow
	block settingsBlock
	group func(title string)
}

// settingsSection 通过 builder 描述页面，搜索时可遍历而不绘制。
type settingsSection struct {
	id, title string
	icon      *ui.SVG
	group     int // 侧栏轻量空白分组编号
	build     func(b settingsBuilder)
	plain     bool // 内容本身是卡片列表，不再套一层分组
}

// settingsMatch 使用已转小写的查询匹配任一文本。
func settingsMatch(query string, texts ...string) bool {
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), query) {
			return true
		}
	}
	return false
}

func (a *app) settingsView() {
	a.ensureSignals()
	ui.Watch(func() uint64 {
		return a.sigUI.settingsRev.Get() + a.sigUI.rev.Get()
	}, func(_, _ uint64) {
		if a.sigUI.settingsQuerySig.Peek() != a.settingsQuery {
			a.sigUI.settingsQuerySig.Set(a.settingsQuery)
		}
	})
	c := ui.Current()
	applyThemes := func() {
		lightTheme := *ui.LightTheme()
		useAccent(&lightTheme, paletteForAccent(&lightTheme, a.settings.Accent))
		lightTheme.Font = uiFont
		darkTheme := *ui.DarkTheme()
		useAccent(&darkTheme, paletteForAccent(&darkTheme, a.settings.Accent))
		darkTheme.Font = uiFont
		c.SetThemes(&lightTheme, &darkTheme)
	}
	applyThemes()
	lastAccent := a.settings.Accent
	ui.Watch(func() uint64 {
		return a.sigUI.settingsRev.Get() + a.sigUI.rev.Get()
	}, func(_, _ uint64) {
		if a.settings.Accent != lastAccent {
			lastAccent = a.settings.Accent
			applyThemes()
		}
	})

	pFn := func() palette {
		a.sigUI.settingsRev.Get()
		a.sigUI.rev.Get()
		return a.settings.materialPaletteWith(c, paletteForAccent(c.Theme(), a.settings.Accent), false)
	}
	c.Root().Style(style.Background(func() style.Color { return pFn().bg }))

	ui.Show(func() bool {
		a.sigUI.settingsRev.Get()
		a.sigUI.rev.Get()
		return a.shortcutRecording()
	}, func() {
		// 即使焦点离开录入按钮（如点到空白处），Esc 与退格/删除仍能立即退出或清除。
		ui.Shortcut(0, ui.KeyEscape, func() {
			a.endShortcutRecording(true)
			a.bumpSettings()
		})
		ui.Shortcut(0, ui.KeyBackspace, func() {
			a.clearRecordingShortcut()
			a.bumpSettings()
		})
		ui.Shortcut(0, ui.KeyDelete, func() {
			a.clearRecordingShortcut()
			a.bumpSettings()
		})
	}, func() {
		ui.Shortcut(ui.Cmd, ui.KeyW, func() {
			if a.settingsWin != nil {
				a.settingsWin.Close()
			}
		})
		ui.Shortcut(ui.Cmd, ui.KeyF, func() {
			if a.settingsSearchBox.Valid() {
				a.settingsSearchBox.Focus()
			}
		})
	})

	tb := c.TitleBar()
	settingsScroll := ui.NewScrollState()
	ui.Effect(func() {
		a.settingsUnderTop = settingsScroll.Y() > 0.5
	})
	edgeAlpha := ui.AnimateTo(func() float32 {
		if settingsScroll.Y() > 0.5 {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 180 * time.Millisecond})

	resolveSection := func(sections []settingsSection) settingsSection {
		current := sections[0]
		for _, sec := range sections {
			if sec.id == a.settingsPage {
				current = sec
			}
		}
		return current
	}

	winSize := c.Size()
	sideWidthFn := func() float32 {
		if winSize.Get().Width <= 680 {
			return settingsCompactSidebarWidth
		}
		return settingsSidebarWidth
	}
	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
		// 为窗口按钮留出顶部区域，侧栏空白处可拖动窗口；最小视口下自适应收窄让渡正文宽度。
		ui.Column().Style(
			style.Width(func() style.Length { return style.Px(sideWidthFn()) }), style.NoShrink(true), style.Gap(2),
			style.Dynamic(func() style.Attr {
				top := float32(14)
				if tb.Get().Left > 0 {
					top = topBar() + 4
				}
				return style.Of(style.Padding(top, 12, 14, 12), style.Background(pFn().sidebar))
			}),
		).DragWindow().Children(func() {
			a.settingsSearch(pFn)
			ui.Dynamic(func() {
				a.sigUI.settingsRev.Get()
				a.sigUI.libRev.Get()
				a.sigUI.rev.Get()
				query := strings.ToLower(strings.TrimSpace(a.sigUI.settingsQuerySig.Get()))
				p := pFn()
				sections := a.settingsSections(p)
				current := resolveSection(sections)
				lastGroup := -1
				for _, sec := range sections {
					if lastGroup >= 0 && sec.group != lastGroup {
						// 仅用 8px 轻量留白分隔分组，不加文字标题或横线，确保 640x420 一屏完整显示。
						ui.Box().Style(style.Height(8))
					}
					lastGroup = sec.group
					a.settingsNavItem(p, sec, query == "" && sec.id == current.id)
				}
			})
		})
		ui.Box().Style(style.Width(1), style.NoShrink(true), style.Background(func() style.Color { return pFn().hairline }))
		// 标题置于窗口按钮预留的顶栏内，滚动内容延伸到其下方时显示边缘。
		type contentKey struct {
			page        string
			query       string
			tab         int
			lang        string
			dark        bool
			appearance  string
			accent      string
			glow        string
			playerStyle string
			sideExp     bool
			compHid     bool
			material    string
			hasWall     bool
			wallBmp     bool
			wallErr     string
			dlColor     string
			cacheMB     int
			cacheUsed   int64
			modelReady  bool
			modelDl     bool
			modelDone   int64
			hasNotch    bool
			hasDL       bool
			hasPod      bool
			hasComm     bool
		}
		var lastScrollKey string
		ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			// 与主窗同源的双极氛围微光（随 Ambient Canvas Glow 强度联动，静止零耗帧）。
			a.settingsAmbientBackdrop(pFn)

			ui.DynamicOn(func() contentKey {
				a.sigUI.settingsRev.Get()
				a.sigUI.libRev.Get()
				a.sigUI.rev.Get()
				query := strings.ToLower(strings.TrimSpace(a.sigUI.settingsQuerySig.Get()))
				a.settingsQuery = a.sigUI.settingsQuerySig.Peek()
				p := pFn()
				sections := a.settingsSections(p)
				current := resolveSection(sections)
				if current.id == "shortcuts" && query == "" && !a.settingsShortcutSeen {
					a.settingsShortcutSeen = true
					if a.globalShortcutProblem() {
						a.settingsShortcutTab = 1
					}
				}
				return contentKey{
					page:        current.id,
					query:       query,
					tab:         a.settingsShortcutTab,
					lang:        a.settings.Language,
					dark:        p.dark,
					appearance:  a.settings.Appearance,
					accent:      a.settings.Accent,
					glow:        a.settings.glowLevel(),
					playerStyle: a.settings.PlayerStyle,
					sideExp:     a.settings.SidebarExpanded,
					compHid:     a.settings.CompanionHidden,
					material:    a.settings.WindowMaterial,
					hasWall:     a.settings.Wallpaper != "",
					wallBmp:     a.wallpaper.bmp != nil,
					wallErr:     a.wallpaper.err,
					dlColor:     a.settings.DesktopLyricsColor,
					cacheMB:     a.settings.CacheMB,
					cacheUsed:   a.cacheUsed,
					modelReady:  a.modelReady(),
					modelDl:     a.captions.model.downloading,
					modelDone:   a.captions.model.done,
					hasNotch:    a.notch != nil,
					hasDL:       desktopLyricsAvailable(),
					hasPod:      a.captionsShown() && a.anyCan("shows"),
					hasComm:     a.anyCan("comments"),
				}
			}, func(k contentKey) {
				th := ui.Untrack(func() *ui.Theme { return c.Theme() })
				p := a.settings.materialPaletteWith(c, paletteForAccent(th, a.settings.Accent), false)
				sections := a.settingsSections(p)
				current := resolveSection(sections)
				shortcutTabs := current.id == "shortcuts" && k.query == ""
				headerHeight := topBar()
				scrollKey := current.id + "\x00" + k.query
				if shortcutTabs {
					headerHeight += 44
					scrollKey += fmt.Sprint(k.tab)
				}
				if scrollKey != lastScrollKey {
					lastScrollKey = scrollKey
					settingsScroll.ScrollTo(0, 0)
				}
				pad := max(22, headerHeight+2)
				ui.ScrollView().Key(scrollKey).Style(
					style.Width(style.Fill), style.Height(style.Fill),
					style.Padding(pad, 26, settingsBottomPad, 26), style.Gap(10),
				).TrackScroll(settingsScroll).Children(func() {
					if k.query == "" {
						a.settingsGroup(p, current, "", "")
						return
					}
					found := false
					for _, sec := range sections {
						if a.settingsFinds(sec, k.query) {
							found = true
							a.settingsGroup(p, sec, sec.title, k.query)
						}
					}
					if !found {
						ui.Text(T("No settings found")).Style(style.FontSize(13.5), style.TextColor(p.muted), style.Margin(8, 4, 0, 4))
					}
				})
			})

			ui.Dynamic(func() {
				a.sigUI.settingsRev.Get()
				a.sigUI.libRev.Get()
				a.sigUI.rev.Get()
				query := strings.ToLower(strings.TrimSpace(a.sigUI.settingsQuerySig.Get()))
				p := pFn()
				sections := a.settingsSections(p)
				current := resolveSection(sections)
				shortcutTabs := current.id == "shortcuts" && query == ""
				headerHeight := topBar()
				if shortcutTabs {
					headerHeight += 44
				}
				ui.Box().Key("top-edge").Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
					style.Height(headerHeight), ui.LiveOpacity(edgeAlpha),
				).DragWindow().Material(glass.ScrollEdge{Hard: true, Background: a.settings.edgeBackground(p.bg)})
			})

			// 右侧有窗口按钮时，标题与关闭按钮保持间距（Linux、Windows）。
			header := ui.Row().Key("header").Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
				style.Height(topBar()), style.Align(style.Center),
				style.Dynamic(func() style.Attr {
					right := max(26, tb.Get().Right+12)
					return style.Padding(0, right, 0, 26)
				}),
			).DragWindow()
			header.Children(func() {
				ui.Text(func() string {
					a.sigUI.settingsRev.Get()
					a.sigUI.libRev.Get()
					a.sigUI.rev.Get()
					if strings.TrimSpace(a.sigUI.settingsQuerySig.Get()) != "" {
						return T("Search Results")
					}
					sections := a.settingsSections(pFn())
					return resolveSection(sections).title
				}).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})

			ui.Show(func() bool {
				a.sigUI.settingsRev.Get()
				a.sigUI.libRev.Get()
				a.sigUI.rev.Get()
				query := strings.ToLower(strings.TrimSpace(a.sigUI.settingsQuerySig.Get()))
				sections := a.settingsSections(pFn())
				return resolveSection(sections).id == "shortcuts" && query == ""
			}, func() {
				ui.Column().Key("shortcut-toolbar").Style(
					style.Position(style.Absolute), style.Top(topBar()), style.Left(26), style.Right(26),
					style.Height(44), style.Justify(style.Center),
				).Children(func() { a.shortcutTabBar(pFn(), a.settingsShortcutTab) })
			})
		})
	})

	ui.Show(func() bool {
		a.sigUI.dialogRev.Get()
		a.sigUI.rev.Get()
		return a.signIn.inSettings
	}, func() {
		a.signInDialog(pFn())
	})

	var lastToastSeq uint64
	ui.Effect(func() {
		ev := a.sigUI.settingsToastSig.Get()
		if ev.seq > lastToastSeq && ev.title != "" {
			lastToastSeq = ev.seq
			kind := toastTypeInfo
			if ev.isErr {
				kind = toastTypeError
			}
			c.AddToast(ui.Toast{ID: "settings-toast", Title: ev.title, Type: kind})
		}
	})
	appToastViewport(pFn, func() float32 { return sideWidthFn() + 1 }, func() float32 { return 16 }, 380)
}

const (
	settingsSidebarWidth        = 220
	settingsCompactSidebarWidth = 196
	// settingsBottomPad 给视口内的提示留出位置，滚到底时最后一张卡片不会被它盖住。
	settingsBottomPad = 60
)

// settingsAmbientBackdrop 在设置窗内容区顶部铺设与主窗同源的双极氛围微光，静止零耗帧。
func (a *app) settingsAmbientBackdrop(pFn func() palette) {
	var layer ui.Element
	layer = ui.Box().Key("settings-ambient-glow").PassThrough(true).Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		scale := a.settings.glowScale()
		if scale <= 0 {
			return
		}
		pal := ui.Untrack(pFn)
		tint := pal.accent
		if a.pl != nil {
			if tr := a.pl.Current(); tr != nil && tr.Album.ImageURL != "" {
				if art := a.art.get(sized(tr.Album.ImageURL, 400), true); art != nil && !art.failed {
					tint = art.tint
				}
			}
		}
		h, sat, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
		primary := hsvColor(h, min(max(sat*1.08, 0.38), 0.64), 0.58)
		secondary := hsvColor(h+36, min(max(sat*0.95, 0.30), 0.54), 0.54)
		topAlpha := float32(0.15) * scale
		sideAlpha := float32(0.09) * scale
		if !pal.dark {
			topAlpha = 0.075 * scale
			sideAlpha = 0.04 * scale
		}
		p.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: 0.20, Y: 0.04},
			Radius: max(r.W*0.68, 240),
			Oklab:  true,
			Stops: []ui.GradientStop{
				{Color: primary.Alpha(topAlpha), At: 0},
				{Color: primary.Alpha(topAlpha * 0.35), At: 0.52},
				{Color: primary.Alpha(0), At: 1},
			},
		}, 0)
		p.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: 0.84, Y: 0.14},
			Radius: max(r.W*0.52, 180),
			Oklab:  true,
			Stops: []ui.GradientStop{
				{Color: secondary.Alpha(sideAlpha), At: 0},
				{Color: secondary.Alpha(0), At: 1},
			},
		}, 0)
	})
	ui.Effect(func() {
		a.sigUI.settingsRev.Get()
		a.sigUI.trackKeySig.Get()
		a.sigUI.artRev.Get()
		pFn()
		layer.Repaint()
	})
}

// settingsSearch 跨全部设置页面搜索。
func (a *app) settingsSearch(pFn func() palette) {
	field := ui.Row().Style(style.Height(30), style.Radius(9), style.Align(style.Stretch), style.Margin(0, 0, 12, 0))
	field.Style(style.Dynamic(func() style.Attr {
		p := pFn()
		if field.FocusWithin() {
			return style.Of(
				style.Background(popoverColors(p.dark).fill),
				style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: p.accent.Alpha(0.25)}),
				style.BorderWidth(1), style.BorderColor(p.accent),
			)
		}
		return style.Of(style.Background(p.hover), style.BorderWidth(1), style.BorderColor(p.hairline))
	}))
	emptyFn := func() bool { return strings.TrimSpace(a.sigUI.settingsQuerySig.Get()) == "" }
	field.Children(func() {
		// 输入框铺满整个区域并延伸到图标下方，点击任意位置都能聚焦。
		ui.TextInputBase(a.sigUI.settingsQuerySig).
			Placeholder(T("Search")).
			OnChange(func() {
				a.settingsQuery = a.sigUI.settingsQuerySig.Peek()
				a.bumpSettings()
			}).
			Key("search").
			Ref(&a.settingsSearchBox).
			Style(
				style.Grow(1), style.MinWidth(0), style.PaddingStart(29),
				style.PaddingEnd(func() float32 {
					if emptyFn() {
						return 50
					}
					return 9
				}),
				style.FontSize(13),
			).
			Label(T("Search Settings"))
		ui.Icon(iconSearch).Style(
			style.Width(13), style.Height(13),
			style.TextColor(func() style.Color { return pFn().muted }),
			style.Position(style.Absolute), style.Left(9), style.Top(7.5),
		).IgnoreInput(true)
		ui.Show(emptyFn, func() {
			ui.Box().Style(
				style.Position(style.Absolute), style.Right(6), style.Top(5.5),
				style.Height(17), style.Padding(0, 5), style.Radius(5),
				style.Align(style.Center), style.Justify(style.Center),
				style.Background(func() style.Color {
					if pFn().dark {
						return style.RGBA(255, 255, 255, 0.06)
					}
					return style.RGBA(28, 27, 25, 0.06)
				}),
				style.BorderWidth(0.5),
				style.BorderColor(func() style.Color {
					if pFn().dark {
						return style.RGBA(255, 255, 255, 0.14)
					}
					return style.RGBA(28, 27, 25, 0.14)
				}),
			).IgnoreInput(true).Children(func() {
				ui.Text(ui.ShortcutText(ui.Cmd, ui.KeyF)).Style(
					style.FontSize(9.5), style.Font(monoFont), style.FontWeight(600),
					style.TextColor(func() style.Color {
						if pFn().dark {
							return style.RGBA(255, 255, 255, 0.54)
						}
						return style.RGBA(28, 27, 25, 0.52)
					}),
				)
			})
		})
	})
}

// settingsNavItem 打开设置页并退出搜索，选中态带左侧 3px 强调色竖条指示。
func (a *app) settingsNavItem(p palette, sec settingsSection, selected bool) {
	bg := style.Transparent
	hoverBg := p.hover
	color := p.muted
	textCol := p.muted
	weight := 500
	if selected {
		if p.dark {
			bg = style.RGBA(255, 255, 255, 0.09)
		} else {
			bg = style.RGBA(28, 27, 25, 0.07)
		}
		hoverBg = bg
		color = p.accent
		textCol = p.text
		weight = 600
	}
	b := ui.ButtonBase().Key(sec.id).Style(
		style.Height(32), style.Padding(0, 10, 0, 10), style.Gap(9), style.Radius(10),
		style.Align(style.Center), style.Justify(style.Start),
		style.Background(bg),
		style.Hover(style.Background(hoverBg)),
	).FocusRing(false).Label(sec.title)
	b.Children(func() {
		if selected {
			ui.Box().Style(
				style.Position(style.Absolute), style.Left(0), style.Top(8),
				style.Width(3), style.Height(16), style.Radius(2),
				style.Background(p.accent),
			).IgnoreInput(true)
		}
		ui.Icon(sec.icon).Style(style.Width(15), style.Height(15), style.TextColor(color))
		ui.Text(sec.title).Style(
			style.FontSize(13), style.FontWeight(weight), style.TextColor(textCol),
			style.SingleLine(true), style.Shrink(1), style.MinWidth(0),
		)
	})
	b.OnClick(func() {
		a.settingsPage, a.settingsQuery = sec.id, ""
		a.sigUI.settingsQuerySig.Set("")
		a.settingsShortcutSeen = false
		a.endShortcutRecording(true)
		if sec.id == "shortcuts" && len(a.globalShortcutFailed) > 0 {
			a.applyGlobalShortcuts()
		}
		a.bumpSettings()
	})
}

// settingsFinds 在页面名称匹配时选择整页，否则匹配页内项目。
func (a *app) settingsFinds(sec settingsSection, query string) bool {
	if settingsMatch(query, sec.title) {
		return true
	}
	found := false
	sec.build(settingsBuilder{
		row: func(label, desc string, _ func()) {
			found = found || settingsMatch(query, label, desc)
		},
		block: func(text string, _ func()) {
			found = found || settingsMatch(query, text)
		},
		group: func(title string) {
			found = found || settingsMatch(query, title)
		},
	})
	return found
}

type settingsCardBucket struct {
	title string
	items []func()
}

// settingsGroup 按查询过滤分区行，并支持按语义分组拆分为多张独立 Plan C 悬浮玻璃卡片。
func (a *app) settingsGroup(p palette, sec settingsSection, title, query string) {
	if title != "" {
		ui.Text(title).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.muted), style.Margin(6, 4, 0, 4))
	}
	all := query == "" || settingsMatch(query, sec.title)

	// 音源页/快捷键页每项已有自己的卡片，再包一层边框和分隔线会显得很重。
	if sec.plain {
		ui.Column().Key(sec.id).Style(style.Gap(10)).Children(func() {
			sec.build(settingsBuilder{
				row: func(label, desc string, control func()) {
					if all || settingsMatch(query, label, desc) {
						settingsRowView(p, label, desc, control)
					}
				},
				block: func(text string, draw func()) {
					if all || settingsMatch(query, text) {
						draw()
					}
				},
				group: func(string) {},
			})
		})
		return
	}

	buckets := []settingsCardBucket{{}}
	curGroupMatched := false
	sec.build(settingsBuilder{
		group: func(subTitle string) {
			if query != "" {
				curGroupMatched = settingsMatch(query, subTitle)
				return
			}
			curGroupMatched = false
			if len(buckets[len(buckets)-1].items) == 0 && buckets[len(buckets)-1].title == "" {
				buckets[0].title = subTitle
				return
			}
			buckets = append(buckets, settingsCardBucket{title: subTitle})
		},
		row: func(label, desc string, control func()) {
			if all || curGroupMatched || settingsMatch(query, label, desc) {
				buckets[len(buckets)-1].items = append(buckets[len(buckets)-1].items, func() {
					settingsRowView(p, label, desc, control)
				})
			}
		},
		block: func(text string, draw func()) {
			if all || curGroupMatched || settingsMatch(query, text) {
				buckets[len(buckets)-1].items = append(buckets[len(buckets)-1].items, draw)
			}
		},
	})

	surf := settingsCardSurface(p)
	for i, b := range buckets {
		if len(b.items) == 0 {
			continue
		}
		if b.title != "" && query == "" {
			topMargin := float32(0)
			if i > 0 {
				topMargin = 6
			}
			ui.Text(b.title).Style(
				style.FontSize(11.5), style.FontWeight(600), style.TextColor(p.muted),
				style.LetterSpacing(0.2), style.Margin(topMargin, 4, -4, 4),
			)
		}
		key := fmt.Sprintf("%s-card-%d", sec.id, i)
		items := b.items
		ui.Column().Key(key).Style(
			style.Radius(14), style.Background(surf.bg),
			style.BorderWidth(1), style.BorderColor(surf.border),
			style.Shadow(surf.shadow),
		).Dividers(style.Rule{Width: 1, Color: surf.divider}).Children(func() {
			for _, drawItem := range items {
				drawItem()
			}
		})
	}
}

func settingsRowView(p palette, label, desc string, control func()) {
	ui.Row().Style(style.Padding(9, 16), style.Gap(14), style.Align(style.Center), style.MinHeight(42)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(500))
			if desc != "" {
				ui.Text(desc).Style(style.FontSize(12), style.TextColor(p.muted), style.LineHeight(1.4))
			}
		})
		control()
	})
}

// settingsLabRowView 在实验特性标题旁内联紧凑 LABS 微标，避免 640px 下换行成孤立标签。
func settingsLabRowView(p palette, label, desc string, control func()) {
	badgeBg := p.accent.Alpha(0.14)
	badgeBorder := p.accent.Alpha(0.28)
	ui.Row().Style(style.Padding(11, 16), style.Gap(14), style.Align(style.Center), style.MinHeight(48)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
				ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(500), style.Shrink(1), style.MinWidth(0))
				ui.Box().Style(
					style.Height(16), style.Padding(0, 5), style.Radius(4), style.NoShrink(true),
					style.Align(style.Center), style.Justify(style.Center),
					style.Background(badgeBg), style.BorderWidth(0.5), style.BorderColor(badgeBorder),
				).Children(func() {
					ui.Text("LABS").Style(
						style.FontSize(9), style.Font(monoFont), style.FontWeight(700),
						style.LetterSpacing(0.4), style.TextColor(p.accent),
					)
				})
			})
			if desc != "" {
				ui.Text(desc).Style(style.FontSize(12), style.TextColor(p.muted), style.LineHeight(1.4))
			}
		})
		control()
	})
}

// appearancePicker 绘制 3 张可视化迷你主题卡片（System / Light / Dark），总高 <= 82px。
func (a *app) appearancePicker(p palette) {
	modes := []struct{ id, label string }{
		{"system", "System"},
		{"light", "Light"},
		{"dark", "Dark"},
	}
	cur := a.settings.Appearance
	if cur != "light" && cur != "dark" {
		cur = "system"
	}
	ui.Column().Key("appearance-picker").Style(style.Padding(10, 16), style.Gap(8)).Children(func() {
		ui.Text(T("Appearance")).Style(style.FontSize(13.5), style.FontWeight(500))
		ui.Row().Style(style.Gap(10), style.Align(style.Stretch)).Children(func() {
			for _, m := range modes {
				m := m
				selected := cur == m.id
				a.visualOptionCard(p, "appearance-"+m.id, T(m.label), selected, func() {
					a.settings.Appearance = m.id
					a.changed()
				}, func(pt *ui.Painter, r ui.Rect) {
					drawThemeThumbnail(pt, r, m.id, p.accent)
				})
			}
		})
	})
}

// playerStylePicker 绘制 3 张可视化迷你播放器样式卡片（Cover / Vinyl / Cassette），总高 <= 82px。
func (a *app) playerStylePicker(p palette) {
	cur := a.settings.PlayerStyle
	ui.Column().Key("player-style-picker").Style(style.Padding(10, 16), style.Gap(8)).Children(func() {
		ui.Column().Style(style.Gap(2)).Children(func() {
			ui.Text(T("Now Playing Style")).Style(style.FontSize(13.5), style.FontWeight(500))
			ui.Text(T("Show the song playing as its cover, or as a record or a cassette turning as it plays")).
				Style(style.FontSize(12), style.TextColor(p.muted), style.LineHeight(1.35))
		})
		ui.Row().Style(style.Gap(10), style.Align(style.Stretch)).Children(func() {
			for _, ps := range playerStyles {
				ps := ps
				selected := cur == ps.id
				a.visualOptionCard(p, "style-"+ps.id, T(ps.label), selected, func() {
					a.settings.PlayerStyle = ps.id
					a.changed()
					go retroBitmaps() // 播放页显示前已渲染
				}, func(pt *ui.Painter, r ui.Rect) {
					drawPlayerStyleThumbnail(pt, r, ps.id, p)
				})
			}
		})
	})
}

// visualOptionCard 是 Plan C 迷你可视化选择卡片：预览区 54px，底部标题 22px，总高 <= 80px。
func (a *app) visualOptionCard(p palette, key, label string, selected bool, onClick func(), draw func(*ui.Painter, ui.Rect)) {
	borderCol := style.RGBA(28, 27, 25, 0.11)
	cardBg := style.RGBA(28, 27, 25, 0.025)
	hoverBg := style.RGBA(28, 27, 25, 0.05)
	if p.dark {
		borderCol = style.RGBA(255, 255, 255, 0.09)
		cardBg = style.RGBA(255, 255, 255, 0.025)
		hoverBg = style.RGBA(255, 255, 255, 0.055)
	}
	textCol := p.muted
	weight := 500
	borderW := float32(1)
	var shadow style.BoxShadow
	if selected {
		borderCol = p.accent
		borderW = 1.5
		cardBg = p.accent.Alpha(0.08)
		hoverBg = p.accent.Alpha(0.10)
		textCol = p.text
		weight = 600
		shadow = style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 2, Color: p.accent.Alpha(0.16)}
	}
	btn := ui.ButtonBase().Key(key).Label(label).Style(
		style.Grow(1), style.Basis(0), style.MinWidth(0),
		style.Radius(11), style.Padding(4, 4, 5, 4),
		style.Background(cardBg),
		style.Hover(style.Background(hoverBg)),
		style.BorderWidth(borderW), style.BorderColor(borderCol),
		style.Shadow(shadow),
	).FocusRing(false).OnClick(onClick)
	btn.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(5), style.Align(style.Stretch)).Children(func() {
			ui.Box().Style(style.Height(52), style.Radius(7)).Draw(draw)
			ui.Row().Style(style.Justify(style.Center), style.Align(style.Center), style.Height(16)).Children(func() {
				ui.Text(label).Style(
					style.FontSize(11.5), style.FontWeight(weight), style.TextColor(textCol),
					style.SingleLine(true),
				)
			})
		})
	})
}

// drawThemeThumbnail 绘制 Plan C 迷你窗口预览图（System 双拼 / Light 暖白陶瓷 / Dark 深空炭黑）。
func drawThemeThumbnail(pt *ui.Painter, r ui.Rect, mode string, accent style.Color) {
	drawHalf := func(clip ui.Rect, dark bool) {
		pt.Clip(clip, 0, func() {
			bg := style.Hex("#faf9f6")
			rail := style.Hex("#eeeae2")
			card := style.RGBA(255, 255, 255, 0.92)
			line := style.RGBA(28, 27, 25, 0.14)
			dock := style.RGBA(255, 255, 255, 0.94)
			glowAlpha := float32(0.22)
			if dark {
				bg = style.Hex("#101116")
				rail = style.Hex("#1a1c24")
				card = style.RGBA(255, 255, 255, 0.08)
				line = style.RGBA(255, 255, 255, 0.16)
				dock = style.RGBA(34, 36, 46, 0.94)
				glowAlpha = 0.36
			}
			pt.Fill(r, bg, 7)
			// 顶部氛围柔光
			pt.FillRadialGradient(r, ui.RadialGradient{
				Center: ui.Point{X: 0.36, Y: 0.08},
				Radius: r.W * 0.62,
				Oklab:  true,
				Stops: []ui.GradientStop{
					{Color: accent.Alpha(glowAlpha), At: 0},
					{Color: accent.Alpha(0), At: 1},
				},
			}, 7)
			// 左侧悬浮玻璃轨
			railW := max(12, r.W*0.16)
			pt.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 4, W: railW, H: r.H - 8}, rail, 4)
			pt.Fill(ui.Rect{X: r.X + 7, Y: r.Y + 9, W: railW - 6, H: 4}, accent, 2)
			pt.Fill(ui.Rect{X: r.X + 7, Y: r.Y + 16, W: railW - 6, H: 3}, line, 1.5)
			pt.Fill(ui.Rect{X: r.X + 7, Y: r.Y + 22, W: railW - 6, H: 3}, line, 1.5)
			// 中央卡片骨架
			cx := r.X + railW + 9
			cw := max(20, r.W-railW-14)
			pt.Fill(ui.Rect{X: cx, Y: r.Y + 7, W: cw * 0.55, H: 4.5}, line, 2)
			pt.Fill(ui.Rect{X: cx, Y: r.Y + 15, W: cw * 0.44, H: 16}, card, 4)
			pt.Fill(ui.Rect{X: cx + cw*0.50, Y: r.Y + 15, W: cw * 0.50, H: 16}, card, 4)
			// 底部悬浮播放岛
			dockW := max(24, cw*0.86)
			dockX := cx + (cw-dockW)/2
			pt.Fill(ui.Rect{X: dockX, Y: r.Y + r.H - 13, W: dockW, H: 9}, dock, 4.5)
			pt.Fill(ui.Rect{X: dockX + dockW/2 - 4, Y: r.Y + r.H - 11, W: 8, H: 5}, accent, 2.5)
		})
	}
	switch mode {
	case "light":
		drawHalf(r, false)
	case "dark":
		drawHalf(r, true)
	default:
		left := ui.Rect{X: r.X, Y: r.Y, W: r.W / 2, H: r.H}
		right := ui.Rect{X: r.X + r.W/2, Y: r.Y, W: r.W - r.W/2, H: r.H}
		drawHalf(left, false)
		drawHalf(right, true)
		pt.Fill(ui.Rect{X: r.X + r.W/2 - 0.5, Y: r.Y + 2, W: 1, H: r.H - 4}, style.RGBA(128, 128, 128, 0.28), 0)
	}
	rim := style.RGBA(28, 27, 25, 0.10)
	if mode == "dark" {
		rim = style.RGBA(255, 255, 255, 0.12)
	}
	pt.Border(r, rim, 1, 7)
}

// drawPlayerStyleThumbnail 绘制封面 / 黑胶 / 磁带的精致矢量迷你示意。
func drawPlayerStyleThumbnail(pt *ui.Painter, r ui.Rect, id string, pal palette) {
	stageBg := style.RGBA(28, 27, 25, 0.045)
	rim := style.RGBA(28, 27, 25, 0.09)
	if pal.dark {
		stageBg = style.RGBA(10, 11, 16, 0.72)
		rim = style.RGBA(255, 255, 255, 0.08)
	}
	pt.Fill(r, stageBg, 7)
	cx, cy := r.X+r.W/2, r.Y+r.H/2

	switch id {
	case "vinyl":
		// 黑胶唱片：外圈深黑唱片 + 细密高光纹 + 强调色盘芯 + 唱臂
		rad := float32(19)
		disc := ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}
		pt.Shadow(disc, rad, 0, 3, 8, 0, style.RGBA(0, 0, 0, 0.32))
		pt.Fill(disc, style.Hex("#17181d"), rad)
		pt.Border(ui.Rect{X: cx - 15, Y: cy - 15, W: 30, H: 30}, style.RGBA(255, 255, 255, 0.10), 0.75, 15)
		pt.Border(ui.Rect{X: cx - 11, Y: cy - 11, W: 22, H: 22}, style.RGBA(255, 255, 255, 0.08), 0.75, 11)
		pt.Fill(ui.Rect{X: cx - 7, Y: cy - 7, W: 14, H: 14}, pal.accent, 7)
		pt.Fill(ui.Rect{X: cx - 2, Y: cy - 2, W: 4, H: 4}, style.Hex("#17181d"), 2)
		// 金属唱臂
		armCol := style.RGBA(225, 228, 236, 0.75)
		if !pal.dark {
			armCol = style.RGBA(90, 94, 106, 0.72)
		}
		pt.Fill(ui.Rect{X: cx + 16, Y: cy - 16, W: 5, H: 5}, armCol, 2.5)
		pt.Fill(ui.Rect{X: cx + 15, Y: cy - 12, W: 2, H: 21}, armCol, 1)
	case "cassette":
		// 复古磁带：圆角外壳 + 强调色标签条 + 透明磁带窗 + 双卷轴
		cw, ch := float32(52), float32(33)
		body := ui.Rect{X: cx - cw/2, Y: cy - ch/2, W: cw, H: ch}
		shellCol := style.Hex("#262830")
		if !pal.dark {
			shellCol = style.Hex("#3a3c45")
		}
		pt.Shadow(body, 5, 0, 3, 8, 0, style.RGBA(0, 0, 0, 0.25))
		pt.Fill(body, shellCol, 5)
		pt.Border(body, style.RGBA(255, 255, 255, 0.14), 0.8, 5)
		// 顶部彩色标签条
		pt.Fill(ui.Rect{X: body.X + 4, Y: body.Y + 4, W: cw - 8, H: 6}, pal.accent, 2)
		// 磁带视窗与双卷轴
		win := ui.Rect{X: body.X + 9, Y: body.Y + 13, W: cw - 18, H: 11}
		pt.Fill(win, style.Hex("#121318"), 3)
		pt.Fill(ui.Rect{X: cx - 10, Y: win.Y + 2.5, W: 6, H: 6}, style.RGBA(255, 255, 255, 0.82), 3)
		pt.Fill(ui.Rect{X: cx + 4, Y: win.Y + 2.5, W: 6, H: 6}, style.RGBA(255, 255, 255, 0.82), 3)
		pt.Fill(ui.Rect{X: cx - 8.5, Y: win.Y + 4, W: 3, H: 3}, shellCol, 1.5)
		pt.Fill(ui.Rect{X: cx + 5.5, Y: win.Y + 4, W: 3, H: 3}, shellCol, 1.5)
		// 底部磁带孔梯形条
		pt.Fill(ui.Rect{X: cx - 13, Y: body.Y + ch - 5, W: 26, H: 3}, style.RGBA(255, 255, 255, 0.14), 1.5)
	default:
		// 封面艺术：微光背景 + 渐变圆角专辑封面 + 柔和光泽
		pt.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: 0.5, Y: 0.5},
			Radius: 34,
			Oklab:  true,
			Stops: []ui.GradientStop{
				{Color: pal.accent.Alpha(0.32), At: 0},
				{Color: pal.accent.Alpha(0), At: 1},
			},
		}, 7)
		sz := float32(34)
		art := ui.Rect{X: cx - sz/2, Y: cy - sz/2, W: sz, H: sz}
		pt.Shadow(art, 7, 0, 4, 10, 0, style.RGBA(0, 0, 0, 0.30))
		pt.FillGradient(art, ui.LinearGradient{
			From:  pal.accent,
			To:    pal.accent.MixOklab(style.Hex("#181926"), 0.52),
			Angle: 135,
		}, 7)
		pt.Fill(ui.Rect{X: art.X + 7, Y: art.Y + 8, W: 12, H: 12}, style.RGBA(255, 255, 255, 0.24), 6)
		pt.Fill(ui.Rect{X: art.X + 7, Y: art.Y + 24, W: 20, H: 3}, style.RGBA(255, 255, 255, 0.60), 1.5)
		pt.Border(art, style.RGBA(255, 255, 255, 0.22), 0.8, 7)
	}
	pt.Border(r, rim, 1, 7)
}

// accentSwatchPicker 渲染 5 个 Plan C 强调色圆点预设，实时联动主窗与设置窗。
func (a *app) accentSwatchPicker(p palette) {
	ui.Row().Key("accent-picker").Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		for _, pr := range accentPresets {
			pr := pr
			col := pr.light
			if p.dark {
				col = pr.dark
			}
			selected := a.settings.Accent == pr.id
			ringBorder := style.Transparent
			if selected {
				ringBorder = col
			}
			btn := ui.ButtonBase().Key("accent-"+pr.id).Label(T(pr.label)).Tooltip(T(pr.label)).Style(
				style.Width(24), style.Height(24), style.Radius(12),
				style.Align(style.Center), style.Justify(style.Center),
				style.BorderWidth(2), style.BorderColor(ringBorder),
				style.Hover(style.Scale(1.08)),
				style.Pressed(style.Scale(0.92)),
				ui.Animate(btnTransition),
			).FocusRing(false).OnClick(func() {
				if a.settings.Accent != pr.id {
					a.settings.Accent = pr.id
					a.changed()
				}
			})
			btn.Children(func() {
				ui.Box().Style(
					style.Width(16), style.Height(16), style.Radius(8),
					style.Background(col),
					style.Align(style.Center), style.Justify(style.Center),
					style.BorderWidth(0.5), style.BorderColor(style.RGBA(255, 255, 255, 0.28)),
				).Children(func() {
					if selected {
						ui.Box().Style(style.Width(5), style.Height(5), style.Radius(2.5), style.Background(style.RGB(255, 255, 255)))
					}
				})
			})
		}
	})
}

// glowLevelSegmented 渲染单行 4 档分段胶囊：[ Off | Subtle | Balanced | Vivid ]。
func (a *app) glowLevelSegmented(p palette) {
	cur := a.settings.glowLevel()
	trackBg := style.RGBA(28, 27, 25, 0.06)
	activeBg := style.RGBA(255, 255, 255, 0.94)
	activeShadow := style.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: style.RGBA(0, 0, 0, 0.08)}
	if p.dark {
		trackBg = style.RGBA(255, 255, 255, 0.06)
		activeBg = style.RGBA(255, 255, 255, 0.14)
		activeShadow = style.BoxShadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: style.RGBA(0, 0, 0, 0.28)}
	}
	ui.Row().Key("ambient-glow-levels").Style(
		style.Height(28), style.Padding(2), style.Gap(2), style.Radius(8),
		style.Background(trackBg), style.BorderWidth(0.5), style.BorderColor(p.hairline),
	).Children(func() {
		for _, lv := range ambientGlowLevels {
			lv := lv
			selected := cur == lv.id
			bg := style.Transparent
			textCol := p.muted
			weight := 500
			var sh style.BoxShadow
			hoverBg := p.hover
			if selected {
				bg = activeBg
				hoverBg = activeBg
				textCol = p.text
				weight = 600
				sh = activeShadow
			}
			ui.ButtonBase().Key("glow-"+lv.id).Label(T(lv.label)).Style(
				style.Height(24), style.Padding(0, 8), style.Radius(6),
				style.Align(style.Center), style.Justify(style.Center),
				style.Background(bg), style.Shadow(sh),
				style.Hover(style.Background(hoverBg)),
			).FocusRing(false).OnClick(func() {
				if a.settings.glowLevel() != lv.id {
					a.settings.setGlowLevel(lv.id)
					a.changed()
				}
			}).Children(func() {
				ui.Text(T(lv.label)).Style(style.FontSize(11.5), style.FontWeight(weight), style.TextColor(textCol), style.SingleLine(true))
			})
		}
	})
}

// workspaceToggleChip 渲染 Plan C 空间面板开关胶囊。
func (a *app) workspaceToggleChip(p palette, key, label, text string, active bool, onClick func()) {
	bg := style.RGBA(28, 27, 25, 0.045)
	border := p.hairline
	textCol := p.muted
	dotCol := p.faint
	if p.dark {
		bg = style.RGBA(255, 255, 255, 0.045)
	}
	if active {
		bg = p.accent.Alpha(0.14)
		border = p.accent.Alpha(0.45)
		textCol = p.text
		dotCol = p.accent
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		style.Height(28), style.Padding(0, 10), style.Gap(6), style.Radius(8),
		style.Align(style.Center), style.Justify(style.Center),
		style.Background(bg),
		style.BorderWidth(1), style.BorderColor(border),
		style.Hover(style.Background(p.accent.Alpha(0.18))),
		style.Pressed(style.Scale(0.96)),
		ui.Animate(btnTransition),
	).FocusRing(false).OnClick(onClick).Children(func() {
		ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(dotCol))
		ui.Text(text).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(textCol), style.SingleLine(true))
	})
}

// updateRow 显示版本状态与唯一的后续动作；进度条恒占位，状态切换时卡片高度不变。
func (a *app) updateRow(p palette) {
	a.ensureSignals()
	ui.Row().Style(style.Padding(9, 16), style.Gap(14), style.Align(style.Center), style.MinHeight(42)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
			ui.Text(func() string {
				a.sigUI.updateRev.Get()
				text, _, _, _ := a.updateStatus()
				return text
			}).Style(style.FontSize(12.5), style.LineHeight(1.35), style.TextColor(func() style.Color {
				a.sigUI.updateRev.Get()
				if _, bad, _, _ := a.updateStatus(); bad {
					return p.accent
				}
				return p.muted
			}))
			// 轨道与填充始终存在：非下载时都透明，高度不受状态影响。
			ui.Box().Style(
				style.Height(3), style.Radius(2), style.Width(style.Fill), style.Overflow(style.Clip),
				style.Background(func() style.Color {
					a.sigUI.updateRev.Get()
					if _, _, busy, _ := a.updateStatus(); busy {
						return p.hairline
					}
					return style.Transparent
				}),
			).Children(func() {
				ui.Box().Style(
					style.Height(3), style.Radius(2), style.Background(p.accent),
					style.Width(func() style.Length {
						a.sigUI.updateRev.Get()
						_, _, busy, progress := a.updateStatus()
						if !busy || progress <= 0 {
							return style.Px(0)
						}
						return style.Percent(float32(progress * 100))
					}),
				)
			})
		})
		// 右侧动作槽固定宽高：重启按钮、重试与百分比换着出现时行高和文字宽度都不变。
		ui.Row().Style(style.Width(92), style.Height(30), style.Gap(8), style.Align(style.Center), style.Justify(style.End), style.NoShrink(true)).Children(func() {
			ui.Show(func() bool {
				a.sigUI.updateRev.Get()
				return a.upd.ready
			}, func() {
				pillButton(nil, T("Restart"), p.accent, p.onAccent).Key("restart-update").
					Style(style.Height(30), style.Padding(0, 16)).OnClick(a.restartForUpdate)
			})
			ui.Show(func() bool {
				a.sigUI.updateRev.Get()
				return !a.upd.ready && a.upd.err != "" && !a.upd.checking && !a.upd.downloading
			}, func() {
				ui.Button(T("Retry")).Key("retry-update").Style(style.Height(30), style.FontSize(12), style.Padding(0, 12)).
					OnClick(func() { a.checkUpdates(true) })
			})
			ui.Show(func() bool {
				a.sigUI.updateRev.Get()
				return a.upd.downloading
			}, func() {
				ui.Text(func() string {
					a.sigUI.updateRev.Get()
					return a.updateProgressLabel()
				}).Style(style.FontSize(11.5), style.Font(monoFont), style.FontFeatures("tnum"), style.TextColor(p.faint))
			})
		})
	})
}

// settingsSections 只包含当前平台适用的页面。
func (a *app) settingsSections(p palette) []settingsSection {
	s := &a.settings
	var sections []settingsSection
	add := func(group int, id, title string, icon *ui.SVG, build func(b settingsBuilder)) {
		sections = append(sections, settingsSection{id: id, title: title, icon: icon, group: group, build: build})
	}
	addPlain := func(group int, id, title string, icon *ui.SVG, build func(b settingsBuilder)) {
		add(group, id, title, icon, build)
		sections[len(sections)-1].plain = true
	}

	add(0, "general", T("General"), iconSettings, func(b settingsBuilder) {
		b.group(T("Appearance & Canvas"))
		b.block(T("Appearance")+" "+T("System")+" "+T("Light")+" "+T("Dark"), func() {
			a.appearancePicker(p)
		})
		b.row(T("Accent Color"), "", func() {
			a.accentSwatchPicker(p)
		})
		b.row(T("Ambient Canvas Glow"), "", func() {
			a.glowLevelSegmented(p)
		})
		// 材质依赖系统合成器，Linux 只保留不透明外观。
		if windowMaterialAvailable {
			b.row(T("Window Material"), materialDescription(), func() {
				materials := []struct{ id, label string }{{"glass", "Glass"}, {"transparent", "Transparent"}, {"opaque", "Opaque"}}
				labels := make([]string, len(materials))
				for i, m := range materials {
					labels[i] = m.label
				}
				a.settingChoice("material", T("Window Material"), labels, func() int {
					for i, m := range materials {
						if m.id == s.WindowMaterial {
							return i
						}
					}
					return 2
				}, func(i int) {
					s.WindowMaterial = materials[i].id
					a.changed()
				})
			})
			b.row(T("Material Opacity"), T("Higher opacity keeps text easier to read."), func() {
				ui.Row().Style(style.Width(170), style.Gap(8), style.Align(style.Center)).Children(func() {
					a.settingSlider("material-opacity", T("Adjust Material Opacity"),
						materialMinOpacity, materialMaxOpacity, materialOpacityStep, 0,
						func() float64 { return s.materialOpacityValue() },
						func() bool { return !s.materialAdjustable() },
						func(v float64) {
							s.MaterialOpacity = v
							s.MaterialOpacity = s.materialOpacityValue()
							a.changed()
						})
					ui.Text(func() string {
						a.sigUI.settingsRev.Get()
						a.sigUI.rev.Get()
						return fmt.Sprintf("%d%%", int(math.Round(s.materialOpacityValue()*100)))
					}).Style(
						style.Width(36), style.FontSize(11.5), style.Font(monoFont), style.FontFeatures("tnum"), style.SingleLine(true),
						style.TextColor(func() style.Color {
							a.sigUI.settingsRev.Get()
							a.sigUI.rev.Get()
							if !s.materialAdjustable() {
								return p.faint
							}
							return p.muted
						}),
					)
				})
			})
		}
		b.row(T("Wallpaper"), T("Choose a local image for the main window. A copy is kept in the app."), func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				if s.Wallpaper != "" && a.wallpaper.bmp != nil {
					ui.Box().Style(
						style.Width(34), style.Height(24), style.Radius(6),
						style.BorderWidth(1), style.BorderColor(p.hairline), style.NoShrink(true),
					).Draw(func(pt *ui.Painter, r ui.Rect) {
						pt.Image(a.wallpaper.bmp, r, 6)
					})
				}
				ui.Button(T("Choose Wallpaper")).Key("choose-wallpaper").Style(style.Height(28), style.FontSize(12), style.Padding(0, 12)).Disabled(func() bool {
					a.sigUI.settingsRev.Get()
					a.sigUI.rev.Get()
					return a.wallpaper.busy
				}).OnClick(func() {
					a.chooseWallpaper()
				})
				if s.Wallpaper != "" || a.wallpaper.busy {
					ui.Button(T("Remove")).Key("clear-wallpaper").Label(T("Remove Wallpaper")).Style(style.Height(28), style.FontSize(12), style.Padding(0, 10)).Disabled(func() bool {
						a.sigUI.settingsRev.Get()
						a.sigUI.rev.Get()
						return s.Wallpaper == "" && !a.wallpaper.busy
					}).OnClick(func() {
						a.clearWallpaper()
					})
				}
			})
		})
		if a.wallpaper.err != "" {
			b.block(T("Wallpaper"), func() {
				ui.Text(a.wallpaper.err).Style(style.FontSize(12), style.TextColor(p.accent), style.Padding(10, 16))
			})
		}
		if s.Wallpaper != "" {
			b.row(T("Wallpaper Visibility"), T("Lower visibility keeps text easier to read."), func() {
				ui.Row().Style(style.Width(170), style.Gap(8), style.Align(style.Center)).Children(func() {
					a.settingSlider("wallpaper-opacity", T("Adjust Wallpaper Visibility"),
						0, 0.5, 0.05, 0,
						func() float64 { return s.WallpaperOpacity },
						func() bool { return s.Wallpaper == "" },
						func(v float64) {
							s.WallpaperOpacity = v
							a.changed()
						})
					ui.Text(func() string {
						a.sigUI.settingsRev.Get()
						a.sigUI.rev.Get()
						return fmt.Sprintf("%d%%", int(math.Round(s.WallpaperOpacity*100)))
					}).Style(style.Width(34), style.FontSize(11.5), style.Font(monoFont), style.FontFeatures("tnum"), style.TextColor(p.muted), style.SingleLine(true))
				})
			})
		}

		b.group(T("Workspace & Now Playing"))
		b.block(T("Now Playing Style")+" "+T("Cover")+" "+T("Vinyl")+" "+T("Cassette"), func() {
			a.playerStylePicker(p)
		})
		b.row(T("Workspace Layout"), T("Choose which panels stay open in the main window."), func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				a.workspaceToggleChip(p, "pref-sidebar", T("Expanded Sidebar"), T("Sidebar"), s.SidebarExpanded, func() {
					a.setSidebarOpen(!s.SidebarExpanded)
				})
				a.workspaceToggleChip(p, "pref-companion", T("Companion Lyrics Panel"), T("Lyrics Panel"), !s.CompanionHidden, func() {
					a.setCompanionOpen(s.CompanionHidden)
				})
			})
		})

		b.group(T("Window & Language"))
		b.row(T("Language"), "", func() {
			follow := T("Follow System")
			names := []string{follow}
			for _, l := range i18n.Languages {
				names = append(names, l.Name)
			}
			pickLang := func() string {
				for _, l := range i18n.Languages {
					if l.Code == s.Language {
						return l.Name
					}
				}
				return follow
			}
			chosenSig := ui.NewSignal(pickLang())
			ui.Watch(func() uint64 {
				return a.sigUI.settingsRev.Get() + a.sigUI.rev.Get()
			}, func(_, _ uint64) {
				if want := pickLang(); chosenSig.Peek() != want {
					chosenSig.Set(want)
				}
			})
			ui.Select(chosenSig, names).Key("language").Label(T("Language")).Style(style.Width(170)).OnChange(func() {
				chosen := chosenSig.Peek()
				code := i18n.System
				for _, l := range i18n.Languages {
					if l.Name == chosen {
						code = l.Code
					}
				}
				a.setLanguage(code)
			})
		})
		b.row(T("When Closing the Main Window"), "", func() {
			labels := make([]string, len(closeActions))
			for i, action := range closeActions {
				labels[i] = action.label
			}
			a.settingChoice("close-action", T("When Closing the Main Window"), labels, func() int {
				for i, action := range closeActions {
					if action.id == s.CloseAction {
						return i
					}
				}
				return 0
			}, func(i int) {
				s.CloseAction = closeActions[i].id
				a.changed()
			})
		})
		// 仅 macOS 可选图标位置，其他平台固定使用托盘。
		if runtime.GOOS == "darwin" {
			b.row(T("App Icon"), T("Shown in the menu bar, it opens the window again after you close it"), func() {
				labels := make([]string, len(appIcons))
				for i, ic := range appIcons {
					labels[i] = ic.label
				}
				a.settingChoice("app-icon", T("App Icon"), labels, func() int {
					for i, ic := range appIcons {
						if ic.id == s.AppIcon {
							return i
						}
					}
					return 0
				}, func(i int) {
					s.AppIcon = appIcons[i].id
					a.changed()
					a.changeAppIcon()
				})
			})
		}

		// 更新在后台静默完成；这里只有开关和一行状态，健康时不占额外空间。
		// 开发版与包管理器安装的版本不能自更新，整张卡片都不出现。
		if a.upd.unsupported {
			return
		}
		b.group(T("Updates"))
		b.row(T("Automatic Updates"), T("Downloads and installs updates in the background. Playback isn't interrupted."), func() {
			a.settingSwitch("auto-update", T("Automatic Updates"), func() bool { return !s.NoAutoUpdate },
				func() bool { return a.upd.unsupported }, func(on bool) {
					s.NoAutoUpdate = !on
					a.changed()
					if on {
						a.checkUpdates(false)
					}
				})
		})
		b.block(T("Updates"), func() { a.updateRow(p) })
	})

	// 独立桌面歌词只在 Windows 提供，其他平台核实窗口能力后再开放。
	if desktopLyricsAvailable() {
		add(0, "desktop-lyrics", T("Desktop Lyrics"), iconLyrics, func(b settingsBuilder) {
			// 开关在播放栏和托盘，设置页只负责样式；悬停歌词窗口也能直接调整。
			b.block(T("Turn on Desktop Lyrics from the player bar; hover the lyrics to change them."), func() {
				ui.Text(T("Turn on Desktop Lyrics from the player bar; hover the lyrics to change them.")).
					Style(style.FontSize(12), style.TextColor(p.muted), style.LineHeight(1.5), style.Padding(12, 16))
			})
			b.row(T("Lyrics Scroll Mode"), "", func() {
				labels := make([]string, len(desktopLyricModes))
				for i, mode := range desktopLyricModes {
					labels[i] = mode.label
				}
				a.settingChoice("lyrics-mode", T("Lyrics Scroll Mode"), labels, func() int {
					return desktopLyricsModeIndex(s.desktopLyricsModeID())
				}, func(i int) {
					s.DesktopLyricsMode = desktopLyricModes[i].id
					a.changed()
				})
			})
			b.row(T("Desktop Lyrics Lines"), T("One line shows the current lyric; two also show the next."), func() {
				a.settingChoice("lyrics-lines", T("Desktop Lyrics Lines"), []string{"One Line", "Two Lines"}, func() int {
					if s.DesktopLyricsSingle {
						return 0
					}
					return 1
				}, func(i int) {
					s.DesktopLyricsSingle = i == 0
					a.changed()
				})
			})
			b.row(T("Desktop Lyrics Appearance"), "", func() {
				labels := make([]string, len(desktopLyricAppearances))
				for i, appearance := range desktopLyricAppearances {
					labels[i] = appearance.label
				}
				a.settingChoice("lyrics-appearance", T("Desktop Lyrics Appearance"), labels, func() int {
					return desktopLyricsAppearanceIndex(s.desktopLyricsAppearanceID())
				}, func(i int) {
					s.DesktopLyricsAppearance = desktopLyricAppearances[i].id
					a.changed()
				})
			})
			b.row(T("Font Size"), "", func() {
				ui.Row().Style(style.Width(170), style.Gap(8), style.Align(style.Center)).Children(func() {
					a.settingSlider("desktop-lyrics-size", T("Desktop Lyrics Font Size"),
						desktopLyricsMinSize, desktopLyricsMaxSize, 1, 0,
						func() float64 { return s.desktopLyricsSize() },
						nil,
						func(v float64) {
							s.DesktopLyricsSize = v
							a.changed()
						})
					ui.Text(func() string {
						a.sigUI.settingsRev.Get()
						a.sigUI.rev.Get()
						return fmt.Sprintf("%dpx", int(math.Round(s.desktopLyricsSize())))
					}).Style(style.Width(34), style.FontSize(11.5), style.Font(monoFont), style.FontFeatures("tnum"), style.TextColor(p.muted), style.SingleLine(true))
				})
			})
			b.row(T("Text Color"), "", func() {
				labels := make([]string, len(desktopLyricColors))
				for i, color := range desktopLyricColors {
					labels[i] = color.label
				}
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					swatchCol := a.desktopLyricsAccent()
					ui.Box().Style(
						style.Width(14), style.Height(14), style.Radius(7), style.NoShrink(true),
						style.Background(swatchCol), style.BorderWidth(1), style.BorderColor(p.hairline),
					)
					a.settingChoice("desktop-lyrics-color", T("Text Color"), labels, func() int {
						return desktopLyricsColorIndex(s.DesktopLyricsColor)
					}, func(i int) {
						s.DesktopLyricsColor = desktopLyricColors[i].id
						a.changed()
					})
				})
			})
			if s.DesktopLyricsColor == "custom" {
				b.row(T("Custom Lyrics Color"), "", func() {
					saved := s.DesktopLyricsCustomColor
					textSig := ui.NewSignal(s.DesktopLyricsCustomColor)
					ui.Watch(func() uint64 {
						return a.sigUI.settingsRev.Get() + a.sigUI.rev.Get()
					}, func(_, _ uint64) {
						if saved != s.DesktopLyricsCustomColor {
							saved = s.DesktopLyricsCustomColor
							textSig.Set(saved)
						}
					})
					ui.Box().Key("desktop-lyrics-custom").Children(func() {
						ui.TextInput(textSig).Placeholder("#rrggbb").OnChange(func() {
							if hex, ok := desktopLyricsHex(textSig.Peek()); ok {
								s.DesktopLyricsCustomColor, saved = hex, hex
								a.changed()
							}
						}).Key("desktop-lyrics-hex").Style(style.Width(110)).Label(T("Custom Lyrics Color"))
					})
				})
			}
			b.row(T("Always on Top"), "", func() {
				a.settingSwitch("desktop-lyrics-top", T("Always on Top"), func() bool {
					return !s.DesktopLyricsBelow
				}, nil, func(on bool) {
					s.DesktopLyricsBelow = !on
					a.changed()
				})
			})
			b.row(T("Show Only Over Windows"), T("Hide the lyrics when another app is full screen."), func() {
				a.settingSwitch("desktop-lyrics-windowed", T("Show Only Over Windows"), func() bool {
					return s.DesktopLyricsWindowedOnly
				}, nil, func(on bool) {
					s.DesktopLyricsWindowedOnly = on
					a.changed()
				})
			})
			noticeText := Tf("Lock from the lyrics toolbar. Unlock with %s or the tray menu.", desktopLyricsRecoveryKey)
			b.block(noticeText, func() {
				ui.Text(noticeText).Style(style.FontSize(12), style.TextColor(p.muted), style.LineHeight(1.5), style.Padding(12, 16))
			})
		})
	}

	// 灵动岛设置仅在 macOS 显示。
	if a.notch != nil {
		add(0, "notch", T("Notch Player"), iconLaptop, func(b settingsBuilder) {
			b.row(T("Show the Notch Player"), T("A small player at the notch on top of the screen, which opens as the pointer rests on it"), func() {
				a.settingSwitch("notch", T("Show the Notch Player"), func() bool {
					return s.Notch
				}, nil, func(on bool) {
					s.Notch = on
					a.changed()
				})
			})
			b.row(T("Show Activity While Playing"), T("The cover and levels beside the notch, which can cover menu bar icons there"), func() {
				a.settingSwitch("activity", T("Show Activity While Playing"), func() bool {
					return s.NotchActivity
				}, func() bool {
					return !s.Notch
				}, func(on bool) {
					s.NotchActivity = on
					a.changed()
				})
			})
			b.row(T("Keep It Showing Without a Notch"), T("When off, move the pointer to the top center of the screen to bring it up, without covering the menu bar"), func() {
				a.settingSwitch("virtual", T("Keep It Showing Without a Notch"), func() bool {
					return s.NotchVirtual
				}, func() bool {
					return !s.Notch
				}, func(on bool) {
					s.NotchVirtual = on
					a.changed()
				})
			})
		})
	}

	addPlain(1, "sources", T("Music Sources"), iconNote, func(b settingsBuilder) {
		var names []string
		for _, lib := range a.allLibs {
			names = append(names, lib.name())
		}
		b.block(strings.Join(names, " "), func() {
			for _, lib := range a.allLibs {
				if lib.id == local.ID {
					if a.local != nil {
						a.localCard(lib, p)
					}
				} else {
					a.sourceCard(lib, p, a.promptSettingsSignIn)
				}
			}
		})
	})

	add(1, "playback", T("Playback"), iconVolume, func(b settingsBuilder) {
		b.row(T("Clicking a Track"), T("Keep the queue to insert a new track next and play it immediately. Play All still replaces the queue."), func() {
			a.settingChoice("track-click", T("Clicking a Track"), []string{"Replace with Current List", "Keep Existing Queue"}, func() int {
				if s.KeepQueue {
					return 1
				}
				return 0
			}, func(i int) {
				s.KeepQueue = i == 1
				a.changed()
			})
		})
		b.row(T("Quality"), T("What's asked of sources that have a choice, from the next song on"), func() {
			labels := make([]string, len(qualityLevels))
			for i, q := range qualityLevels {
				labels[i] = q.label
			}
			a.settingChoice("quality", T("Quality"), labels, func() int {
				for i, q := range qualityLevels {
					if q.level == s.Quality {
						return i
					}
				}
				return 1
			}, func(i int) {
				s.Quality = qualityLevels[i].level
				a.changed()
			})
		})
		if a.anyCan("comments") {
			b.row(T("Top Comments in Quiet Parts"), T("In intros, breaks and outros, a song's top comments show in place of the lyrics"), func() {
				a.settingSwitch("hot-comments", T("Top Comments in Quiet Parts"), func() bool {
					return s.HotComments
				}, nil, func(on bool) {
					s.HotComments = on
					a.changed()
				})
			})
		}
		b.row(T("Even Out Loudness"), T("Adjust each song's volume by what its source measured of it, for them to sound as loud as each other"), func() {
			a.settingSwitch("normalize", T("Even Out Loudness"), func() bool {
				return s.Normalize
			}, nil, func(on bool) {
				s.Normalize = on
				a.pl.SetVolume(a.volume)
				a.changed()
			})
		})
	})

	add(1, "cache", T("Cache"), iconDatabase, func(b settingsBuilder) {
		b.block(T("Song Cache")+" "+a.cacheUsage(), func() {
			limitBytes := int64(s.CacheMB) * 1024 * 1024
			ratio := float32(0)
			if limitBytes > 0 && a.cacheUsed > 0 {
				ratio = min(1, float32(a.cacheUsed)/float32(limitBytes))
			}
			limitLabel := T("Off")
			for _, l := range cacheLimits {
				if l.mb == s.CacheMB {
					limitLabel = T(l.label)
					break
				}
			}
			trackBg := style.RGBA(28, 27, 25, 0.10)
			if p.dark {
				trackBg = style.RGBA(255, 255, 255, 0.10)
			}
			ui.Column().Style(style.Padding(12, 16), style.Gap(8)).Children(func() {
				ui.Row().Style(style.Align(style.Baseline), style.Gap(8)).Children(func() {
					ui.Text(T("Storage Used")).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.muted), style.Grow(1))
					ui.Text(fmt.Sprintf("%s / %s", a.cacheUsage(), limitLabel)).Style(
						style.FontSize(12), style.Font(monoFont), style.FontFeatures("tnum"), style.TextColor(p.text),
					)
				})
				ui.Box().Style(style.Height(6), style.Radius(3), style.Background(trackBg)).Children(func() {
					if ratio > 0 {
						ui.Box().Style(style.Height(6), style.Radius(3), style.Width(style.Percent(max(2, ratio*100))), style.Background(p.accent))
					}
				})
			})
		})
		b.row(T("Song Cache"), Tf("Songs from elsewhere are kept here to play again at once, without the network. %s", a.cacheUsage()), func() {
			labels := make([]string, len(cacheLimits))
			for i, l := range cacheLimits {
				labels[i] = l.label
			}
			a.settingChoice("cache", T("Song Cache"), labels, func() int {
				for i, l := range cacheLimits {
					if l.mb == s.CacheMB {
						return i
					}
				}
				return 2
			}, func(i int) {
				s.CacheMB = cacheLimits[i].mb
				a.changed()
				a.applyCacheLimit()
			})
		})
		b.row(T("Clear the Cache"), T("Delete all the songs kept here"), func() {
			ui.Button(T("Clear")).Key("clear-cache").Disabled(func() bool {
				a.sigUI.settingsRev.Get()
				a.sigUI.rev.Get()
				return a.cacheUsed <= 0
			}).OnClick(func() {
				a.clearCache()
			})
		})
	})

	if a.captionsShown() && a.anyCan("shows") {
		add(1, "podcasts", T("Podcasts"), iconPodcast, func(b settingsBuilder) { a.captionSettings(b.row) })
	}

	addPlain(2, "shortcuts", T("Keyboard Shortcuts"), iconKeyboard, func(b settingsBuilder) {
		a.shortcutSettings(p, b.block, strings.ToLower(strings.TrimSpace(a.settingsQuery)))
	})

	add(2, "experiments", T("Experiments"), iconFlask, func(b settingsBuilder) {
		b.block(T("Smoke on the Progress Bar")+" "+T("The progress bar turns into a light trailing smoke, moving with the music. Uses a little more power."), func() {
			settingsLabRowView(p, T("Smoke on the Progress Bar"), T("The progress bar turns into a light trailing smoke, moving with the music. Uses a little more power."), func() {
				a.settingSwitch("smoke", T("Smoke on the Progress Bar"), func() bool {
					return s.Smoke
				}, nil, func(on bool) {
					s.Smoke = on
					a.changed()
				})
			})
		})
		b.block(T("Fog Backdrop")+" "+T("Now Playing's backdrop turns into fog in the cover's colors, rising with the bass. Still being polished; uses a little more power."), func() {
			settingsLabRowView(p, T("Fog Backdrop"), T("Now Playing's backdrop turns into fog in the cover's colors, rising with the bass. Still being polished; uses a little more power."), func() {
				a.settingSwitch("fog", T("Fog Backdrop"), func() bool {
					return s.Fog
				}, nil, func(on bool) {
					s.Fog = on
					a.changed()
				})
			})
		})
		b.block(T("Grow From the Cover")+" "+T("Now Playing opens out of the cover in the player bar and shrinks back into it, rather than sliding up from the bottom"), func() {
			settingsLabRowView(p, T("Grow From the Cover"), T("Now Playing opens out of the cover in the player bar and shrinks back into it, rather than sliding up from the bottom"), func() {
				a.settingSwitch("grow-from-cover", T("Grow From the Cover"), func() bool {
					return s.GrowFromCover
				}, nil, func(on bool) {
					s.GrowFromCover = on
					a.changed()
				})
			})
		})
	})

	return sections
}

// anyCan 检查是否任一音源支持指定能力。
func (a *app) anyCan(what string) bool {
	for _, lib := range a.libs {
		if lib.can(what) {
			return true
		}
	}
	return false
}

// setupNotice 返回音源需要完成的设置：优先使用音源给出的原因。
func setupNotice(lib *library) string {
	if lib.setupReason != "" {
		return lib.setupReason
	}
	return Tf("%s needs setting up first", lib.name())
}

func (a *app) sourceEnabled(lib *library) bool { return slices.Contains(a.libs, lib) }

// sourceSwitch 启停音源，但不能停用最后一个。
func (a *app) sourceSwitch(lib *library) {
	a.settingSwitch("enabled", Tf("Enable %s", lib.name()), func() bool {
		return a.sourceEnabled(lib)
	}, func() bool {
		return a.sourceEnabled(lib) && len(a.libs) == 1
	}, func(on bool) {
		a.setSourceEnabled(lib, on)
	})
}
