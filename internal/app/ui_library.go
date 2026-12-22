package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// detailHeader 组合媒体详情的封面、文字与动作，使用紧凑中性的内容页头；
// 需要响应式排版，动作保持可见并折行，不采用会把操作收进溢出菜单的 Toolbar。
func (a *app) detailHeader(round bool, art func(float32), about, actions func()) {
	c := ui.Current()
	p := a.pal
	type layout struct {
		size        float32
		wideActions bool
	}
	ui.DynamicOn(func() layout {
		size := detailCoverSize(c)
		remaining := mainContentWidth(c) - 2*pagePadding(c) - size - 12
		return layout{size: size, wideActions: remaining < 280*max(1, c.Preferences().TextScale)}
	}, func(k layout) {
		ui.Column().Key("detail-header").Style(style.Gap(8), style.Padding(0, 0, 14, 0)).Children(func() {
			ui.Row().Style(style.Gap(12), style.Align(style.Start)).Children(func() {
				radius := float32(10)
				if round {
					radius = k.size / 2
				}
				ui.Box().Key("detail-cover").Role(ui.RoleImage).Label(T("Cover")).Style(
					style.Width(k.size), style.Height(k.size), style.NoShrink(true), style.Radius(radius),
					style.Background(p.hover), style.BorderWidth(1), style.BorderColor(p.hairline),
					style.Align(style.Center), style.Justify(style.Center),
				).Children(func() { art(radius) })
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					about()
					if !k.wideActions && actions != nil {
						detailActions(actions).Style(style.Margin(4, 0, 0, 0))
					}
				})
			})
			if k.wideActions && actions != nil {
				detailActions(actions)
			}
		})
	})
}

func detailActions(fn func()) ui.Element {
	return ui.Row().Style(style.Wrap(true), style.GapX(8), style.GapY(6), style.Align(style.Center)).Children(fn)
}

func detailButton(icon *ui.SVG, label string, bg, fg style.Color) ui.Element {
	return pillButton(icon, label, bg, fg)
}

// 显式 DIP 字号不会随 Theme.FontSize 缩放，详情文字单独跟随系统文本偏好。
func libraryTextSize(size float32) func() float32 {
	c := ui.Current()
	return func() float32 {
		scale := c.Preferences().TextScale
		if scale <= 0 {
			scale = 1
		}
		return size * scale
	}
}

func detailTitle(title string) {
	ui.Text(title).Role(ui.RoleHeading).Level(1).TooltipTruncated().Style(
		style.FontSize(libraryTextSize(uiTitleSize)), style.FontWeight(600), style.LetterSpacing(-0.2),
		style.MaxLines(2), style.LineHeight(1.3), style.MinWidth(0),
	)
}

// listSurface 为列表保留固定工具槽，定位入口不再覆盖行内容。槽位不属于虚拟列表行，
// 当前曲目进出本列表时保持视口高度不变。
func (a *app) listSurface(content func()) {
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Padding(func() style.Edges { return style.Pad(0, 0, playerBarReserveOf(ui.Current()), 0) })).Children(content)
}

func (a *app) locateToolbar(at int, scrollTo func(int)) {
	c := ui.Current()
	ui.Row().Key("list-tools").Style(
		style.Height(listToolsHeight), style.NoShrink(true), style.Align(style.Center), style.Justify(style.End),
		style.Padding(func() style.Edges { return style.Pad(2, pagePadding(c)) }),
	).Children(func() {
		if at < 0 {
			return
		}
		b := ui.ButtonBase().Key("locate").Label(T("Locate Current Song")).FocusRingOffset(0).Style(
			style.MinHeight(28), style.Height(style.Auto), style.Padding(4, 8), style.Gap(6), style.Radius(uiControlRadius),
			style.Align(style.Center), style.TextColor(a.pal.muted),
			ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true, Pose: true}),
			style.Hover(style.Background(a.pal.hover)),
			style.Pressed(style.Background(a.pal.press), style.Scale(0.97)),
		)
		b.Children(func() {
			ui.Icon(iconLocate).Style(style.Width(14), style.Height(14), style.NoShrink(true))
			ui.Text(T("Locate Current Song")).Style(style.FontSize(12), style.SingleLine(true))
		})
		b.OnClick(func() { scrollTo(at) })
	})
}
