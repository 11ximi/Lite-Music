package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/local"
	"github.com/YisuCoder/Lite-Music/internal/netease"
)

const sourceTileSize = 44

var (
	iconSourceCloud      = strokeIcon(`<path d="M6.5 17.5a4.5 4.5 0 0 1-.7-8.95 6.5 6.5 0 0 1 12.4-1.1A4 4 0 0 1 20 15"/><path d="M16 19V11l4-1v7"/><ellipse cx="14.25" cy="19" rx="1.75" ry="1.5"/><ellipse cx="18.25" cy="17" rx="1.75" ry="1.5"/>`)
	iconSourceHeadphones = strokeIcon(`<path d="M4 15v-3a8 8 0 0 1 16 0v3"/><rect x="3" y="12" width="4.5" height="8" rx="2"/><rect x="16.5" y="12" width="4.5" height="8" rx="2"/>`)
	iconSourceLocal      = strokeIcon(`<path d="M9 20H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h4l2 2.5h8a2 2 0 0 1 2 2V10"/><path d="M17 19v-8l4 1"/><ellipse cx="14.5" cy="19" rx="2.5" ry="2"/>`)
)

// sourceCard 显示内置音源的账号和控制项。
func (a *app) sourceCard(lib *library, p palette, signIn func(*library)) {
	ui.Dynamic(func() {
		a.sigUI.libRev.Get()
		a.sigUI.settingsRev.Get()
		a.sigUI.rev.Get()
		enabled := a.sourceEnabled(lib)
		a.sourceFrame(p, lib, enabled, func() {
			sourceTile(lib.id)
		}, func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.MinWidth(0)).Children(func() {
				ui.Text(lib.name()).Style(s.FontSize(14.5), s.FontWeight(600), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			})
			if enabled && !lib.needsSetup && lib.account != nil {
				ui.Text(Tf("Signed in as %s", lib.account.Name)).Style(s.FontSize(12), s.TextColor(p.muted), s.SingleLine(true))
			}
			if enabled && lib.needsSetup {
				notice(p, setupNotice(lib))
			}
		}, func() {
			switch {
			case !enabled:
			case lib.account == nil && lib.accountUnknown():
				// 尚未使用的音源还没返回账号：此时查询，避免向已登录用户显示登录按钮。
				a.loadAccount(lib)
			case lib.account != nil && lib.can("signOut"):
				ui.Button(T("Sign Out")).Key("sign-out").OnClick(func() {
					a.signOut(lib)
				})
			case lib.account == nil && lib.can("signIn"):
				ui.PrimaryButton(T("Sign In")).Key("sign-in").OnClick(func() {
					signIn(lib)
				})
			}
			a.sourceSwitch(lib)
		}, nil)
	})
}

// localCard 显示本地音源找到的歌曲和音乐文件夹。
func (a *app) localCard(lib *library, p palette) {
	ui.Dynamic(func() {
		a.sigUI.libRev.Get()
		a.sigUI.settingsRev.Get()
		a.sigUI.rev.Get()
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
				ui.Column().Style(s.Gap(2), s.Margin(-6, -8)).Children(func() {
					for _, dir := range folders {
						dir := dir
						row := ui.Row().Key(dir).Style(
							s.Height(36), s.Padding(0, 8, 0, 8), s.Gap(10), s.Radius(8), s.Align(s.Center),
							s.Hover(s.Background(p.hover)),
						)
						row.Children(func() {
							ui.Icon(iconFolder).Style(s.Width(15), s.Height(15), s.TextColor(p.muted), s.NoShrink(true))
							ui.Text(dir).Style(s.FontSize(12.5), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
							iconButton(iconX, 13, p.muted, Tf("Remove %s", dir)).Key("remove").Tooltip(T("Remove")).OnClick(func() {
								a.local.RemoveFolder(dir)
								a.bumpLib()
							})
						})
					}
				})
			}
		}
		a.sourceFrame(p, lib, enabled, func() {
			sourceTile(lib.id)
		}, func() {
			ui.Text(T("Local Files")).Style(s.FontSize(14.5), s.FontWeight(600), s.SingleLine(true))
			ui.Text(status).Style(s.FontSize(12), s.TextColor(p.muted), s.SingleLine(true))
		}, func() {
			if enabled && len(folders) > 0 {
				ui.Button(T("Rescan")).Key("rescan").Disabled(a.local.Scanning()).OnClick(func() {
					a.local.Rescan()
					a.bumpLib()
				})
			}
			if enabled {
				ui.Button(T("Add Folder…")).Key("add-folder").OnClick(func() {
					a.addMusicFolder()
				})
			}
			a.sourceSwitch(lib)
		}, body)
	})
}

// sourceFrame 显示音源标识、说明、控制项和可选内容；停用时仅控制项保持不透明。
func (a *app) sourceFrame(p palette, lib *library, enabled bool, tile, about, controls, body func()) {
	fade := float32(1)
	if !enabled {
		fade = 0.5
	}
	surf := settingsCardSurface(p)
	card := ui.Column().Key(lib.id).Style(
		s.Radius(14), s.Background(surf.bg),
		s.BorderWidth(1), s.BorderColor(surf.border),
		s.Shadow(surf.shadow),
	)
	card.Children(func() {
		ui.Row().Style(s.Padding(14, 16), s.Gap(14), s.Align(s.Center), s.MinHeight(sourceTileSize+28)).Children(func() {
			ui.Box().Style(s.NoShrink(true), s.Opacity(fade)).Children(tile)
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4), s.Opacity(fade)).Children(about)
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(controls)
		})
		if body == nil {
			return
		}
		ui.Box().Style(s.Height(1), s.Background(surf.divider))
		ui.Column().Style(s.Padding(14, 16, 16, 16+sourceTileSize+14), s.Gap(12)).Children(body)
	})
}

// sourceTile 使用统一的矢量音乐图标；未知音源使用耳机，标识不随名称改变。
func sourceTile(id string) {
	icon := iconSourceHeadphones
	top, bottom := s.RGB(48, 164, 155), s.RGB(25, 119, 128)
	switch id {
	case netease.ID:
		icon = iconSourceCloud
		top, bottom = s.RGB(241, 112, 124), s.RGB(206, 66, 96)
	case local.ID:
		icon = iconSourceLocal
		top, bottom = s.RGB(111, 139, 240), s.RGB(86, 99, 201)
	}
	ui.Box().Style(
		s.Width(sourceTileSize), s.Height(sourceTileSize), s.Radius(12), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center),
		ui.GradientFill(ui.LinearGradient{From: top, To: bottom, Angle: 150}),
		s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: -3, Color: s.RGBA(0, 0, 0, 0.28)}),
	).
		Children(func() {
			ui.Icon(icon).Style(s.Width(25), s.Height(25), s.TextColor(s.RGB(255, 255, 255)))
		})
}

// notice 用强调色和圆点显示音源的前置要求。
func notice(p palette, text string) {
	ui.Row().Style(s.Gap(6), s.Align(s.Start), s.Margin(2, 0, 0, 0)).Children(func() {
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.accent), s.Margin(5, 0, 0, 0), s.NoShrink(true))
		ui.Text(text).Style(s.FontSize(12), s.TextColor(p.accent), s.LineHeight(1.4), s.Shrink(1), s.MinWidth(0))
	})
}
