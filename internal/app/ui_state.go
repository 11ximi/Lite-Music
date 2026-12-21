package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type pageStateTone uint8

const (
	stateEmpty pageStateTone = iota
	stateError
	stateInfo
	stateSignIn
	stateScanning
)

type pageStatePlacement uint8

const (
	stateFull pageStatePlacement = iota
	stateCompact
)

type pageStateAction struct {
	key      string
	label    string
	icon     *ui.SVG
	primary  bool
	disabled bool
	onClick  func()
}

type pageStateSpec struct {
	key       string
	tone      pageStateTone
	placement pageStatePlacement
	icon      *ui.SVG
	title     string
	message   string
	actions   []pageStateAction
}

// pageState 只呈现空/错/信息状态；调用方决定文案、图标与动作，组件不读音源或自动重试。
// 整页状态在安全区内居中并可垂直滚动，详情紧凑状态只占列表中的内容行。
func (a *app) pageState(spec pageStateSpec) {
	c := ui.Current()
	p := a.pal
	full := spec.placement == stateFull
	icon := spec.icon
	boxSize, iconSize, iconRadius := float32(48), float32(22), float32(14)
	titleSize, titleLead := float32(15), float32(1.3)
	messageSize := float32(12.5)
	iconToTitle, titleToMessage, textToActions := float32(12), float32(6), float32(12)
	if !full {
		boxSize, iconSize, iconRadius = 32, 18, 10
		titleSize, titleLead = 13.5, 1.4
		messageSize = 12
		iconToTitle = 6
	}
	iconForeground, iconBackground := p.muted, p.hover
	if spec.tone == stateError {
		icon = iconX
		iconForeground, iconBackground = p.accent, p.selected
	} else if icon == nil {
		icon = iconNote
	}
	inner := func() {
		ui.Column().Style(
			style.Width(style.Percent(100)),
			style.MaxWidth(func() style.Length {
				available := mainContentWidth(c) - 2*pagePadding(c)
				return style.Px(max(0, min(520, available)))
			}),
			style.MinWidth(0), style.Align(style.Center),
		).Children(func() {
			ui.Box().Style(
				style.Width(boxSize), style.Height(boxSize), style.Radius(iconRadius),
				style.Align(style.Center), style.Justify(style.Center), style.Background(iconBackground), style.NoShrink(true),
			).Children(func() {
				ui.Icon(icon).Style(style.Width(iconSize), style.Height(iconSize), style.TextColor(iconForeground))
			})
			if spec.title != "" {
				ui.Text(spec.title).Style(
					style.Width(style.Fill), style.Margin(iconToTitle, 0, 0, 0), style.MinWidth(0),
					style.FontSize(libraryTextSize(titleSize)), style.FontWeight(600), style.LineHeight(titleLead),
					style.TextColor(p.text), style.TextAlign(style.Center),
				)
			}
			if spec.message != "" {
				top := titleToMessage
				if spec.title == "" {
					top = iconToTitle
				}
				color := p.muted
				if spec.tone == stateError {
					color = p.accent
				}
				ui.Text(spec.message).Style(
					style.Width(style.Fill), style.Margin(top, 0, 0, 0), style.MinWidth(0),
					style.FontSize(libraryTextSize(messageSize)), style.LineHeight(1.45),
					style.TextColor(color), style.TextAlign(style.Center),
				)
			}
			if len(spec.actions) > 0 {
				top := textToActions
				if spec.title == "" && spec.message == "" {
					top = iconToTitle
				}
				ui.Row().Style(
					style.Width(style.Fill), style.Margin(top, 0, 0, 0), style.Wrap(true),
					style.GapX(10), style.GapY(8), style.Align(style.Center), style.Justify(style.Center),
				).Children(func() {
					for _, action := range spec.actions {
						a.pageStateAction(action)
					}
				})
			}
		})
	}
	if !full {
		ui.Column().Key(spec.key).Style(
			style.Width(style.Fill), style.MinWidth(0), style.Padding(16, 12),
			style.Align(style.Center),
		).Children(inner)
		return
	}
	top, _ := a.insets()
	ui.Column().Style(
		style.Grow(1), style.Width(style.Fill), style.MinHeight(0),
		style.Padding(func() style.Edges { return style.Pad(top, 0, playerBarReserveOf(c), 0) }),
	).Children(func() {
		ui.ScrollView().Key(spec.key).Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
			ui.Column().Style(
				style.Width(style.Fill), style.MinWidth(0),
				style.MinHeight(func() float32 {
					return max(0, c.Size().Get().Height-shellInset-mainHeaderHeight(c.TitleBar().Get())-top-playerBarReserveOf(c)-2*shellBorder)
				}),
				style.Padding(func() style.Edges { return style.Pad(8, pagePadding(c)) }),
				style.Align(style.Center), style.Justify(style.Center),
			).Children(inner)
		})
	})
}

func (a *app) pageStateAction(action pageStateAction) {
	p := a.pal
	attrs := []style.Attr{
		style.Height(style.Auto), style.MinHeight(uiControlHeight), style.Padding(4, 10), style.Gap(6),
		style.Radius(uiControlRadius), style.Align(style.Center), style.Justify(style.Center),
		style.MaxWidth(style.Percent(100)), style.NoShrink(true),
		ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true, Pose: true}),
	}
	if action.primary {
		hover := p.accent.Mix(style.RGB(255, 255, 255), 0.12)
		pressed := p.accent.Mix(style.RGB(0, 0, 0), 0.12)
		attrs = append(attrs, style.Background(p.accent), style.TextColor(p.onAccent),
			style.Hover(style.Background(hover)), style.Pressed(style.Background(pressed), style.Scale(0.97)))
	} else {
		attrs = append(attrs, style.Background(p.surface), style.TextColor(p.text),
			style.BorderWidth(1), style.BorderColor(p.hairline),
			style.Hover(style.Background(p.hover)), style.Pressed(style.Background(p.press), style.Scale(0.97)))
	}
	if action.disabled {
		attrs = append(attrs, style.Opacity(0.5))
	}
	b := ui.ButtonBase().Key(action.key).Label(action.label).Style(attrs...).AccessDisabled(action.disabled)
	b.Children(func() {
		if action.icon != nil {
			ui.Icon(action.icon).Style(style.Width(14), style.Height(14), style.NoShrink(true))
		}
		ui.Text(action.label).Style(
			style.FontSize(libraryTextSize(12.5)), style.FontWeight(500), style.LineHeight(1.3),
			style.TextAlign(style.Center), style.Shrink(1), style.MinWidth(0),
		)
	})
	if action.onClick != nil && !action.disabled {
		b.OnClick(action.onClick)
	}
}

func (a *app) remedyActions() []pageStateAction {
	lib := a.library
	switch {
	case lib.needsSignIn && lib.signedOut():
		return []pageStateAction{{
			key: "sign-in", label: T("Sign In"), icon: iconUser, primary: true,
			onClick: func() { a.promptSignIn(lib) },
		}}
	case lib.needsSetup:
		return []pageStateAction{{
			key: "setup", label: T("Music Sources"), icon: iconSettings, primary: true,
			onClick: func() { a.openSourceSettings() },
		}}
	}
	return nil
}

func (a *app) centered(err string, retry func(), busy ...bool) {
	actions := a.remedyActions()
	loading := len(busy) > 0 && busy[0]
	if retry != nil {
		label := T("Retry")
		if loading {
			label = T("Loading…")
		}
		actions = append(actions, pageStateAction{
			key: "retry", label: label, icon: iconRefresh, primary: len(actions) == 0, disabled: loading, onClick: retry,
		})
	}
	a.pageState(pageStateSpec{
		key: "page-state-error", tone: stateError, placement: stateFull,
		title: T("Unable to load"), message: err, actions: actions,
	})
}

func (a *app) emptyState(key string, icon *ui.SVG, message string) {
	a.pageState(pageStateSpec{key: key, tone: stateEmpty, placement: stateCompact, icon: icon, title: message})
}

func (a *app) infoState(key string, icon *ui.SVG, message string) {
	a.pageState(pageStateSpec{key: key, tone: stateInfo, placement: stateFull, icon: icon, title: message})
}
