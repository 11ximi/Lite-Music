package app

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
)

const (
	desktopLyricsWidth       = 900
	desktopLyricsHeight      = 220
	desktopLyricsMinSize     = 14
	desktopLyricsMaxSize     = 48
	desktopLyricsDefaultSize = 26
	// 工具栏在窗口底部的固定高度以及它和歌词的间距。
	// 歌词画布据此下移，避免小字号时二者之间空出大片区域。
	desktopLyricsToolbarHeight = 44
	desktopLyricsToolbarGap    = 14
	desktopLyricsPadding       = 10
	// 自定义颜色面板的高度，面板展开时歌词画布需要为它让出位置。
	desktopLyricsColorPanelHeight = 48
)

// desktopLyricColors 是桌面歌词当前行的预设颜色；设置里保存 id。
var desktopLyricColors = []struct{ id, hex, label string }{
	{"theme", "", N("Theme Accent")},
	{"moon", "#e8edf5", N("Moon")},
	{"sand", "#e6d5b8", N("Sand")},
	{"amber", "#ffd479", N("Amber")},
	{"mint", "#9bf6d5", N("Mint")},
	{"sky", "#8ecbff", N("Sky Blue")},
	{"pink", "#ffb3d1", N("Pink")},
	{"custom", "", N("Custom Color")},
}

var desktopLyricAppearances = []struct{ id, label string }{
	{"dark", N("Dark")},
	{"light", N("Light")},
}

// desktopLyricsAvailable 表示首版只在 Windows 提供独立歌词窗口；
// 其他平台需要先核实透明、穿透和窗口层级后再开放。测试可替换它以检查入口。
var desktopLyricsAvailable = func() bool { return runtime.GOOS == "windows" }

// desktopLyricsSize 返回限制在可选范围内的字号，旧设置没有该字段时使用默认值。
func (s settings) desktopLyricsSize() float64 {
	if s.DesktopLyricsSize < desktopLyricsMinSize || s.DesktopLyricsSize > desktopLyricsMaxSize {
		return desktopLyricsDefaultSize
	}
	return s.DesktopLyricsSize
}

func (s settings) desktopLyricsAppearanceID() string {
	if s.DesktopLyricsAppearance == "light" {
		return "light"
	}
	return "dark"
}

func desktopLyricsAppearanceIndex(id string) int {
	for i, a := range desktopLyricAppearances {
		if a.id == id {
			return i
		}
	}
	return 0
}

func desktopLyricsColorIndex(id string) int {
	for i, c := range desktopLyricColors {
		if c.id == id {
			return i
		}
	}
	return 0
}

// desktopLyricsLook 是样式、明暗和文字颜色组合出的绘制颜色。
type desktopLyricsLook struct {
	light  bool
	accent style.Color

	current, next, muted, shadow style.Color
	panel, border, text          style.Color
}

func (a *app) desktopLyricsLook() desktopLyricsLook {
	s := a.settings
	look := desktopLyricsLook{accent: a.desktopLyricsAccent()}
	if s.desktopLyricsAppearanceID() == "light" {
		look.light = true
		// 浅色桌面上白字看不清，把预设颜色压暗后再用。
		look.current = look.accent.MixOklab(style.Hex("#111111"), 0.55)
		look.next = style.RGBA(28, 28, 32, 0.55)
		look.muted = style.RGBA(28, 28, 32, 0.45)
		look.shadow = style.RGBA(255, 255, 255, 0.7)
		look.panel = style.RGBA(255, 255, 255, 0.8)
		look.border = style.RGBA(0, 0, 0, 0.1)
		look.text = style.RGBA(20, 20, 22, 0.88)
		return look
	}
	look.current = look.accent
	look.next = style.RGBA(255, 255, 255, 0.55)
	look.muted = style.RGBA(255, 255, 255, 0.45)
	look.shadow = style.RGBA(0, 0, 0, 0.55)
	look.panel = style.RGBA(12, 12, 14, 0.64)
	look.border = style.RGBA(255, 255, 255, 0.12)
	look.text = style.RGBA(255, 255, 255, 0.9)
	return look
}

// applyDesktopLyrics 按设置创建或销毁独立歌词窗口；测试和未就绪时没有主窗口，不创建。
func (a *app) applyDesktopLyrics() {
	if a.win == nil || !desktopLyricsAvailable() {
		return
	}
	switch {
	case a.settings.DesktopLyrics && a.lyricsWin == nil:
		a.openDesktopLyrics()
	case !a.settings.DesktopLyrics && a.lyricsWin != nil:
		a.lyricsWin.Destroy()
		a.lyricsWin = nil
		a.releaseDesktopLyricsUnlock()
	case !a.settings.DesktopLyrics:
		a.releaseDesktopLyricsUnlock()
	}
	if a.lyricsWin != nil {
		a.lyricsWin.SetIgnoreMouseEvents(a.settings.DesktopLyricsLocked)
		a.desktopApplyTop()
	}
}

// openDesktopLyrics 创建无边框、透明歌词窗口，位置按显示器记忆恢复。
func (a *app) openDesktopLyrics() {
	r := desktopLyricsRestore(a.settings, mygo.Screen.Displays())
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:             T("Desktop Lyrics"),
		Width:             desktopLyricsWidth,
		Height:            desktopLyricsHeight,
		X:                 r.X,
		Y:                 r.Y,
		Hidden:            true,
		Frameless:         true,
		Transparent:       true,
		AlwaysOnTop:       !a.settings.DesktopLyricsBelow,
		SkipTaskbar:       true,
		DisableShadow:     true,
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		BackgroundColor:   "transparent",
		Content:           ui.View(a.desktopLyricsView),
	})
	// 歌词窗口没有关闭按钮；Alt+F4 等也不应关掉它，只能从播放栏、设置或托盘关闭。
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
		}
	})
	win.OnClosed(func() {
		desktopLyricsCancelPickColor()
		if a.desktop.stop != nil {
			a.desktop.stop()
			a.desktop.stop = nil
		}
		if a.desktop.offDisplays != nil {
			a.desktop.offDisplays()
			a.desktop.offDisplays = nil
		}
		a.desktop.modeMenu = false
		a.desktop.colors = false
		a.lyricsWin = nil
		a.desktopDismissNotice()
		a.releaseDesktopLyricsUnlock()
	})
	a.lyricsWin = win
	a.desktop.stop = watchDesktopLyricsWindow(win, a.desktopSaveLyricsPosition, a.desktopForegroundChanged)
	a.desktop.offDisplays = mygo.Screen.OnDisplaysChanged(a.desktopDisplaysChanged)
	// 显示时不抢走当前应用的焦点；全屏时按设置隐藏。
	a.desktopForegroundChanged()
	win.SetIgnoreMouseEvents(a.settings.DesktopLyricsLocked)
	if a.settings.DesktopLyricsLocked {
		// 上次退出时仍锁定，注册解锁按键并提示一次解锁方式。
		a.desktopLockNotice()
	}
}

// setDesktopLyrics 打开或关闭桌面歌词，并让托盘勾选状态与设置一致。
// 界面的开关会先改设置再调用，所以这里不因值相同而提前返回。
func (a *app) setDesktopLyrics(on bool) {
	a.settings.DesktopLyrics = on
	if !on {
		// 关闭歌词同时解除锁定，否则下次打开会无法交互。
		a.settings.DesktopLyricsLocked = false
		a.desktopDismissNotice()
		a.releaseDesktopLyricsUnlock()
	}
	a.changed()
	a.applyDesktopLyrics()
	a.refreshTray()
}

// setDesktopLyricsLocked 切换鼠标穿透。锁定时注册固定快捷键并提示解锁方式，
// 解锁入口只有这个快捷键和托盘菜单。
func (a *app) setDesktopLyricsLocked(locked bool) {
	a.settings.DesktopLyricsLocked = locked
	if locked {
		a.desktop.colors = false
		a.desktopLockNotice()
	} else {
		a.desktopDismissNotice()
		a.releaseDesktopLyricsUnlock()
	}
	a.changed()
	if a.lyricsWin != nil {
		a.lyricsWin.SetIgnoreMouseEvents(locked)
	}
	a.refreshTray()
}

// desktopLyricsView 只画歌词和悬停工具栏，不绘制背景，让桌面从透明窗口透出来。
func (a *app) desktopLyricsView() {
	c := ui.Current()
	themeFor := func(look desktopLyricsLook) *ui.Theme {
		base := ui.DarkTheme()
		if look.light {
			base = ui.LightTheme()
		}
		theme := *base
		theme.Font = brandFont
		return &theme
	}
	initLook := a.desktopLyricsLook()
	lookSig := ui.NewSignal(initLook)
	chrome := ui.NewSignalFunc(themeFor(initLook), func(x, y *ui.Theme) bool { return reflect.DeepEqual(x, y) })
	tickSig := ui.NewSignal(uint64(0))
	hoveredSig := ui.NewSignal(false)
	modeMenuSig := ui.NewSignal(a.desktop.modeMenu)
	colorsSig := ui.NewSignal(a.desktop.colors)

	c.Root().Style(style.Background(style.Transparent))

	ui.Watch(func() uint64 { return a.watchModel() }, func(_, _ uint64) {
		look := a.desktopLyricsLook()
		lookSig.Set(look)
		chrome.Set(themeFor(look))
		c.Root().Style(style.Background(style.Transparent))
		if a.settings.DesktopLyricsLocked {
			a.desktop.colors = false
			a.desktop.modeMenu = false
		}
		if colorsSig.Peek() != a.desktop.colors {
			colorsSig.Set(a.desktop.colors)
		}
		if modeMenuSig.Peek() != a.desktop.modeMenu {
			modeMenuSig.Set(a.desktop.modeMenu)
		}
	})
	ui.Watch(modeMenuSig.Get, func(open, _ bool) {
		a.desktop.modeMenu = open
	})

	ui.Themed(chrome).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Transparent)).Children(func() {
		var root ui.Element
		root = ui.Column().Ref(&root).Style(
			style.Width(style.Fill), style.Height(style.Fill),
			style.Justify(style.Start), style.Align(style.Center),
			style.Padding(desktopLyricsPadding, 28),
		).DragWindow().Label(T("Desktop Lyrics")).OnHover(func(in bool) {
			hoveredSig.Set(in)
		})
		// 指针移入歌词窗口时显示样式工具栏；焦点仍在工具栏里时保持显示，
		// 以免输入十六进制颜色时移开指针就把它藏起来。锁定时窗口不接收指针，从托盘或快捷键恢复。
		hoverFn := func() bool {
			return hoveredSig.Get() || (root.Valid() && root.FocusWithin()) || modeMenuSig.Get()
		}
		ui.Watch(hoverFn, func(hover, _ bool) {
			if !hover && colorsSig.Peek() {
				a.desktop.colors = false
				colorsSig.Set(false)
			}
		})
		// 工具栏收起时把歌词画布压在工具栏上方，悬停出现工具栏也不会推动歌词；
		// 展开自定义颜色面板时整体上移，避免面板遮住正在调色的当前行。
		// 最大字号下画布已靠近顶部，上移量以不裁掉歌词为限。
		spaceFn := func() float32 {
			a.watchModel()
			size := float32(a.settings.desktopLyricsSize())
			bottom := float32(desktopLyricsPadding + desktopLyricsToolbarHeight + desktopLyricsToolbarGap)
			space := float32(desktopLyricsHeight) - bottom - desktopLyricsPadding - desktopLyricsCanvasHeight(size, a.settings.DesktopLyricsSingle)
			if colorsSig.Get() {
				space -= min(desktopLyricsColorPanelHeight+6, space)
			}
			return max(0, space)
		}
		root.Children(func() {
			ui.Box().Key("lyrics-space").Style(
				style.Height(func() style.Length { return style.Px(spaceFn()) }),
				style.NoShrink(true),
			)
			a.drawDesktopLyrics(lookSig, tickSig)
			ui.Show(func() bool {
				a.watchModel()
				return !a.settings.DesktopLyricsLocked && hoverFn()
			}, func() {
				a.desktopLyricsToolbar(lookSig, modeMenuSig, colorsSig)
			})
			ui.Show(func() bool {
				a.watchModel()
				return a.settings.DesktopLyricsLocked && a.desktop.notice != ""
			}, func() {
				ui.Row().Key("lyrics-lock-notice").Style(
					style.Position(style.Absolute), style.Bottom(10), style.Left(0), style.Right(0), style.Justify(style.Center),
				).Children(func() {
					ui.Text(func() string {
						a.watchModel()
						return a.desktop.notice
					}).Style(
						style.FontSize(12),
						style.TextColor(func() style.Color { return lookSig.Get().text }),
						style.Padding(6, 12), style.Radius(8),
						style.Background(func() style.Color { return lookSig.Get().panel }),
					)
				})
			})
		})
	})
}

// desktopLyricsToolbar 复用菜单和分段选择器，次要选项按需展开，避免悬停时堆满窗口。
func (a *app) desktopLyricsToolbar(lookSig *ui.Signal[desktopLyricsLook], modeMenuSig, colorsSig *ui.Signal[bool]) {
	s := &a.settings
	outer := ui.Column().Key("lyrics-toolbar").Style(
		style.Position(style.Absolute), style.Bottom(desktopLyricsPadding), style.Left(0), style.Right(0),
		style.Align(style.Center), style.Gap(6),
	)
	outer.Children(func() {
		ui.Show(colorsSig.Get, func() {
			ui.Row().Key("lyrics-color-panel").Style(
				style.Height(desktopLyricsColorPanelHeight), style.Padding(10, 14), style.Gap(10),
				style.Align(style.Center), style.Radius(14),
				style.Background(func() style.Color { return lookSig.Get().panel }),
				style.BorderWidth(1),
				style.BorderColor(func() style.Color { return lookSig.Get().border }),
			).Children(func() { a.desktopLyricsStyleControls(lookSig) })
		})
		ui.Row().Key("tools").Style(
			style.Gap(8), style.Padding(6, 10), style.Height(desktopLyricsToolbarHeight),
			style.Align(style.Center), style.Radius(14),
			style.Background(func() style.Color { return lookSig.Get().panel }),
			style.BorderWidth(1),
			style.BorderColor(func() style.Color { return lookSig.Get().border }),
		).Children(func() {
			modeBtn := ui.ButtonBase().Key("lyrics-mode").Style(style.Padding(5, 9), style.Radius(8)).Label(T("Lyrics Scroll Mode"))
			modeBtn.Children(func() {
				ui.Text(func() string {
					a.watchModel()
					return T(desktopLyricModes[desktopLyricsModeIndex(s.desktopLyricsModeID())].label) + " ▾"
				}).Style(style.FontSize(12), style.TextColor(func() style.Color { return lookSig.Get().text }))
			})
			modeBtn.PopoverMenuButton(func(m *ui.Menu) {
				for _, mode := range desktopLyricModes {
					mode := mode
					m.Item(T(mode.label)).Radio(s.desktopLyricsModeID() == mode.id).OnClick(func() {
						s.DesktopLyricsMode = mode.id
						a.changed()
					})
				}
			}, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Side: ui.SideTop, Align: style.Start},
				Open:      modeMenuSig,
			})

			linesAt := func() int {
				if s.DesktopLyricsSingle {
					return 0
				}
				return 1
			}
			linesSig := ui.NewSignal(linesAt())
			ui.Watch(func() int {
				a.watchModel()
				return linesAt()
			}, func(v, _ int) {
				if linesSig.Peek() != v {
					linesSig.Set(v)
				}
			})
			ui.Segmented(linesSig, T("One Line"), T("Two Lines")).Key("lyrics-lines").Label(T("Desktop Lyrics Lines")).OnChange(func() {
				s.DesktopLyricsSingle = linesSig.Peek() == 0
				a.changed()
			})

			ui.Button(func() string {
				a.watchModel()
				if s.desktopLyricsAppearanceID() == "light" {
					return T("Light")
				}
				return T("Dark")
			}).Key("lyrics-appearance").Label(T("Desktop Lyrics Appearance")).OnClick(func() {
				if s.desktopLyricsAppearanceID() == "light" {
					s.DesktopLyricsAppearance = "dark"
				} else {
					s.DesktopLyricsAppearance = "light"
				}
				a.changed()
			})

			colorBtn := ui.ButtonBase().Key("lyrics-colors").Style(style.Padding(7), style.Radius(8)).Label(T("Text Color"))
			colorBtn.Children(func() {
				ui.Box().Style(
					style.Width(16), style.Height(16), style.Radius(8),
					style.Background(func() style.Color { return lookSig.Get().accent }),
					style.BorderWidth(1),
					style.BorderColor(func() style.Color { return lookSig.Get().text.Alpha(0.5) }),
				)
			})
			colorBtn.OnClick(func() {
				next := !colorsSig.Peek()
				a.desktop.colors = next
				colorsSig.Set(next)
			})

			sizeButton := func(key, value, label string, delta float64) {
				ui.Button(value).Key(key).Label(label).OnClick(func() {
					s.DesktopLyricsSize = min(max(s.desktopLyricsSize()+delta, desktopLyricsMinSize), desktopLyricsMaxSize)
					a.changed()
				})
			}
			sizeButton("lyrics-smaller", "−", T("Smaller Lyrics"), -1)
			ui.Text(func() string {
				a.watchModel()
				return fmt.Sprintf("%.0f", s.desktopLyricsSize())
			}).Style(
				style.FontSize(12),
				style.TextColor(func() style.Color { return lookSig.Get().text }),
				style.Width(20), style.TextAlign(style.Center),
			)
			sizeButton("lyrics-larger", "+", T("Larger Lyrics"), 1)
			ui.Button(T("Lock")).Key("lyrics-lock").OnClick(func() {
				a.setDesktopLyricsLocked(true)
			})
		})
	})
}

// desktopLyricsLines 返回当前演唱行和下一行，跳过间奏等空行；cur 为 -1 时当前行为空。
func desktopLyricsLines(lines []lyrics.Line, cur int) (now, next string) {
	for i := min(cur, len(lines)-1); i >= 0; i-- {
		if text := strings.TrimSpace(lines[i].Text); text != "" {
			now = text
			break
		}
	}
	for i := max(cur+1, 0); i < len(lines); i++ {
		if text := strings.TrimSpace(lines[i].Text); text != "" {
			next = text
			break
		}
	}
	return now, next
}

// desktopLyricsNextAt 返回下一句非空歌词的开始时间，用于安排下一次刷新。
func desktopLyricsNextAt(lines []lyrics.Line, cur int) (time.Duration, bool) {
	for i := max(cur+1, 0); i < len(lines); i++ {
		if strings.TrimSpace(lines[i].Text) != "" {
			return lines[i].At, true
		}
	}
	return 0, false
}
