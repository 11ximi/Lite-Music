package app

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const dialogMargin float32 = 16

// dialogFrameSize keeps every modal within the window with a 16 DIP safe
// margin on each side; its natural width stays fixed until the room is
// narrower.
func dialogFrameSize(c *ui.Context, natural float32) (float32, float32) {
	size := c.Size().Get()
	return min(natural, max(0, size.Width-2*dialogMargin)), max(0, size.Height-2*dialogMargin)
}

// dialogScrim dims the window behind a modal without blur or material.
func dialogScrim(p palette) style.Color {
	if p.dark {
		return style.RGBA(0, 0, 0, 0.50)
	}
	return style.RGBA(0, 0, 0, 0.35)
}

func dialogPanelStyle(c *ui.Context, p palette, natural float32) []style.Attr {
	return []style.Attr{
		style.Width(func() style.Length {
			w, _ := dialogFrameSize(c, natural)
			return style.Px(w)
		}),
		style.MaxHeight(func() float32 {
			_, h := dialogFrameSize(c, natural)
			return h
		}),
		style.Padding(16), style.Gap(10),
		style.Background(p.raised), style.BorderWidth(1), style.BorderColor(p.controlBorder),
		style.Radius(uiPanelRadius),
		style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -4, Color: p.cardShade}),
	}
}

func dialogTitleText[V ui.StringValue](v V) ui.Element {
	return ui.Text(v).Role(ui.RoleHeading).Style(
		style.FontSize(libraryTextSize(15)), style.FontWeight(600), style.LineHeight(1.3),
	)
}

func dialogBodyText[V ui.StringValue](v V, color style.Color) ui.Element {
	return ui.Text(v).Style(
		style.FontSize(libraryTextSize(12.5)), style.LineHeight(1.45), style.TextColor(color),
	)
}

func dialogLabel(text string) func() string {
	return func() string { return text }
}

// dialogButton is the shared modal action: raised or accent surface, natural
// text scaling, whole-label wrapping and no press scale.
func dialogButton(p palette, key string, label func() string, primary bool, disabled func() bool, onClick func()) ui.Element {
	attrs := []style.Attr{
		style.Height(style.Auto), style.MinHeight(uiControlHeight), style.Padding(4, 10), style.Gap(6),
		style.Radius(uiControlRadius), style.Align(style.Center), style.Justify(style.Center),
		style.MaxWidth(style.Percent(100)), style.NoShrink(true),
		style.Disabled(style.Opacity(0.5)),
		ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true, Pose: true}),
	}
	if primary {
		attrs = append(attrs,
			style.Background(p.accent), style.TextColor(p.onAccent),
			style.Hover(style.Background(p.accent.Mix(style.RGB(255, 255, 255), 0.12))),
			style.Pressed(style.Background(p.accent.Mix(style.RGB(0, 0, 0), 0.12)), style.Scale(0.97)),
		)
	} else {
		attrs = append(attrs,
			style.Background(p.surface), style.TextColor(p.text),
			style.BorderWidth(1), style.BorderColor(p.hairline),
			style.Hover(style.Background(p.hover)),
			style.Pressed(style.Background(p.press), style.Scale(0.97)),
		)
	}
	b := ui.ButtonBase().Key(key).Label(label).Style(attrs...)
	if disabled != nil {
		b.Disabled(disabled).AccessDisabled(disabled)
	}
	b.Children(func() {
		ui.Text(label).Style(
			style.FontSize(libraryTextSize(12.5)), style.FontWeight(500), style.LineHeight(1.3),
			style.TextAlign(style.Center), style.MinWidth(0),
		)
	})
	if onClick != nil {
		b.OnClick(onClick)
	}
	return b
}

func dialogActionWidth(label string, scale float32) float32 {
	w := ui.ShapeText(label, style.Of(
		style.Font(uiFont), style.FontSize(12.5*scale), style.FontWeight(500),
	), 0).Width
	return float32(math.Ceil(float64(w + 20)))
}

func dialogActionsRow(content func()) ui.Element {
	return ui.Row().Style(
		style.Width(style.Fill), style.Wrap(true), style.Justify(style.End),
		style.GapX(8), style.GapY(6), style.NoShrink(true),
	).Children(content)
}

// dialogShell lays out the shared modal: one scroll region for title and
// content, with a fixed action row that stays visible when content scrolls.
// Glass material replaces the opaque panel background where it is enabled.
func (a *app) dialogShell(c *ui.Context, p palette, panel ui.Element, natural float32, bodyKey string, content, notice, actions func()) {
	panel.Style(dialogPanelStyle(c, p, natural)...)
	panel.MaterialFunc(a.floatingGlassMaterial(c, func() palette { return p }))
	scroll := ui.NewScrollState()
	body := ui.ScrollView().Key(bodyKey).TrackScroll(scroll).KeepScrollbars(true).ScrollbarAxes(false, true).Style(
		style.Width(style.Fill), style.Shrink(1), style.MinHeight(0), style.Gap(10),
	).Children(content)
	if notice != nil {
		notice()
	}
	dialogActionsRow(actions)
	panel.OnKey(func(k ui.KeyEvent) bool {
		return dialogScrollKey(k, scroll, body)
	})
}

// dialogScrollKey lets the keyboard scroll the modal body while focus sits on
// its fixed initial action, matching the ScrollView wheel and key behavior.
func dialogScrollKey(k ui.KeyEvent, scroll *ui.ScrollState, body ui.Element) bool {
	maxY := scroll.MaxY()
	if maxY <= 0 {
		return false
	}
	line := float32(40)
	view := body.Bounds().H
	if view <= 0 {
		view = 200
	}
	page := max(line, view-line)
	next := scroll.Y()
	switch {
	case k.Key == ui.KeySpace && k.Mods == ui.Shift:
		next -= page
	case k.Mods != 0:
		return false
	case k.Key == ui.KeyDown:
		next += line
	case k.Key == ui.KeyUp:
		next -= line
	case k.Key == ui.KeyPageDown || k.Key == ui.KeySpace:
		next += page
	case k.Key == ui.KeyPageUp:
		next -= page
	case k.Key == ui.KeyHome:
		next = 0
	case k.Key == ui.KeyEnd:
		next = maxY
	default:
		return false
	}
	next = min(maxY, max(0, next))
	if next != scroll.Y() {
		scroll.ScrollTo(0, next)
	}
	return true
}
