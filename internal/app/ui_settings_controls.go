package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type settingsButtonKind uint8

const (
	settingsButtonSecondary settingsButtonKind = iota
	settingsButtonPrimary
	settingsButtonGhost
)

// settingsActionButton is the single settings action face: 28 DIP high,
// optional leading icon, asymmetric hover colors and 0.97 press feedback.
func (a *app) settingsActionButton(pal *ui.Signal[palette], kind settingsButtonKind, key, label string, icon *ui.SVG, disabled func() bool, onClick func()) ui.Element {
	b := ui.ButtonBase().Key(key).Label(label).Style(
		style.MinHeight(28), style.Height(style.Auto), style.Padding(4, 10), style.Gap(6),
		style.Radius(uiControlRadius), style.Align(style.Center), style.Justify(style.Center),
		style.NoShrink(true),
		ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true, Pose: true}),
		style.Dynamic(func() style.Attr {
			p := pal.Get()
			focus := style.FocusVisible(style.BorderColor(p.focus))
			switch kind {
			case settingsButtonPrimary:
				return style.Of(focus,
					style.Background(p.accent), style.TextColor(p.onAccent),
					style.Hover(style.Background(p.accent.Mix(style.RGB(255, 255, 255), 0.12))),
					style.Pressed(style.Background(p.accent.Mix(style.RGB(0, 0, 0), 0.12)), style.Scale(0.97)),
				)
			case settingsButtonGhost:
				return style.Of(focus,
					style.Background(style.Transparent), style.TextColor(p.muted),
					style.Hover(style.Background(p.hover), style.TextColor(p.text)),
					style.Pressed(style.Background(p.press), style.Scale(0.97)),
				)
			default:
				return style.Of(focus,
					style.Background(p.surface), style.TextColor(p.text),
					style.BorderWidth(1), style.BorderColor(p.hairline),
					style.Hover(style.Background(p.hover)),
					style.Pressed(style.Background(p.press), style.Scale(0.97)),
				)
			}
		}),
	)
	if disabled != nil {
		b.Disabled(disabled).AccessDisabled(disabled)
	}
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Width(14), style.Height(14), style.NoShrink(true))
		}
		ui.Text(label).Style(
			style.FontSize(libraryTextSize(12.5)), style.FontWeight(500), style.LineHeight(1.25),
			style.SingleLine(true),
		)
	})
	if onClick != nil {
		b.OnClick(onClick)
	}
	return b
}

// settingsCompactActionButton 是紧凑图标+文字按钮，用于主题色单行和
// 版本检查行，保证标准设置宽度下控件仍能同排展示。
func (a *app) settingsCompactActionButton(pal *ui.Signal[palette], kind settingsButtonKind, key, label string, icon *ui.SVG, disabled func() bool, onClick func()) ui.Element {
	b := ui.ButtonBase().Key(key).Label(label).Style(
		style.MinHeight(28), style.Height(style.Auto), style.Padding(4, 6), style.Gap(4),
		style.Radius(uiControlRadius), style.Align(style.Center), style.Justify(style.Center),
		style.NoShrink(true),
		ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true, Pose: true}),
		style.Dynamic(func() style.Attr {
			p := pal.Get()
			focus := style.FocusVisible(style.BorderColor(p.focus))
			switch kind {
			case settingsButtonPrimary:
				return style.Of(focus,
					style.Background(p.accent), style.TextColor(p.onAccent),
					style.Hover(style.Background(p.accent.Mix(style.RGB(255, 255, 255), 0.12))),
					style.Pressed(style.Background(p.accent.Mix(style.RGB(0, 0, 0), 0.12)), style.Scale(0.97)),
				)
			case settingsButtonGhost:
				return style.Of(focus,
					style.Background(style.Transparent), style.TextColor(p.muted),
					style.Hover(style.Background(p.hover), style.TextColor(p.text)),
					style.Pressed(style.Background(p.press), style.Scale(0.97)),
				)
			default:
				return style.Of(focus,
					style.Background(p.surface), style.TextColor(p.text),
					style.BorderWidth(1), style.BorderColor(p.hairline),
					style.Hover(style.Background(p.hover)),
					style.Pressed(style.Background(p.press), style.Scale(0.97)),
				)
			}
		}),
	)
	if disabled != nil {
		b.Disabled(disabled).AccessDisabled(disabled)
	}
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Width(12), style.Height(12), style.NoShrink(true))
		}
		ui.Text(label).Style(
			style.FontSize(libraryTextSize(12)), style.FontWeight(500), style.LineHeight(1.25),
			style.SingleLine(true),
		)
	})
	if onClick != nil {
		b.OnClick(onClick)
	}
	return b
}
