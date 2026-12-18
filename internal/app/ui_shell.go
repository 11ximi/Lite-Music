package app

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func mainContentLeft() float32 { return shellInset + sidebarWidth + shellGap }

func mainContentWidth(c *ui.Context) float32 {
	return max(0, c.Size().Get().Width-mainContentLeft()-shellInset-2*shellBorder)
}

// 标题栏数据使用窗口坐标，面板的顶部留白要扣除自己的原点。
func mainHeaderHeight(bar ui.TitleBar) float32 {
	return max(topBarHeight, bar.Height-shellInset, bar.Bottom+4-shellInset)
}

func mainSidebarTop(bar ui.TitleBar) float32 {
	if bar.Left > 0 {
		return max(14, bar.Height-shellInset, bar.Bottom+4-shellInset)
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
			c.Theme()
			c.Vibrancy().Get()
			prefs := c.Preferences()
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
		c.Theme()
		c.Vibrancy().Get()
		prefs := c.Preferences()
		// 壁纸属于窗口内内容，使用官方材质统一柔化所有平台的外壳，避免条纹直接干扰文字。
		if a.wallpaper.bmp != nil && !prefs.ReduceTransparency && !prefs.HighContrast {
			material := sidebarGlass(a.pal, true, a.settings).(glass.Glass)
			// 高反差壁纸仍需统一主题染色，保证小号次级文字不依赖图片明暗。
			material.Tint = a.pal.wallpaperWash().Alpha(shellWallpaperTint).Over(material.Tint)
			shell.Material(material)
		} else {
			shell.Material(nil)
		}
	})

	page := ui.Row().Style(
		s.Position(s.Absolute), s.Top(shellInset), s.Left(shellInset), s.Right(shellInset), s.Bottom(shellInset),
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
				s.Grow(1), s.MinWidth(0), s.Radius(uiPanelRadius), s.Overflow(s.Clip),
				s.BorderWidth(shellBorder),
				s.Background(func() s.Color {
					a.watchModel()
					c.Theme()
					return a.pal.paper()
				}),
				s.BorderColor(func() s.Color {
					a.watchModel()
					c.Theme()
					return a.pal.hairline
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
				a.playerBar()
				a.pageTop()
			})
		})
	})
}
