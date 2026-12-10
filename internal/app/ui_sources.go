package app

import (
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
func (a *app) sourceCard(c *ui.Context, lib *library, p palette, signIn func(*library)) {
	enabled := a.sourceEnabled(lib)
	a.sourceFrame(c, p, lib, enabled, func() {
		sourceTile(c, lib.id)
	}, func() {
		ui.Row(c).Gap(6).AlignItems(ui.Baseline).MinWidth(0).Children(func() {
			ui.Text(c, lib.name()).FontSize(14.5).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
		})
		if enabled && !lib.needsSetup && lib.account != nil {
			ui.Text(c, Tf("Signed in as %s", lib.account.Name)).FontSize(12).TextColor(p.muted).SingleLine()
		}
		if enabled && lib.needsSetup {
			notice(c, p, setupNotice(lib))
		}
	}, func() {
		switch {
		case !enabled:
		case lib.account == nil && lib.accountUnknown():
			// 尚未使用的音源还没返回账号：此时查询，避免向已登录用户显示登录按钮。
			a.loadAccount(lib)
		case lib.account != nil && lib.can("signOut"):
			if ui.Button(c.Key("sign-out"), T("Sign Out")).Clicked() {
				a.signOut(lib)
			}
		case lib.account == nil && lib.can("signIn"):
			if ui.PrimaryButton(c.Key("sign-in"), T("Sign In")).Clicked() {
				signIn(lib)
			}
		}
		a.sourceSwitch(c, lib)
	}, nil)
}

// localCard 显示本地音源找到的歌曲和音乐文件夹。
func (a *app) localCard(c *ui.Context, lib *library, p palette) {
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
			ui.Column(c).Gap(2).Margin(-6, -8).Children(func() {
				for _, dir := range folders {
					row := ui.Row(c.Key(dir)).Height(36).PaddingX(8).Gap(10).Radius(8).AlignItems(ui.Center)
					if row.Hovered() {
						row.Background(p.hover)
					}
					row.Children(func() {
						ui.Icon(c, iconFolder).Size(15, 15).TextColor(p.muted).Shrink(0)
						ui.Text(c, dir).FontSize(12.5).SingleLine().Grow(1).Shrink(1).MinWidth(0)
						if iconButton(c.Key("remove"), iconX, 13, p.muted, Tf("Remove %s", dir)).Tooltip(T("Remove")).Clicked() {
							a.local.RemoveFolder(dir)
						}
					})
				}
			})
		}
	}
	a.sourceFrame(c, p, lib, enabled, func() {
		sourceTile(c, lib.id)
	}, func() {
		ui.Text(c, T("Local Files")).FontSize(14.5).FontWeight(600).SingleLine()
		ui.Text(c, status).FontSize(12).TextColor(p.muted).SingleLine()
	}, func() {
		if enabled && len(folders) > 0 && ui.Button(c.Key("rescan"), T("Rescan")).Disabled(a.local.Scanning()).Clicked() {
			a.local.Rescan()
		}
		if enabled && ui.Button(c.Key("add-folder"), T("Add Folder…")).Clicked() {
			a.addMusicFolder()
		}
		a.sourceSwitch(c, lib)
	}, body)
}

// sourceFrame 显示音源标识、说明、控制项和可选内容；停用时仅控制项保持不透明。
func (a *app) sourceFrame(c *ui.Context, p palette, lib *library, enabled bool, tile, about, controls, body func()) {
	fade := float32(1)
	if !enabled {
		fade = 0.5
	}
	card := ui.Column(c).Radius(16).Background(p.bg).Border(1, p.hairline).
		Shadow(0, 2, 6, 0, ui.RGBA(0, 0, 0, 0.03))
	card.Children(func() {
		ui.Row(c).Padding(16, 18).Gap(14).AlignItems(ui.Center).MinHeight(sourceTileSize + 32).Children(func() {
			ui.Box(c).Shrink(0).Opacity(fade).Children(tile)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Opacity(fade).Children(about)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(controls)
		})
		if body == nil {
			return
		}
		ui.Box(c).Height(1).Background(p.hairline)
		ui.Column(c).Padding(16, 18, 18, 18+sourceTileSize+14).Gap(14).Children(body)
	})
}

// sourceTile 使用统一的矢量音乐图标；未知音源使用耳机，标识不随名称改变。
func sourceTile(c *ui.Context, id string) {
	icon := iconSourceHeadphones
	top, bottom := ui.RGB(48, 164, 155), ui.RGB(25, 119, 128)
	switch id {
	case netease.ID:
		icon = iconSourceCloud
		top, bottom = ui.RGB(241, 112, 124), ui.RGB(206, 66, 96)
	case local.ID:
		icon = iconSourceLocal
		top, bottom = ui.RGB(111, 139, 240), ui.RGB(86, 99, 201)
	}
	ui.Box(c).Size(sourceTileSize, sourceTileSize).Radius(13).Shrink(0).Center().
		Gradient(top, bottom, 150).
		Children(func() {
			ui.Icon(c, icon).Size(26, 26).TextColor(ui.RGB(255, 255, 255))
		})
}

// notice 用强调色和圆点显示音源的前置要求。
func notice(c *ui.Context, p palette, text string) {
	ui.Row(c).Gap(6).AlignItems(ui.Start).Margin(2, 0, 0, 0).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(p.accent).Margin(5, 0, 0, 0).Shrink(0)
		ui.Text(c, text).FontSize(12).TextColor(p.accent).LineHeight(1.4).Shrink(1).MinWidth(0)
	})
}
