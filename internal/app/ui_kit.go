package app

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/player"
)

// Arc 的尺寸以 DIP 表示；共享控件与代表性页面使用同一套基线。
const (
	contentBackgroundLight = "#faf8f5"
	contentBackgroundDark  = "#211f1e"
	// 原生窗口启动与材质回退也使用同一内容底色，避免首帧显示旧主题。
	materialBackground = "light-dark(" + contentBackgroundLight + ", " + contentBackgroundDark + ")"

	pagePad            = 24
	pageGap            = 8
	uiTitleSize        = 22
	uiSectionSize      = 16
	uiBodySize         = 14
	uiCaptionSize      = 12
	uiControlHeight    = 36
	uiControlRadius    = 8
	uiPanelRadius      = 14
	uiGroupGap         = 20
	shellInset         = 8
	shellGap           = 8
	shellBorder        = 1
	listToolsHeight    = 36
	playerClockWidth   = 52
	shellWallpaperTint = 0.8
)

type palette struct {
	dark          bool
	bg            style.Color // 内容纸面；旧页面暂保留 bg 命名。
	sidebar       style.Color // 主题外壳；完整外壳布局在阶段 2 迁移。
	raised        style.Color // 设置卡片与浮层承载面。
	surface       style.Color // 输入、按钮和分段控件的中性表面。
	text          style.Color
	muted         style.Color
	faint         style.Color // 旧页面的时长等有效信息仍保持次级文字对比度。
	hairline      style.Color // 装饰分隔线，不用于识别输入控件。
	controlBorder style.Color
	hover         style.Color
	press         style.Color
	selected      style.Color
	accent        style.Color
	onAccent      style.Color
	focus         style.Color
	danger        style.Color
	warning       style.Color
	success       style.Color
	cardShade     style.Color
}

// paper 恢复内容纸面的不透明度；材质调节后的 bg 只供旧窗口表面兼容使用。
func (p palette) paper() style.Color {
	paper := p.bg
	paper.A = 255
	return paper
}

// desktopLyricsTextShadow selects the stronger opposite edge from the same
// theme. A small edge helps on wallpaper without adding a background pane.
func desktopLyricsTextShadow(ink style.Color, p palette) style.Color {
	luminance := func(c style.Color) float64 {
		linear := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
	}
	contrast := func(c style.Color) float64 {
		x, y := luminance(ink), luminance(c)
		return (max(x, y) + 0.05) / (min(x, y) + 0.05)
	}
	if contrast(p.text) > contrast(p.raised) {
		return p.text.Alpha(0.9)
	}
	return p.raised.Alpha(0.9)
}

func (p palette) solidShell() style.Color {
	shell := p.sidebar
	shell.A = 255
	return shell
}

// wallpaperWash 在浅色照片上提亮、深色照片上压暗，让次级文字保持对比度。
func (p palette) wallpaperWash() style.Color {
	wash := p.solidShell()
	if !p.dark {
		wash = wash.Mix(p.raised, 0.4)
	}
	return wash
}

// applyTheme 将框架控件也接入应用颜色，避免 Select、Button 和浮层各用一套配色。
func applyTheme(t *ui.Theme, p palette) {
	t.Background, t.Surface = p.bg, p.surface
	t.SurfaceHover, t.SurfacePressed = p.hover, p.press
	t.Text, t.TextMuted = p.text, p.muted
	t.Border, t.BorderStrong = p.controlBorder, p.controlBorder
	t.Focus, t.Selection = p.focus, p.selected
	t.Danger, t.Warning, t.Success = p.danger, p.warning, p.success
	t.Scrollbar = p.muted.Alpha(0.55)
	t.Radius, t.FontSize, t.Spacing = uiControlRadius, uiBodySize, 4
	t.FocusRingWidth, t.FocusRingOffset = 2, 2
	useAccent(t, p)
}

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

func paletteFor(t *ui.Theme) palette {
	if t.Dark {
		return palette{
			dark:          true,
			bg:            style.Hex(contentBackgroundDark),
			sidebar:       style.Hex("#302b2a"),
			raised:        style.Hex("#35302d"),
			surface:       style.Hex("#302b2a"),
			text:          style.Hex("#f2ece7"),
			muted:         style.Hex("#bdb0a8"),
			faint:         style.Hex("#bdb0a8"),
			hairline:      style.Hex("#514843"),
			controlBorder: style.Hex("#9c8980"),
			hover:         style.Hex("#3d3531"),
			press:         style.Hex("#4a3d37"),
			selected:      style.Hex("#503733"),
			accent:        style.Hex("#f09a91"),
			onAccent:      style.Hex("#2d1c1a"),
			focus:         style.Hex("#f4b4aa"),
			danger:        style.Hex("#f09a91"),
			warning:       style.Hex("#e7c27c"),
			success:       style.Hex("#91c5a5"),
			cardShade:     style.RGBA(0, 0, 0, 0.28),
		}
	}
	return palette{
		bg:            style.Hex(contentBackgroundLight),
		sidebar:       style.Hex("#e9dcd8"),
		raised:        style.Hex("#ffffff"),
		surface:       style.Hex("#f3eeea"),
		text:          style.Hex("#2c2725"),
		muted:         style.Hex("#615650"),
		faint:         style.Hex("#615650"),
		hairline:      style.Hex("#ded6d0"),
		controlBorder: style.Hex("#8a7b72"),
		hover:         style.Hex("#f0e7e2"),
		press:         style.Hex("#e5d8d1"),
		selected:      style.Hex("#e9d0cc"),
		accent:        style.Hex("#9f352f"),
		onAccent:      style.Hex("#ffffff"),
		focus:         style.Hex("#9f352f"),
		danger:        style.Hex("#9f352f"),
		warning:       style.Hex("#79530c"),
		success:       style.Hex("#28613f"),
		cardShade:     style.RGBA(44, 39, 37, 0.12),
	}
}

type popover struct {
	fill, edge, track, knob style.Color
}

// popoverPalette reads the current theme for a mounted floating panel; the
// binding keeps an already open popover in step with theme changes.
func popoverPalette(a *app, c *ui.Context) palette {
	a.watchModel()
	c.Theme()
	return a.pal
}

func popoverShadow(p palette) style.BoxShadow {
	return style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -4, Color: p.cardShade}
}

func popoverInk(a *app, c *ui.Context, pick func(palette) style.Color) func() style.Color {
	return func() style.Color { return pick(popoverPalette(a, c)) }
}

func popoverFont(c *ui.Context, size float32) func() float32 {
	return func() float32 { return size * textScaleNow(c) }
}

// popoverPanelAttrs is the shared look of custom popovers and native menus:
// an opaque raised panel, a 1 DIP control border, the panel radius and a
// single theme shadow, scrollable up to 400 DIP scaled by text size.
func popoverPanelAttrs(a *app, c *ui.Context) []style.Attr {
	return []style.Attr{
		style.Dynamic(func() style.Attr {
			p := popoverPalette(a, c)
			return style.Of(
				style.Padding(5), style.Gap(0), style.Radius(uiPanelRadius),
				style.Background(p.raised), style.BorderWidth(1), style.BorderColor(p.controlBorder),
				style.Shadow(popoverShadow(p)),
			)
		}),
		style.MaxHeight(func() float32 {
			return min(popoverFont(c, 400)(), max(float32(0), c.Size().Get().Height-32))
		}),
		style.Overflow(style.Scroll),
	}
}

// popoverRowAttrs keeps every custom popover row at the same metrics and
// state colors; the state bundle follows the current palette.
func popoverRowAttrs(a *app, c *ui.Context) []style.Attr {
	return []style.Attr{
		style.MinHeight(popoverFont(c, 30)),
		style.Padding(0, 8), style.Gap(8), style.Radius(8), style.Align(style.Center),
		style.Dynamic(func() style.Attr {
			p := popoverPalette(a, c)
			return style.Of(
				style.Hover(style.Background(p.hover)),
				style.Pressed(style.Background(p.press)),
				style.Focused(style.Background(p.selected)),
				style.FocusVisible(style.Background(p.selected)),
				style.Checked(style.Background(p.selected)),
				style.Disabled(style.Background(style.Transparent)),
			)
		}),
	}
}

func popoverTitleAttrs(a *app, c *ui.Context) []style.Attr {
	return []style.Attr{
		style.FontSize(popoverFont(c, 11)), style.FontWeight(600),
		style.TextColor(popoverInk(a, c, func(p palette) style.Color { return p.muted })),
		style.SingleLine(true), style.Padding(4, 8, 2, 8),
	}
}

func popoverDividerAttrs(a *app, c *ui.Context) []style.Attr {
	return []style.Attr{
		style.Height(1), style.Margin(4, 8),
		style.Background(popoverInk(a, c, func(p palette) style.Color { return p.hairline })),
	}
}

// styleMenu dresses a native MyGo menu with the same panel, row and
// separator tokens. MyGo keeps its own Accent highlight on the active row.
func (a *app) styleMenu(m *ui.Menu) {
	c := ui.Current()
	p := a.pal
	m.Style(
		style.Padding(5), style.Radius(uiPanelRadius),
		style.Background(p.raised), style.BorderWidth(1), style.BorderColor(p.controlBorder),
		style.Shadow(popoverShadow(p)),
	)
	m.ItemStyle(
		style.MinHeight(30*textScaleNow(c)), style.Padding(0, 8), style.Radius(8),
	)
	m.SeparatorStyle(style.Margin(4, 8), style.Background(p.hairline))
}

func popoverColors(dark bool) popover {
	p := paletteFor(&ui.Theme{Dark: dark})
	knob := p.text
	if !dark {
		knob = p.raised
	}
	return popover{fill: p.raised, edge: p.controlBorder, track: p.controlBorder, knob: knob}
}

// pagePadding follows the viewport so the minimum window keeps usable content.
func pagePadding(c *ui.Context) float32 {
	if c.Size().Get().Width < 1000 {
		return 16
	}
	return pagePad
}

func detailCoverSize(c *ui.Context) float32 {
	if c.Size().Get().Width < 1000 {
		return 144
	}
	return 176
}

func measureTextWidth(text string, size float32) float32 {
	if text == "" {
		return 0
	}
	return ui.ShapeText(text, style.Of(style.Font(uiFont), style.FontSize(size)), 0).Width
}

// iconButton 无边框，悬停显示柔和圆底，按下时轻微缩小。
func iconButton(icon *ui.SVG, size float32, color style.Color, label string) ui.Element {
	b := roundButton(size, color, label)
	b.Children(func() { ui.Icon(icon).Style(style.Width(size), style.Height(size)) })
	return b
}

// playButton 的图标在播放和暂停间切换。
func playButton(playing bool, size float32, color style.Color) ui.Element {
	b := roundButton(size, color, T("Play/Pause"))
	b.Children(func() { playPause(playing, size) })
	return b
}

// playPause 用缩放与淡入淡出过渡播放与暂停图标。
func playPause(playing bool, size float32) {
	playPauseReactive(func() bool { return playing }, size)
}

func playPauseReactive(playing func() bool, size float32) {
	anim := ui.AnimateTo(func() float32 {
		if playing() {
			return 1
		}
		return 0
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	ui.Box().Style(style.Width(size), style.Height(size)).Children(func() {
		ui.Icon(iconPlay).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0),
			style.Width(size), style.Height(size),
			style.Opacity(func() float32 { return max(0, min(1, 1-anim.Get())) }),
			style.Scale(func() float32 { return 0.4 + 0.6*max(0, 1-anim.Get()) }),
		)
		ui.Icon(iconPause).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0),
			style.Width(size), style.Height(size),
			style.Opacity(func() float32 { return max(0, min(1, anim.Get())) }),
			style.Scale(func() float32 { return 0.4 + 0.6*max(0, anim.Get()) }),
		)
	})
}

func roundButton(size float32, color style.Color, label string) ui.Element {
	return ui.ButtonBase().Label(label).Style(
		style.Width(size+16), style.Height(size+16),
		style.Align(style.Center), style.Justify(style.Center),
		style.Radius(999), style.TextColor(color),
		style.Background(style.Transparent),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true}),
		style.Hover(style.Background(style.RGBA(128, 128, 128, 0.14))),
		style.Pressed(style.Scale(0.88)),
	)
}

func pillButton(icon *ui.SVG, label string, bg, fg style.Color, font ...func() float32) ui.Element {
	hoverFill := bg.Mix(style.RGB(255, 255, 255), 0.12)
	b := ui.ButtonBase().Style(
		style.Height(uiControlHeight), style.Padding(0, 16), style.Gap(8),
		style.Radius(uiControlRadius), style.Align(style.Center),
		style.TextColor(fg), style.Background(bg),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true}),
		style.Hover(style.Background(hoverFill)),
		style.Pressed(style.Scale(0.96)),
	)
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Width(14), style.Height(14))
		}
		fontSize := style.FontSize(14)
		if len(font) > 0 {
			fontSize = style.FontSize(font[0])
		}
		ui.Text(label).Style(fontSize, style.FontWeight(600), style.SingleLine(true))
	})
	return b
}

// cover 加载时保留同尺寸占位。
func (a *app) cover(url string, px int, size, radius float32) ui.Element {
	p := a.pal
	sizedURL := sized(url, px)
	bmp := bitmap(a.art.get(sizedURL, false))
	box := ui.Box().Style(
		style.Width(size), style.Height(size), style.Radius(radius),
		style.Align(style.Center), style.Justify(style.Center),
		style.Dynamic(func() style.Attr {
			if bmp != nil {
				return style.Attr{}
			}
			return style.Background(p.hover)
		}),
	)
	box.Children(func() {
		if bmp == nil {
			ui.Icon(iconNote).Style(style.Width(size*0.3), style.Height(size*0.3), style.TextColor(p.faint))
		} else {
			artImage(bmp, radius, 1)
		}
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

// artImage 按圆角半径和淡入进度铺满父元素。
func artImage(bmp *ui.Bitmap, radius, in float32) {
	if bmp == nil || in <= 0 {
		return
	}
	attrs := []style.Attr{
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Radius(radius),
	}
	if in < 1 {
		attrs = append(attrs, style.Opacity(in))
	}
	ui.Image(bmp).Fit(ui.Cover).Style(attrs...)
}

func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	sec := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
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
	var sum float32
	for i := from; i < to; i++ {
		sum += st.h[i]
	}
	return sum / float32(to-from)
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

// segmented 使用等宽分段与滑动胶囊表示选择，并在改选时回调 onChange。
func segmented(selected int, onChange func(int), labels ...string) {
	c := ui.Current()
	dark := ui.Untrack(func() bool { return c.Theme().Dark })
	const height, inset, radius = 24, 2, 6
	width := float32(0)
	for _, l := range labels {
		w := measureTextWidth(l, 13)
		width = max(width, w+26)
	}
	pal := paletteFor(&ui.Theme{Dark: dark})
	track, capsule, divider := pal.surface, pal.raised, pal.controlBorder.Alpha(0.5)
	selSig := ui.NewSignal(selected)
	ready := false
	ui.Watch(selSig.Get, func(next, prev int) {
		if !ready {
			ready = true
			return
		}
		if next != prev && onChange != nil {
			onChange(next)
		}
	})
	parts := ui.SegmentedBase(selSig)
	at := ui.AnimateTo(func() float32 { return float32(selSig.Get()) }, ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}})
	n := len(labels)
	ui.Effect(func() {
		at.Get()
		parts.Group.Repaint()
	})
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
			seg := parts.Segment().Style(
				style.Width(width), style.Height(height-2*inset),
				style.Align(style.Center), style.Justify(style.Center),
				style.Radius(radius-1),
				style.Pressed(style.Background(divider)),
			)
			seg.Children(func() {
				ui.Text(l).Style(style.FontSize(13), style.TextColor(style.Palette.Text), style.SingleLine(true))
			})
			_ = idx
		}
	})
}

// paged 保存分页加载状态。
type paged struct {
	loaded      bool // 首页是否已加载
	loading     bool
	more        bool   // 已加载页面之后是否还有下一页
	err         string // 上一页失败原因
	notifiedErr string // 已处理的离屏错误，随分页缓存一同释放，避免重复 Toast。
}

// pageFoot 在列表底部距视口一屏内时请求下一页，失败时提供重试；可选文案用于空集合的固定页脚。
func (a *app) pageFoot(pg *paged, next func(), empty ...string) {
	c := ui.Current()
	foot := ui.Row().Key("foot").Style(style.Height(56), style.Gap(12), style.Align(style.Center), style.Justify(style.Center))
	foot.Children(func() {
		switch {
		case pg.loading:
			ui.Text(T("Loading…")).Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
		case pg.err != "":
			ui.Text(pg.err).Style(style.FontSize(uiCaptionSize), style.TextColor(a.pal.accent), style.MaxLines(2), style.Shrink(1), style.MinWidth(0))
			ui.Button(T("Retry")).Key("retry").OnClick(func() {
				next()
			})
		case len(empty) > 0 && empty[0] != "":
			a.footMessage(empty[0])
		}
	})
	pScroll := ensureScroll(&a.pageScroll)
	tScroll := ensureScroll(&a.trackListScroll)
	type footKey struct {
		rev uint64
		py  float32
		pm  float32
		ty  float32
		tm  float32
		fw  float32
		wh  float32
	}
	checkMore := func() {
		h := c.Size().Peek().Height
		if b := foot.Bounds(); pg.more && !pg.loading && pg.err == "" && b.W > 0 && b.Y < 2*h {
			next()
		}
	}
	ui.Watch(func() footKey {
		return footKey{
			rev: a.watchModel(),
			py:  pScroll.Y(),
			pm:  pScroll.MaxY(),
			ty:  tScroll.Y(),
			tm:  tScroll.MaxY(),
			fw:  foot.Size().Get().Width,
			wh:  c.Size().Get().Height,
		}
	}, func(_, _ footKey) {
		checkMore()
	})
	// 首帧布局完成后若底部已在视口附近，主动触发一次检查。
	cancel := c.After(0, checkMore)
	ui.OnCleanup(cancel)
}

const (
	toastTypeInfo  = "info"
	toastTypeError = "error"
)

func (a *app) showToast(msg string, isErr bool) {
	a.toast = msg
	a.toastErr = isErr
	a.modelChanged()
}

func (a *app) showSettingsToast(msg string, isErr bool) {
	a.settingsToast = msg
	a.settingsToastErr = isErr
	a.modelChanged()
}

// toastBreakAll 仅在文本没有可换行空白或含超长 unbroken 词时允许逐字断开，
// 让中英文句子按词换行，同时保证长 URL/长串仍留在安全区内。
func toastBreakAll(s string) bool {
	if !strings.ContainsAny(s, " \t\r\n") {
		return true
	}
	for _, field := range strings.Fields(s) {
		if utf8.RuneCountInString(field) > 24 {
			return true
		}
	}
	return false
}

// appToastViewport 按 Lite-Music 主题渲染视口内提示；面板不透明、无动画，
// 文本随系统缩放并限制在窗口安全区内，长内容只在窗口内滚动。
func appToastViewport(pFn func() palette, leftFn, rightFn, bottomFn func() float32, maxWidth float32, onHeight func(float32)) {
	c := ui.Current()
	limit := func() float32 {
		return max(0, min(maxWidth, c.Size().Get().Width-leftFn()-rightFn()-32))
	}
	pal := func() palette {
		c.Theme()
		_ = c.Preferences().HighContrast
		return pFn()
	}
	ui.ToastViewportBase(func(viewport ui.Element) {
		if onHeight != nil {
			var el ui.Element
			last := float32(-1)
			viewport = viewport.Ref(&el)
			ui.Effect(func() {
				if !el.Valid() {
					return
				}
				h := el.Size().Get().Height
				if math.Abs(float64(h-last)) < 0.5 {
					return
				}
				last = h
				c.Post(func() { onHeight(h) })
			})
		}
		viewport.Style(
			style.Position(style.Absolute),
			style.Left(func() style.Length { return style.Px(leftFn()) }),
			style.Right(func() style.Length { return style.Px(rightFn()) }),
			style.Bottom(func() style.Length { return style.Px(bottomFn()) }),
			style.Align(style.Center),
			style.Gap(8),
			style.MaxHeight(func() float32 { return max(0, c.Size().Get().Height-bottomFn()-8) }),
			style.Overflow(style.Scroll),
		).FollowEnd().KeepScrollbars(true).ScrollbarAxes(false, true)
	}, func(toast ui.ToastParts) {
		isErr := toast.Type == toastTypeError
		toast.Root.Style(
			style.Direction(style.Horizontal),
			style.Align(style.Start),
			style.Gap(8),
			style.Padding(12, 14),
			style.Radius(uiPanelRadius),
			style.MaxWidth(func() style.Length { return style.Px(limit()) }),
			style.Dynamic(func() style.Attr {
				p := pal()
				fill, border := p.raised, p.controlBorder
				if isErr {
					if p.dark {
						fill = fill.MixOklab(p.accent, 0.08)
					} else {
						fill = fill.MixOklab(p.accent, 0.05)
					}
					border = p.accent
				}
				return style.Of(
					style.Background(fill),
					style.BorderWidth(1), style.BorderColor(border),
					style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -4, Color: p.cardShade}),
					style.TextColor(p.text),
				)
			}),
		)
		if isErr {
			ui.Box().Style(
				style.Width(6), style.Height(6), style.Radius(3), style.NoShrink(true),
				style.MarginTop(func() float32 { return max(0, 12.5*textScaleNow(c)*1.4/2-3) }),
				style.Background(func() style.Color { return pal().accent }),
			)
		}
		ui.Text(toast.Title).Style(
			style.FontSize(func() float32 { return 12.5 * textScaleNow(c) }),
			style.FontWeight(500), style.LineHeight(1.4),
			style.TextColor(func() style.Color { return pal().text }),
			style.Shrink(1), style.MinWidth(0), style.BreakAll(toastBreakAll(toast.Title)),
		)
		if toast.Action != "" {
			b := toast.ActionButton()
			b.FocusRingOffset(2)
			initialPal := ui.Untrack(pal)
			b.FocusRingColor(initialPal.focus)
			ui.Watch(func() style.Color { return pal().focus }, func(col, _ style.Color) {
				b.FocusRingColor(col)
			})
			b.Style(
				style.Height(style.Auto), style.Padding(2, 8), style.Radius(6),
				style.NoShrink(true),
				style.MaxWidth(func() style.Length { return style.Px(limit() * 0.4) }),
				style.Dynamic(func() style.Attr {
					p := pal()
					return style.Of(
						style.Background(style.Transparent),
						style.TextColor(p.accent),
						style.Hover(style.Background(p.hover)),
						style.Pressed(style.Background(p.press)),
					)
				}),
			)
			b.Children(func() {
				ui.Text(toast.Action).Style(
					style.FontSize(func() float32 { return 12.5 * textScaleNow(c) }),
					style.FontWeight(600), style.LineHeight(1.4),
					style.TextAlign(style.Center), style.BreakAll(toastBreakAll(toast.Action)),
				)
			})
		}
	})
}
