package app

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsPanelWidth 返回设置双栏所在的模态面板宽度。真实窗口里模态宽度
// 固定不超过 780 DIP；测试直接挂载设置视图时沿用当前测试画布宽度。
func (a *app) settingsPanelWidth(c *ui.Context) float32 {
	width := c.Size().Get().Width
	if a.settingsOpen {
		return max(0, min(settingsModalWidth, width*0.92))
	}
	return max(0, width)
}

func settingsSidebarWidthFor(panel float32) float32 {
	if panel < 700 {
		return settingsSidebarCompactWidth
	}
	return settingsSidebarWidth
}

func (a *app) settingsSidebarWidth(c *ui.Context) float32 {
	return settingsSidebarWidthFor(a.settingsPanelWidth(c))
}

func (a *app) settingsRightWidth(c *ui.Context) float32 {
	return max(0, a.settingsPanelWidth(c)-a.settingsSidebarWidth(c))
}

// settingsPagePad uses the right pane's inner width: narrower panels keep
// usable columns without widening the modal.
func (a *app) settingsPagePad(c *ui.Context) float32 {
	return 22
}

func (a *app) settingsRowInnerWidth(c *ui.Context) float32 {
	return max(0, a.settingsRightWidth(c)-2*a.settingsPagePad(c)-2*14-2)
}

func (a *app) settingsCardInnerWidth(c *ui.Context) float32 {
	return max(0, a.settingsRightWidth(c)-2*a.settingsPagePad(c)-2*16)
}

func settingsFeedbackHeight(c *ui.Context) float32 {
	line := float32(math.Ceil(float64(uiCaptionSize * textScaleNow(c) * 1.4)))
	return 2 * line
}

type settingsRowKind uint8

const (
	settingsRowRegular settingsRowKind = iota
	settingsRowToggle
)

type settingsRowMetrics struct {
	stacked      bool
	scale        float32
	controlWidth float32
}

func (a *app) settingsRowMetricsFor(c *ui.Context, kind settingsRowKind, preferred func(*ui.Context, float32) float32) settingsRowMetrics {
	scale := textScaleNow(c)
	inner := a.settingsRowInnerWidth(c)
	w := preferred(c, scale)
	stacked := false
	if kind == settingsRowToggle {
		// The native switch keeps its 36 DIP track; keep the label's 140×S
		// reading width before wrapping it to its own line.
		stacked = inner < 140*scale+16+36
	} else if inner < 420*scale || inner-16-w < 140*scale {
		stacked = true
	}
	return settingsRowMetrics{stacked: stacked, scale: scale, controlWidth: w}
}

func (a *app) settingsControlWidthAttr(c *ui.Context, kind settingsRowKind, preferred func(*ui.Context, float32) float32) style.Attr {
	m := ui.Untrack(func() settingsRowMetrics { return a.settingsRowMetricsFor(c, kind, preferred) })
	if m.stacked {
		return style.Width(style.Fill)
	}
	return style.Width(style.Px(m.controlWidth))
}

// settingsResponsiveRow lays label and control side by side while both keep
// their minimum reading widths, and stacks them when the row cannot.
func (a *app) settingsResponsiveRow(kind settingsRowKind, preferred func(*ui.Context, float32) float32, label func(), control func()) {
	c := ui.Current()
	ui.DynamicOn(func() settingsRowMetrics {
		return a.settingsRowMetricsFor(c, kind, preferred)
	}, func(m settingsRowMetrics) {
		if m.stacked {
			ui.Column().Style(
				style.Padding(10, 14), style.Gap(8), style.Align(style.Start), style.MinHeight(44),
			).Children(func() {
				label()
				ui.Box().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Start)).Children(control)
			})
			return
		}
		ui.Row().Style(
			style.Padding(10, 14), style.Gap(16), style.Align(style.Center), style.MinHeight(44),
		).Children(func() {
			label()
			ui.Row().Style(style.NoShrink(true), style.Align(style.Center)).Children(control)
		})
	})
}

func settingsDefaultControlWidth(_ *ui.Context, scale float32) float32 {
	return 170 * scale
}

func settingsMeasuredWidth(c *ui.Context, labels []string, fontSize, scale, minWidth, extra float32) float32 {
	w := minWidth * scale
	for _, label := range labels {
		w = max(w, measureTextWidthFor(c, label, fontSize*scale)+extra)
	}
	return float32(math.Ceil(float64(w)))
}

func settingsChoiceWidth(c *ui.Context, scale float32, labels []string) float32 {
	return settingsMeasuredWidth(c, labels, 13, scale, 170, 46)
}

func settingsChoiceWidthFn(labels []string) func(*ui.Context, float32) float32 {
	return func(c *ui.Context, scale float32) float32 {
		return settingsMeasuredWidth(c, labels, 13, scale, 170, 46)
	}
}

func settingsSegmentedNatural(c *ui.Context, scale float32, labels []string) float32 {
	total := float32(10) // group padding, gaps and border.
	for _, label := range labels {
		total += measureTextWidthFor(c, label, 13*scale) + 26
	}
	return float32(math.Ceil(float64(total)))
}

func settingsSegmentedFillWidth(c *ui.Context, scale float32, labels []string) float32 {
	maxLabel := float32(0)
	for _, label := range labels {
		maxLabel = max(maxLabel, measureTextWidthFor(c, label, 13*scale))
	}
	return float32(math.Ceil(float64(max(170*scale, 10+float32(len(labels))*(maxLabel+26)))))
}

func settingsSegmentedWidth(c *ui.Context, scale float32, labels []string) float32 {
	return settingsSegmentedFillWidth(c, scale, labels)
}

func settingsSegmentedWidthFn(labels []string) func(*ui.Context, float32) float32 {
	return func(c *ui.Context, scale float32) float32 {
		return settingsSegmentedWidth(c, scale, labels)
	}
}

// settingsSegmentedLayout measures localized labels and caps the control at
// the row. Two-option controls share their width equally only when every
// option still fits without an ellipsis; three-option controls (Appearance)
// keep each localized option's natural width so a wider label like System is
// not shortened by an equal split.
func (a *app) settingsSegmentedLayout(c *ui.Context, labels []string) (float32, bool) {
	scale := textScaleNow(c)
	inner := a.settingsRowInnerWidth(c)
	if len(labels) <= 2 {
		w := min(settingsSegmentedFillWidth(c, scale, labels), inner)
		avail := w - 4 - 4*float32(len(labels)-1) - 2
		share := avail/float32(len(labels)) - 24
		fill := len(labels) > 0
		for _, label := range labels {
			if measureTextWidthFor(c, label, 13*scale)+2 > share {
				fill = false
				break
			}
		}
		if fill {
			return w, true
		}
	}
	return min(settingsSegmentedNatural(c, scale, labels), inner), false
}

func settingsActionWidth(c *ui.Context, label string, fontSize, scale float32) float32 {
	return float32(math.Ceil(float64(max(64, measureTextWidthFor(c, label, fontSize*scale)+30))))
}

func settingsLabelBlock(label, desc string, feedback func() string, pal *ui.Signal[palette]) func() {
	return func() {
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Text(label).Style(style.FontSize(libraryTextSize(13.5)), style.FontWeight(500), style.LineHeight(1.3))
			if desc != "" {
				ui.Text(desc).Style(
					style.FontSize(libraryTextSize(12)),
					style.TextColor(func() style.Color { return pal.Get().muted }),
					style.LineHeight(1.4),
				)
			}
			if feedback != nil {
				c := ui.Current()
				ui.Box().Style(style.Height(func() style.Length { return style.Px(settingsFeedbackHeight(c)) }), style.Width(style.Fill)).Children(func() {
					ui.Text(feedback).Style(
						style.FontSize(libraryTextSize(uiCaptionSize)),
						style.LineHeight(1.4),
						style.MaxLines(2),
						style.TextColor(func() style.Color { return pal.Get().accent }),
					)
				})
			}
		})
	}
}

type settingsRowOption func(*settingsRowKind, *func(*ui.Context, float32) float32)

func settingsRowPreferred(preferred func(*ui.Context, float32) float32) settingsRowOption {
	return func(_ *settingsRowKind, p *func(*ui.Context, float32) float32) { *p = preferred }
}

func settingsRowToggleOption() settingsRowOption {
	return func(k *settingsRowKind, _ *func(*ui.Context, float32) float32) { *k = settingsRowToggle }
}

type settingsRow func(label, desc string, control func(), options ...settingsRowOption)

func settingsRowOptions(options []settingsRowOption) (settingsRowKind, func(*ui.Context, float32) float32) {
	kind, preferred := settingsRowRegular, settingsDefaultControlWidth
	for _, option := range options {
		if option != nil {
			option(&kind, &preferred)
		}
	}
	return kind, preferred
}

func (a *app) settingsRowView(pal *ui.Signal[palette], label, desc string, control func(), options ...settingsRowOption) {
	a.settingsRowFeedback(pal, label, desc, control, nil, options...)
}

// settingsRowFeedback reserves the error slot so a failure never moves the
// controls below it.
func (a *app) settingsRowFeedback(pal *ui.Signal[palette], label, desc string, control func(), feedback func() string, options ...settingsRowOption) {
	kind, preferred := settingsRowOptions(options)
	a.settingsResponsiveRow(kind, preferred, settingsLabelBlock(label, desc, feedback, pal), control)
}
