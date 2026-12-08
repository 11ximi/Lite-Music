package app

import (
	"hash/fnv"
	"strings"

	"github.com/egoist/mygo/ui"
)

const sourceTileSize = 40

// sourceCard 显示内置音源的账号和控制项。
func (a *app) sourceCard(c *ui.Context, lib *library, p palette, signIn func(*library)) {
	enabled := a.sourceEnabled(lib)
	a.sourceFrame(c, p, lib, enabled, func() {
		monogram(c, lib.name(), lib.id)
	}, func() {
		ui.Row(c).Gap(6).AlignItems(ui.Baseline).MinWidth(0).Children(func() {
			ui.Text(c, lib.name()).FontSize(14.5).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
		})
		ui.Text(c, T("Built-in")).FontSize(12).TextColor(p.muted).SingleLine()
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
		ui.Box(c).Size(sourceTileSize, sourceTileSize).Radius(10).Background(p.accent).Center().Shrink(0).Children(func() {
			ui.Icon(c, iconNote).Size(20, 20).TextColor(p.onAccent)
		})
	}, func() {
		ui.Text(c, T("Local Files")).FontSize(14.5).FontWeight(600).SingleLine()
		ui.Text(c, T("Built-in")+" · "+status).FontSize(12).TextColor(p.muted).SingleLine()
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
	card := ui.Column(c).Radius(14).Background(p.bg).Border(1, p.hairline).
		Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.03))
	card.Children(func() {
		ui.Row(c).Padding(14, 16).Gap(12).AlignItems(ui.Center).MinHeight(sourceTileSize + 28).Children(func() {
			ui.Box(c).Shrink(0).Opacity(fade).Children(tile)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Opacity(fade).Children(about)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(controls)
		})
		if body == nil {
			return
		}
		ui.Box(c).Height(1).Background(p.hairline)
		ui.Column(c).Padding(14, 16, 16, 16+sourceTileSize+12).Gap(14).Children(body)
	})
}

// monogram 使用名称首字母和由音源 ID 决定的底色，重命名后颜色不变。
func monogram(c *ui.Context, name, id string) {
	letter := "?"
	for _, r := range strings.TrimSpace(name) {
		letter = strings.ToUpper(string(r))
		break
	}
	h := fnv.New32a()
	h.Write([]byte(id))
	hue := float32(h.Sum32() % 360)
	top, bottom := ui.Oklch(0.7, 0.14, hue), ui.Oklch(0.56, 0.16, hue+20)
	ui.Box(c).Size(sourceTileSize, sourceTileSize).Radius(10).Shrink(0).Center().
		Gradient(top, bottom, 180).
		Children(func() {
			ui.Text(c, letter).FontSize(18).FontWeight(700).TextColor(ui.RGB(255, 255, 255))
		})
}

// notice 用强调色和圆点显示音源的前置要求。
func notice(c *ui.Context, p palette, text string) {
	ui.Row(c).Gap(6).AlignItems(ui.Start).Margin(2, 0, 0, 0).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(p.accent).Margin(5, 0, 0, 0).Shrink(0)
		ui.Text(c, text).FontSize(12).TextColor(p.accent).LineHeight(1.4).Shrink(1).MinWidth(0)
	})
}
