package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/player"
)

type palette struct {
	dark      bool
	bg        style.Color // 内容背景
	sidebar   style.Color // 侧栏下方无材质区域
	text      style.Color
	muted     style.Color
	faint     style.Color
	hairline  style.Color
	hover     style.Color
	press     style.Color
	accent    style.Color
	onAccent  style.Color
	cardShade style.Color
}

var (
	btnTransition   = &ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true}
	toastTransition = &ui.Transition{Animation: ui.Snappy, Opacity: true, Pose: true, Position: true}
)

// useAccent 同步主题悬停和按下颜色；此前主按钮悬停会变回框架蓝色。
// 浅色主题加深，深色主题悬停时变亮。
func useAccent(t *ui.Theme, p palette) {
	black, white := style.Hex("#000000"), style.Hex("#ffffff")
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.AccentHover, t.AccentPressed = p.accent.MixOklab(black, 0.1), p.accent.MixOklab(black, 0.2)
	if p.dark {
		t.AccentHover, t.AccentPressed = p.accent.MixOklab(white, 0.15), p.accent.MixOklab(black, 0.15)
	}
}

type accentPreset struct {
	id    string
	label string
	dark  style.Color
	light style.Color
}

var accentPresets = []accentPreset{
	{id: "", label: N("Coral"), dark: style.Oklch(0.68, 0.16, 26), light: style.Oklch(0.58, 0.16, 26)},
	{id: "indigo", label: N("Indigo"), dark: style.Oklch(0.69, 0.16, 266), light: style.Oklch(0.54, 0.17, 266)},
	{id: "amber", label: N("Amber"), dark: style.Oklch(0.75, 0.15, 70), light: style.Oklch(0.58, 0.16, 65)},
	{id: "jade", label: N("Jade"), dark: style.Oklch(0.71, 0.14, 162), light: style.Oklch(0.53, 0.14, 162)},
	{id: "violet", label: N("Violet"), dark: style.Oklch(0.69, 0.16, 305), light: style.Oklch(0.55, 0.17, 305)},
}

func accentPresetFor(id string) accentPreset {
	for _, pr := range accentPresets {
		if pr.id == id {
			return pr
		}
	}
	return accentPresets[0]
}

func paletteFor(t *ui.Theme) palette {
	return paletteForAccent(t, "")
}

func paletteForAccent(t *ui.Theme, accentID string) palette {
	pr := accentPresetFor(accentID)
	if t.Dark {
		return palette{
			dark:      true,
			bg:        style.Hex("#0e0f12"),
			sidebar:   style.Hex("#16171d"),
			text:      style.Hex("#f4f5f8"),
			muted:     style.RGBA(230, 232, 245, 0.58),
			faint:     style.RGBA(230, 232, 245, 0.32),
			hairline:  style.RGBA(255, 255, 255, 0.08),
			hover:     style.RGBA(255, 255, 255, 0.06),
			press:     style.RGBA(255, 255, 255, 0.11),
			accent:    pr.dark,
			onAccent:  style.Hex("#ffffff"),
			cardShade: style.RGBA(0, 0, 0, 0.48),
		}
	}
	return palette{
		bg:        style.Hex("#faf9f6"),
		sidebar:   style.Hex("#f2f0eb"),
		text:      style.Hex("#1c1b19"),
		muted:     style.RGBA(28, 27, 25, 0.62),
		faint:     style.RGBA(28, 27, 25, 0.36),
		hairline:  style.RGBA(28, 27, 25, 0.08),
		hover:     style.RGBA(28, 27, 25, 0.045),
		press:     style.RGBA(28, 27, 25, 0.085),
		accent:    pr.light,
		onAccent:  style.Hex("#ffffff"),
		cardShade: style.RGBA(28, 27, 25, 0.14),
	}
}

type cardSurface struct {
	bg      style.Color
	border  style.Color
	divider style.Color
	shadow  style.BoxShadow
}

// settingsCardSurface 返回方案 C 统一的抬升玻璃卡片表面样式，供设置各子页共用。
func settingsCardSurface(p palette) cardSurface {
	if p.dark {
		return cardSurface{
			bg:      style.RGBA(255, 255, 255, 0.038),
			border:  style.RGBA(255, 255, 255, 0.085),
			divider: style.RGBA(255, 255, 255, 0.06),
			shadow:  style.BoxShadow{X: 0, Y: 6, Blur: 22, Spread: -8, Color: style.RGBA(0, 0, 0, 0.38)},
		}
	}
	return cardSurface{
		bg:      style.RGBA(255, 255, 255, 0.84),
		border:  style.RGBA(28, 27, 25, 0.08),
		divider: style.RGBA(28, 27, 25, 0.06),
		shadow:  style.BoxShadow{X: 0, Y: 4, Blur: 16, Spread: -6, Color: style.RGBA(28, 27, 25, 0.08)},
	}
}

type dialogLook struct {
	scrim    style.Color
	bg       style.Color
	border   style.Color
	cancelBg style.Color
	shadow   style.BoxShadow
}

// dialogColors 返回不随窗口透明材质变透的高不透明模态弹窗表面，确保浮在专辑封面之上始终清晰。
func dialogColors(p palette) dialogLook {
	if p.dark {
		return dialogLook{
			scrim:    style.RGBA(0, 0, 0, 0.58),
			bg:       style.RGBA(24, 25, 33, 0.98),
			border:   style.RGBA(255, 255, 255, 0.14),
			cancelBg: style.RGBA(255, 255, 255, 0.09),
			shadow:   style.BoxShadow{X: 0, Y: 28, Blur: 64, Spread: -10, Color: style.RGBA(0, 0, 0, 0.65)},
		}
	}
	return dialogLook{
		scrim:    style.RGBA(18, 17, 15, 0.36),
		bg:       style.RGBA(252, 251, 248, 0.99),
		border:   style.RGBA(28, 27, 25, 0.12),
		cancelBg: style.RGBA(28, 27, 25, 0.07),
		shadow:   style.BoxShadow{X: 0, Y: 20, Blur: 48, Spread: -10, Color: style.RGBA(28, 27, 25, 0.22)},
	}
}

// iconButton 无边框，悬停显示柔和圆底，按下时轻微缩小。
func iconButton(icon *ui.SVG, size float32, color style.Color, label string) ui.Element {
	b := roundButton(size, color, label)
	b.Children(func() { ui.Icon(icon).Style(style.Width(size), style.Height(size)) })
	return b
}

// playButton 的图标在播放和暂停间切换。
func playButton(playing func() bool, size float32, color style.Color) ui.Element {
	b := roundButton(size, color, T("Play/Pause"))
	b.Children(func() { playPause(playing, size) })
	return b
}

// playPause 用缩放、淡入淡出和轻微弹性过渡播放与暂停图标。
func playPause(playing func() bool, size float32) {
	v := ui.AnimateTo(func() float32 {
		if playing() {
			return 1
		}
		return 0
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	ui.Box().Style(style.Width(size), style.Height(size)).Children(func() {
		ui.Icon(iconPlay).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size),
			style.Dynamic(func() style.Attr {
				shown := max(0, min(1, 1-v.Get()))
				if shown <= 0.01 {
					return style.Of(style.Opacity(0), style.Invisible(true))
				}
				sc := 0.4 + 0.6*shown
				return style.Of(style.Opacity(shown), style.Scale(sc))
			}),
		)
		ui.Icon(iconPause).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size),
			style.Dynamic(func() style.Attr {
				shown := max(0, min(1, v.Get()))
				if shown <= 0.01 {
					return style.Of(style.Opacity(0), style.Invisible(true))
				}
				sc := 0.4 + 0.6*shown
				return style.Of(style.Opacity(shown), style.Scale(sc))
			}),
		)
	})
}

func roundButton(size float32, color style.Color, label string) ui.Element {
	return ui.ButtonBase().Label(label).Style(
		style.Width(size+16), style.Height(size+16),
		style.Align(style.Center), style.Justify(style.Center),
		style.Radius(999), style.TextColor(color),
		style.Background(style.Transparent),
		style.Hover(style.Background(style.RGBA(128, 128, 128, 0.14))),
		style.Pressed(style.Scale(0.88)),
		ui.Animate(btnTransition),
	)
}

func pillButton(icon *ui.SVG, label string, bg, fg style.Color) ui.Element {
	hoverBg := bg.Mix(style.RGB(255, 255, 255), 0.12)
	b := ui.ButtonBase().Style(
		style.Height(36), style.Padding(0, 18, 0, 18), style.Gap(8),
		style.Radius(999), style.Align(style.Center),
		style.TextColor(fg), style.Background(bg),
		style.Hover(style.Background(hoverBg)),
		style.Pressed(style.Scale(0.96)),
		ui.Animate(btnTransition),
	)
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Width(14), style.Height(14))
		}
		ui.Text(label).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
	})
	return b
}

// cover 加载时保留同尺寸占位，加载完成后在原位平滑淡入。
func (a *app) cover(url string, px int, size, radius float32) ui.Element {
	a.ensureSignals()
	p := a.pal
	keyURL := sized(url, px)
	getBmp := func() *ui.Bitmap {
		a.sigUI.artRev.Get()
		return bitmap(a.art.get(keyURL, false))
	}
	in := artFadeIn(getBmp)
	box := ui.Box().Style(
		style.Width(size), style.Height(size), style.Radius(radius),
		style.Align(style.Center), style.Justify(style.Center),
		style.Background(p.hover),
	)
	box.Children(func() {
		ui.Icon(iconNote).Style(
			style.Width(size*0.3), style.Height(size*0.3),
			style.TextColor(p.faint),
			style.Opacity(func() float32 { return max(0, 1-in.Get()) }),
		)
		artImageReactive(getBmp, radius, in)
	})
	return box
}

// bitmap 在封面加载期间返回 nil。
func bitmap(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.bmp
}

// backdrop 在封面加载期间返回 nil。
func backdrop(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.backdrop
}

var artFade = ui.Animation{Duration: 320 * time.Millisecond}

// artFadeIn 仅在显示期间加载完成时淡入，首次显示前已就绪则直接显示为 1。
func artFadeIn(getBmp func() *ui.Bitmap) *ui.Animated {
	return ui.AnimateTo(func() float32 {
		if getBmp() == nil {
			return 0
		}
		return 1
	}, artFade)
}

// artImageReactive 按圆角半径和淡入进度铺满父元素。
func artImageReactive(getBmp func() *ui.Bitmap, radius float32, in *ui.Animated) {
	ui.Show(func() bool { return getBmp() != nil }, func() {
		ui.Image(func() ui.ImageSource { return getBmp() }).
			Fit(ui.Cover).
			Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
				style.Radius(radius),
				ui.LiveOpacity(in),
			)
	})
}

func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return T("Good night")
	case h < 12:
		return T("Good morning")
	case h < 18:
		return T("Good afternoon")
	default:
		return T("Good evening")
	}
}

// bars 按帧平滑频段值，空闲时均衡条保持低位。
type barState struct {
	h    [player.Bands]float32
	last time.Time
}

func (st *barState) step(now time.Time, target [player.Bands]float32, live bool) {
	dt := float32(now.Sub(st.last).Seconds())
	if st.last.IsZero() || dt > 0.2 {
		dt = 0.016
	}
	st.last = now
	for i := range st.h {
		tg := target[i]
		if !live {
			tg = 0
		}
		k := float32(18) // 快速上升
		if tg < st.h[i] {
			k = 6 // 缓慢下降
		}
		st.h[i] += (tg - st.h[i]) * min(1, k*dt)
	}
}

// group 返回频段区间 [from, to) 的均值。
func (st *barState) group(from, to int) float32 {
	var s float32
	for i := from; i < to; i++ {
		s += st.h[i]
	}
	return s / float32(to-from)
}

func drawBars(p *ui.Painter, r ui.Rect, st *barState, n int, color style.Color, minH float32) {
	gap := r.W / float32(n) * 0.38
	w := (r.W - gap*float32(n-1)) / float32(n)
	per := player.Bands / n
	for i := range n {
		// 低频本身较强，调整响应以平衡显示。
		v := st.group(i*per, (i+1)*per)
		v = v * v * 1.15
		h := max(minH, min(r.H, r.H*v))
		x := r.X + float32(i)*(w+gap)
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
	}
}

// segmented 使用等宽分段与滑动胶囊表示选择；选中变化时调用 onChange。
func segmented(initial int, onChange func(int), labels ...string) {
	c := ui.Current()
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	const height, inset, radius = 24, 2, 6
	width := float32(0)
	for _, l := range labels {
		lay := ui.ShapeText(l, style.FontSize(13), 0)
		width = max(width, lay.Width+26)
	}
	track, capsule, divider := style.RGBA(0, 0, 0, 0.06), style.RGB(255, 255, 255), style.RGBA(0, 0, 0, 0.13)
	if t.Dark {
		track, capsule, divider = style.RGBA(255, 255, 255, 0.08), style.RGBA(255, 255, 255, 0.24), style.RGBA(255, 255, 255, 0.13)
	}
	sel := ui.NewSignal(initial)
	parts := ui.SegmentedBase(sel)
	at := ui.AnimateTo(func() float32 { return float32(sel.Get()) }, ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}})
	n := len(labels)
	dark := t.Dark
	parts.Group.Style(
		style.Height(height), style.Padding(inset), style.Radius(radius), style.Background(track),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		cur := at.Peek()
		// 分隔线避开当前胶囊两侧。
		for i := 1; i < n; i++ {
			if d := float32(i) - cur; d > -1 && d < 2 {
				continue
			}
			x := r.X + inset + float32(i)*width
			p.Fill(ui.Rect{X: x - 0.5, Y: r.Y + 6, W: 1, H: r.H - 12}, divider, 0)
		}
		pill := ui.Rect{X: r.X + inset + cur*width, Y: r.Y + inset, W: width, H: r.H - 2*inset}
		if !dark {
			p.Shadow(pill, radius-1, 0, 0.5, 1, 0, style.RGBA(0, 0, 0, 0.2))
			p.Shadow(pill, radius-1, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.06))
		}
		p.Fill(pill, capsule, radius-1)
	}).Children(func() {
		for i, l := range labels {
			idx := i
			parts.Segment().Style(
				style.Width(width), style.Height(height-2*inset),
				style.Align(style.Center), style.Justify(style.Center),
				style.Radius(radius-1),
				style.Pressed(style.Background(divider)),
			).OnClick(func() {
				if onChange != nil {
					onChange(idx)
				}
			}).Children(func() {
				ui.Text(l).Style(style.FontSize(13), style.TextColor(style.Palette.Text), style.SingleLine(true))
			})
		}
	})
	ui.Effect(func() {
		at.Get()
		parts.Group.Repaint()
	})
}

// paged 保存分页加载状态。
type paged struct {
	loaded  bool // 首页是否已加载
	loading bool
	more    bool   // 已加载页面之后是否还有下一页
	err     string // 上一页失败原因
}

// pageFoot 在列表底部距视口一屏内时请求下一页，失败时提供重试。
func (a *app) pageFoot(pg *paged, next func()) {
	a.ensureSignals()
	foot := ui.Row().Key("foot").Style(style.Height(56), style.Gap(12), style.Align(style.Center), style.Justify(style.Center))
	foot.Children(func() {
		ui.Dynamic(func() {
			a.sigUI.libRev.Get()
			switch {
			case pg.loading:
				ui.Text(T("Loading…")).Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
			case pg.err != "":
				ui.Text(pg.err).Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
				ui.Button(T("Retry")).Key("retry").OnClick(func() {
					next()
				})
			}
		})
	})
	inView := foot.InView(ui.InViewOptions{Margin: style.Pad(400)})
	ui.Effect(func() {
		visible := inView.Get()
		a.sigUI.libRev.Get()
		if visible && pg.more && !pg.loading && pg.err == "" {
			next()
		}
	})
}

const (
	toastTypeInfo  = "info"
	toastTypeError = "error"
)

func (a *app) showToast(msg string, isErr bool) {
	a.toast = msg
	a.toastErr = isErr
	if !a.sigUI.ready {
		return
	}
	prev := a.sigUI.toastSig.Peek()
	a.sigUI.toastSig.Set(toastEvent{seq: prev.seq + 1, title: msg, isErr: isErr})
}

func (a *app) showSettingsToast(msg string, isErr bool) {
	a.settingsToast = msg
	a.settingsToastErr = isErr
	if !a.sigUI.ready {
		return
	}
	prev := a.sigUI.settingsToastSig.Peek()
	a.sigUI.settingsToastSig.Set(toastEvent{seq: prev.seq + 1, title: msg, isErr: isErr})
}

// appToastViewport 按 Lite-Music 深浅主题统一渲染浮层提示，避免默认反色白块，
// 并按窗口布局锚定在内容区居中、避开侧栏分割线和底部播放栏。
func appToastViewport(pFn func() palette, leftFn, bottomFn func() float32, maxWidth float32) {
	c := ui.Current()
	ui.ToastViewportBase(func(viewport ui.Element) {
		viewport.Style(
			style.Position(style.Absolute),
			style.Left(func() style.Length { return style.Px(leftFn()) }),
			style.Right(0),
			style.Bottom(func() style.Length { return style.Px(bottomFn()) }),
			style.Align(style.Center),
			style.Gap(8),
		)
	}, func(toast ui.ToastParts) {
		p := pFn()
		isErr := toast.Type == toastTypeError
		fill := style.RGBA(255, 255, 255, 0.97)
		border := style.RGBA(0, 0, 0, 0.10)
		shadowColor := style.RGBA(0, 0, 0, 0.16)
		shadowY, shadowBlur := float32(8), float32(24)
		if p.dark {
			fill = style.RGBA(34, 35, 42, 0.96)
			border = style.RGBA(255, 255, 255, 0.12)
			shadowColor = style.RGBA(0, 0, 0, 0.50)
			shadowY, shadowBlur = 10, 28
		}
		if isErr {
			if p.dark {
				fill = fill.MixOklab(p.accent, 0.08)
				border = p.accent.Alpha(0.45)
			} else {
				fill = fill.MixOklab(p.accent, 0.05)
				border = p.accent.Alpha(0.35)
			}
		}
		box := toast.Root.Style(
			style.Direction(style.Horizontal), style.Align(style.Start),
			style.Gap(8), style.Padding(9, 14), style.Radius(12), style.MaxWidth(maxWidth),
			style.Background(fill), style.BorderWidth(1), style.BorderColor(border),
			style.Shadow(style.BoxShadow{Y: shadowY, Blur: shadowBlur, Spread: -4, Color: shadowColor}),
			style.TextColor(p.text),
			style.Enter(style.Opacity(0), style.Y(8), style.Scale(0.96)),
			style.Exit(style.Opacity(0), style.Y(4), style.Scale(0.98)),
			ui.Animate(toastTransition),
		)
		_ = c
		box.Children(func() {
			if isErr {
				ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(p.accent), style.Margin(6, 0, 0, 0), style.NoShrink(true))
			}
			ui.Text(toast.Title).Style(style.FontSize(12.5), style.FontWeight(500), style.LineHeight(1.4), style.TextColor(p.text), style.Shrink(1), style.MinWidth(0))
			if toast.Action != "" {
				toast.ActionButton().Style(
					style.Padding(2, 8), style.Radius(6), style.TextColor(p.accent), style.FontWeight(600),
				).Children(func() { ui.Text(toast.Action).Style(style.FontSize(12.5)) })
			}
		})
	})
}
