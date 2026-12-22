package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/local"
	"github.com/YisuCoder/Lite-Music/internal/netease"
)

const sourceTileSize = 40

var (
	iconSourceCloud      = strokeIcon(`<path d="M6.5 17.5a4.5 4.5 0 0 1-.7-8.95 6.5 6.5 0 0 1 12.4-1.1A4 4 0 0 1 20 15"/><path d="M16 19V11l4-1v7"/><ellipse cx="14.25" cy="19" rx="1.75" ry="1.5"/><ellipse cx="18.25" cy="17" rx="1.75" ry="1.5"/>`)
	iconSourceHeadphones = strokeIcon(`<path d="M4 15v-3a8 8 0 0 1 16 0v3"/><rect x="3" y="12" width="4.5" height="8" rx="2"/><rect x="16.5" y="12" width="4.5" height="8" rx="2"/>`)
	iconSourceLocal      = strokeIcon(`<path d="M9 20H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h4l2 2.5h8a2 2 0 0 1 2 2V10"/><path d="M17 19v-8l4 1"/><ellipse cx="14.5" cy="19" rx="2.5" ry="2"/>`)
)

// sourceCard 显示内置音源的账号和控制项。
func (a *app) sourceCard(lib *library, pal *ui.Signal[palette], signIn func(*library)) {
	enabled := a.sourceEnabled(lib)
	var actions func()
	if enabled {
		switch {
		case lib.account == nil && lib.accountUnknown():
			// 尚未使用的音源还没返回账号：此时查询，避免向已登录用户显示登录按钮。
			a.loadAccount(lib)
		case lib.account != nil && lib.can("signOut"):
			actions = func() {
				ui.Button(T("Sign Out")).Key("sign-out").Style(style.FontSize(libraryTextSize(12.5))).OnClick(func() {
					a.signOut(lib)
				})
			}
		case lib.account == nil && lib.can("signIn"):
			actions = func() {
				ui.PrimaryButton(T("Sign In")).Key("sign-in").Style(style.FontSize(libraryTextSize(12.5))).OnClick(func() {
					signIn(lib)
				})
			}
		}
	}
	ink := func() style.Color {
		if enabled {
			return pal.Get().text
		}
		return pal.Get().muted
	}
	a.sourceFrame(pal, lib, enabled, func() {
		sourceTile(pal, lib.id)
	}, func() {
		ui.Text(lib.name()).TooltipTruncated().Style(
			style.FontSize(libraryTextSize(13.5)), style.FontWeight(500), style.LineHeight(1.3),
			style.MaxLines(2), style.TextColor(ink), style.MinWidth(0),
		)
		if enabled && !lib.needsSetup && lib.account != nil {
			ui.Text(Tf("Signed in as %s", lib.account.Name)).TooltipTruncated().Style(
				style.FontSize(libraryTextSize(12)), style.TextColor(func() style.Color { return pal.Get().muted }),
				style.LineHeight(1.35), style.MaxLines(2), style.MinWidth(0),
			)
		}
		if enabled && lib.needsSetup {
			notice(pal, setupNotice(lib))
		}
	}, actions, nil)
}

// localCard 显示本地音源找到的歌曲和音乐文件夹。
func (a *app) localCard(lib *library, pal *ui.Signal[palette]) {
	folders := a.local.Folders()
	enabled := a.sourceEnabled(lib)
	status := T("Add the folders where your music lives")
	if a.local.Scanning() {
		status = T("Looking for music…")
	} else if len(folders) > 0 {
		status = Tf("%d songs found", a.local.TrackCount())
	}
	var body func()
	if enabled && len(folders) > 0 {
		body = func() {
			ui.Column().Style(style.Gap(2)).Children(func() {
				for _, dir := range folders {
					dir := dir
					row := ui.Row().Key(dir).Style(
						style.MinHeight(30), style.Padding(4, 8), style.Gap(8), style.Radius(8), style.Align(style.Center),
						style.Hover(style.Background(pal.Peek().hover)),
					)
					row.Children(func() {
						ui.Icon(iconFolder).Style(style.Width(14), style.Height(14), style.NoShrink(true), style.TextColor(func() style.Color { return pal.Get().muted }))
						ui.Text(dir).TooltipTruncated().Style(
							style.FontSize(libraryTextSize(12.5)), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0),
						)
						actionIconButton(iconX, pal.Peek().muted, Tf("Remove %s", dir)).Key("remove").Tooltip(T("Remove")).OnClick(func() {
							a.local.RemoveFolder(dir)
							a.modelChanged()
						})
					})
				}
			})
		}
	}
	var actions func()
	if enabled {
		actions = func() {
			if len(folders) > 0 {
				ui.Button(T("Rescan")).Key("rescan").Style(style.FontSize(libraryTextSize(12.5))).Disabled(a.local.Scanning()).OnClick(func() {
					a.local.Rescan()
					a.modelChanged()
				})
			}
			ui.Button(T("Add Folder…")).Key("add-folder").Style(style.FontSize(libraryTextSize(12.5))).OnClick(func() {
				a.addMusicFolder()
			})
		}
	}
	ink := func() style.Color {
		if enabled {
			return pal.Get().text
		}
		return pal.Get().muted
	}
	a.sourceFrame(pal, lib, enabled, func() {
		sourceTile(pal, lib.id)
	}, func() {
		ui.Text(T("Local Files")).Style(style.FontSize(libraryTextSize(13.5)), style.FontWeight(500), style.LineHeight(1.3), style.TextColor(ink))
		ui.Text(status).Style(style.FontSize(libraryTextSize(12)), style.TextColor(func() style.Color { return pal.Get().muted }), style.LineHeight(1.35))
	}, actions, body)
}

// sourceFrame 显示音源标识、说明、控制项和可选内容；停用时仅开关保持不透明。
func (a *app) sourceFrame(pal *ui.Signal[palette], lib *library, enabled bool, tile, about, actions, body func()) {
	c := ui.Current()
	fade := float32(1)
	if !enabled {
		fade = 0.55
	}
	header := func(withActions bool) {
		ui.Row().Style(style.Padding(10, 14), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.NoShrink(true), style.Opacity(fade)).Children(tile)
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(about)
			if withActions && actions != nil {
				ui.Row().Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(actions)
			}
			ui.Box().Style(style.NoShrink(true)).Children(func() { a.sourceSwitch(pal, lib) })
		})
	}
	ui.DynamicOn(func() bool {
		return a.settingsCardInnerWidth(c) < 400*textScaleNow(c)
	}, func(stacked bool) {
		ui.Column().Key("source-card-"+lib.id).Style(
			style.Radius(uiPanelRadius),
			style.Background(func() style.Color { return pal.Get().raised }),
			style.BorderWidth(1),
			style.BorderColor(func() style.Color { return pal.Get().hairline }),
		).Children(func() {
			header(!stacked && actions != nil)
			if stacked && actions != nil {
				ui.Box().Style(style.Width(style.Fill), style.Dynamic(func() style.Attr {
					return style.Padding(0, 16, 14, 16)
				})).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.GapX(8), style.GapY(8), style.Align(style.Center)).Children(actions)
				})
			}
			if body != nil {
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(func() style.Color { return pal.Get().hairline }))
				ui.Column().Style(style.Padding(10, 16, 14, 16), style.Gap(10)).Children(body)
			}
		})
	})
}

// sourceTile 使用单一语义主题 tile，依靠矢量图标与完整名称区分音源。
func sourceTile(pal *ui.Signal[palette], id string) {
	icon := iconSourceHeadphones
	switch id {
	case netease.ID:
		icon = iconSourceCloud
	case local.ID:
		icon = iconSourceLocal
	}
	ui.Box().Style(
		style.Width(sourceTileSize), style.Height(sourceTileSize), style.Radius(10), style.NoShrink(true),
		style.Align(style.Center), style.Justify(style.Center),
		style.Background(func() style.Color { return pal.Get().surface }),
	).Children(func() {
		ui.Icon(icon).Style(style.Width(20), style.Height(20), style.TextColor(func() style.Color { return pal.Get().accent }))
	})
}

// notice 用强调色和圆点显示音源的前置要求。
func notice(pal *ui.Signal[palette], text string) {
	ui.Row().Style(style.Gap(6), style.Align(style.Start), style.Margin(2, 0, 0, 0)).Children(func() {
		ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Margin(6, 0, 0, 0), style.NoShrink(true),
			style.Background(func() style.Color { return pal.Get().accent }))
		ui.Text(text).Style(style.FontSize(libraryTextSize(12)), style.TextColor(func() style.Color { return pal.Get().accent }),
			style.LineHeight(1.4), style.Shrink(1), style.MinWidth(0))
	})
}
