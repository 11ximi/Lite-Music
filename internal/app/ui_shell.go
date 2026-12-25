package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func mainContentLeft() float32 { return shellInset + sidebarWidth + shellGap }

func mainContentWidth(c *ui.Context) float32 {
	return max(0, c.Size().Get().Width-mainContentLeft()-shellInset-2*shellBorder)
}

func mainContentWidthPeek(c *ui.Context) float32 {
	return max(0, c.Size().Peek().Width-mainContentLeft()-shellInset-2*shellBorder)
}

// 主窗工具栏独立于纸面之上，顶部安全区不再挤进内容纸面。
func mainHeaderHeight(bar ui.TitleBar) float32 {
	return max(float32(46), bar.Height, bar.Bottom+4)
}

func mainSidebarTop(bar ui.TitleBar) float32 {
	if bar.Left > 0 {
		return max(14, bar.Height, bar.Bottom+4)
	}
	return 14
}

// libraryShell 让侧栏与外缘共享一个表面，只有内容区域另用不透明纸面。
// 浮层仍由 MyGo 放到窗口层，避免被内容圆角裁掉。
func (a *app) libraryShell(c *ui.Context) {
	shell := ui.Box().Key("shell-surface").Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
		s.Background(func() s.Color {
			a.watchModel()
			a.watchOpacity()
			c.Theme()
			c.Vibrancy().Get()
			prefs := c.Preferences()
			// 播放页已完全覆盖窗口时不再在壁纸层上叠外壳底色，避免播放页的半透明
			// 纸面把两层染色叠在一起。
			if npOpen, npSettled := a.npState(); npOpen && npSettled {
				return s.Transparent
			}
			if prefs.ReduceTransparency || prefs.HighContrast {
				return a.pal.solidShell()
			}
			if a.wallpaper.bmp != nil && !a.glass {
				return a.pal.sidebar.Alpha(0.15)
			}
			return a.pal.sidebar
		}),
	).DragWindow()
	ui.Effect(func() {
		a.watchModel()
		a.watchOpacity()
		c.Theme()
		c.Vibrancy().Get()
		prefs := c.Preferences()
		npOpen, npSettled := a.npState()
		switch {
		case prefs.ReduceTransparency || prefs.HighContrast || npOpen && npSettled:
			shell.Material(nil)
		case a.wallpaper.bmp != nil:
			// 壁纸模式保留清晰画面，只叠半透明主题染色以保证文字对比度。
			shell.Material(wallpaperShell(a.pal, a.settings, float64(a.settings.wallpaperVisibilityValue()), a.wallpaperLightTone()))
		case a.settings.materialMode() == "glass" && glassPanesOf(c, false):
			// 没有系统材质（Windows 10/早期 Windows 11）时由窗口内自绘玻璃
			// 兜底，让 Glass 材质仍然呈现磨砂外壳而不是退化成不透明。
			shell.Material(sidebarGlass(a.pal, false, a.settings))
		default:
			shell.Material(nil)
		}
	})

	page := ui.Row().Style(
		s.Position(s.Absolute), s.Top(0), s.Left(shellInset), s.Right(shellInset), s.Bottom(shellInset),
		s.Align(s.Stretch), s.Gap(shellGap),
	)
	page.Children(func() {
		ui.DynamicOn(func() bool {
			a.watchModel()
			npOpen, npSettled := a.npState()
			return npOpen && npSettled
		}, func(covered bool) {
			if covered {
				return
			}
			ui.Column().Style(s.Width(sidebarWidth), s.NoShrink(true)).Children(a.sidebar)

			ui.Box().Key("main").Role(ui.RoleMain).Label(T("Music Library")).Style(
				s.Grow(1), s.MinWidth(0), s.MinHeight(0),
				s.Align(s.Stretch),
			).Children(func() {
				a.pageTop()
				ui.Box().Key("paper").Style(
					s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip),
					s.Radius(pagePaperRadius),
					s.BorderWidth(shellBorder),
					s.Background(func() s.Color {
						a.watchModel()
						a.watchOpacity()
						c.Theme()
						return a.pal.contentPaper()
					}),
					s.BorderColor(func() s.Color {
						a.watchModel()
						c.Theme()
						return a.pal.hairline
					}),
					s.Shadow(func() s.BoxShadow {
						a.watchModel()
						c.Theme()
						return s.BoxShadow{X: 0, Y: 8, Blur: 26, Spread: -6, Color: a.pal.cardShade}
					}),
				).Children(func() {
					type contentKey struct {
						rev uint64
						pal palette
						bar ui.TitleBar
					}
					ui.DynamicOn(func() contentKey {
						a.watchModel()
						c.Theme()
						return contentKey{rev: a.ensureModelRev().Peek(), pal: a.pal, bar: c.TitleBar().Get()}
					}, func(contentKey) {
						a.content()
					})
				})
				a.playerBar()
			})
		})
	})
}
