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
	contentBackgroundLight = "#fbfaf8"
	contentBackgroundDark  = "#232220"
	// 原生窗口启动与材质回退也使用同一内容底色，避免首帧显示旧主题。
	materialBackground = "light-dark(" + contentBackgroundLight + ", " + contentBackgroundDark + ")"

	pagePad          = 24
	pageGap          = 8
	uiTitleSize      = 15
	uiSectionSize    = 13
	uiBodySize       = 13
	uiCaptionSize    = 12
	uiControlHeight  = 28
	uiControlRadius  = 8
	uiPanelRadius    = 14
	pagePaperRadius  = 14
	uiGroupGap       = 16
	shellInset       = 8
	shellGap         = 8
	shellBorder      = 1
	listToolsHeight  = 32
	playerClockWidth = 52
)

type palette struct {
	dark          bool
	opaque        bool        // 经典主题要求忽略窗口透明材质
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

// paper 返回不透明的内容纸面色，供窗口内的播放页、舞台、设置与主题
// 不透明表面使用；主窗口内容区使用 contentPaper。
func (p palette) paper() style.Color {
	paper := p.bg
	paper.A = 255
	return paper
}

// contentPaper 是主窗口内容区的纸面色：玻璃材质下带主题染色与轻微透度
// （p.bg 已由材质调色板写入），其余材质保持完全不透明。
func (p palette) contentPaper() style.Color { return p.bg }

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

// shellActive / shellHover / shellField 让玻璃外壳上的选中、悬停和输入框
// 保持半透明，不再用实色卡片把侧栏玻璃盖死。
func (p palette) shellActive() style.Color {
	if p.dark {
		return p.text.Alpha(0.13)
	}
	return p.raised.Alpha(0.78)
}

func (p palette) shellHover() style.Color {
	if p.dark {
		return p.text.Alpha(0.075)
	}
	return p.raised.Alpha(0.42)
}

func (p palette) shellField() style.Color {
	if p.dark {
		return p.text.Alpha(0.07)
	}
	return p.raised.Alpha(0.55)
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
// MyGo 的 Palette.Background 是不透明 UI 底，这里固定用纸面实色，
// 透明度只从外壳和显式玻璃面板进入。
func applyTheme(t *ui.Theme, p palette) {
	t.Background, t.Surface = p.paper(), p.surface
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
			bg:            style.Hex("#1f2122"),
			sidebar:       style.Hex("#172f33"),
			raised:        style.Hex("#2b2d2e"),
			surface:       style.Hex("#252829"),
			text:          style.Hex("#f1f2f1"),
			muted:         style.Hex("#a9b2b0"),
			faint:         style.Hex("#a9b2b0"),
			hairline:      style.Hex("#394143"),
			controlBorder: style.Hex("#8d9897"),
			hover:         style.Hex("#2e3435"),
			press:         style.Hex("#384042"),
			selected:      style.Hex("#313b3d"),
			accent:        style.Hex("#f09a91"),
			onAccent:      style.Hex("#2d1c1a"),
			focus:         style.Hex("#f2b0a6"),
			danger:        style.Hex("#f09a91"),
			warning:       style.Hex("#e7c27c"),
			success:       style.Hex("#91c5a5"),
			cardShade:     style.RGBA(0, 0, 0, 0.42),
		}
	}
	return palette{
		bg:            style.Hex("#fbfaf8"),
		sidebar:       style.Hex("#dfe8e7"),
		raised:        style.Hex("#ffffff"),
		surface:       style.Hex("#f2f4f3"),
		text:          style.Hex("#1b1e1e"),
		muted:         style.Hex("#515b59"),
		faint:         style.Hex("#515b59"),
		hairline:      style.Hex("#dfe3e2"),
		controlBorder: style.Hex("#7e8b89"),
		hover:         style.Hex("#e7ebea"),
		press:         style.Hex("#dfe5e4"),
		selected:      style.Hex("#e2e8e7"),
		accent:        style.Hex("#9f352f"),
		onAccent:      style.Hex("#ffffff"),
		focus:         style.Hex("#9f352f"),
		danger:        style.Hex("#9f352f"),
		warning:       style.Hex("#79530c"),
		success:       style.Hex("#28613f"),
		cardShade:     style.RGBA(20, 32, 34, 0.14),
	}
}

// uiPalette 按当前作用域主题与用户外观设置解析 palette，供选项弹窗等
// 脱离主窗口调色板参数的位置读取。
func (a *app) uiPalette(c *ui.Context) palette {
	a.watchModel()
	_, p := a.computeThemeOf(c, c.Theme(), false)
	return p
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
		style.MaxHeight(popoverFont(c, 400)),
		style.Overflow(style.Scroll),
	}
}

// popoverRowAttrs keeps every custom popover row at the same metrics and
// state colors; the state bundle follows the current palette.
func popoverRowAttrs(a *app, c *ui.Context) []style.Attr {
	return []style.Attr{
		style.MinHeight(popoverFont(c, 28)),
		style.Padding(0, 8), style.Gap(8), style.Radius(8), style.Align(style.Center),
		ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true}),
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
		style.FontSize(popoverFont(c, 10.5)), style.FontWeight(600),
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
		style.MinHeight(28*textScaleNow(c)), style.Padding(0, 8), style.Radius(8),
	)
	m.SeparatorStyle(style.Margin(4, 8), style.Background(p.hairline))
}

func popoverColors(dark bool) popover {
	return popoverColorsFrom(paletteFor(&ui.Theme{Dark: dark}))
}

func popoverColorsFrom(p palette) popover {
	knob := p.text
	if !p.dark {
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
		return 80
	}
	return 96
}

func measureTextWidth(text string, size float32) float32 {
	return measureTextWidthWithFont(uiFont, text, size)
}

func measureTextWidthWithFont(font, text string, size float32) float32 {
	if text == "" {
		return 0
	}
	if font == "" {
		font = uiFont
	}
	return ui.ShapeText(text, style.Of(style.Font(font), style.FontSize(size)), 0).Width
}

// measureTextWidthFor 按当前作用域主题字体测量设置控件文字，使自定义界面字体
// 参与宽度预算，避免绘制字体比测量字体更宽时挤压或截断。
func measureTextWidthFor(c *ui.Context, text string, size float32) float32 {
	font := uiFont
	if c != nil {
		font = ui.Untrack(func() string {
			if t := c.Theme(); t != nil {
				return t.Font
			}
			return ""
		})
	}
	return measureTextWidthWithFont(font, text, size)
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

// actionIconButton is the compact square icon action shared by main-window
// headers and toolbars, matching the settings page icon buttons.
func actionSquareButton(color style.Color, label string) ui.Element {
	return ui.ButtonBase().Label(label).Style(
		style.Width(28), style.Height(28), style.NoShrink(true),
		style.Align(style.Center), style.Justify(style.Center),
		style.Radius(uiControlRadius), style.TextColor(color),
		style.Background(style.Transparent),
		ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true, Pose: true}),
		style.Hover(style.Background(style.Palette.SurfaceHover)),
		style.Pressed(style.Scale(0.97)),
	)
}

func actionIconButton(icon *ui.SVG, color style.Color, label string) ui.Element {
	b := actionSquareButton(color, label)
	b.Children(func() { ui.Icon(icon).Style(style.Width(15), style.Height(15)) })
	return b
}

// pillButton follows the settings page action face: 28 DIP high, 8 DIP
// radius, 12.5 DIP/500 label, 14 DIP icon, eased hover and 0.97 press.
func pillButton(icon *ui.SVG, label string, bg, fg style.Color, font ...func() float32) ui.Element {
	hoverFill := bg.Mix(style.RGB(255, 255, 255), 0.12)
	pressFill := bg.Mix(style.RGB(0, 0, 0), 0.12)
	b := ui.ButtonBase().Style(
		style.MinHeight(uiControlHeight), style.Height(style.Auto), style.Padding(4, 10), style.Gap(6),
		style.Radius(uiControlRadius), style.Align(style.Center), style.NoShrink(true),
		style.TextColor(fg), style.Background(bg),
		ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true, Pose: true}),
		style.Hover(style.Background(hoverFill)),
		style.Pressed(style.Background(pressFill), style.Scale(0.97)),
	)
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Width(14), style.Height(14))
		}
		fontSize := style.FontSize(libraryTextSize(12.5))
		if len(font) > 0 {
			fontSize = style.FontSize(font[0])
		}
		ui.Text(label).Style(fontSize, style.FontWeight(500), style.SingleLine(true))
	})
	return b
}

// cover 加载时保留同尺寸占位；封面异步到达后随模型更新原地替换占位。
func (a *app) cover(url string, px int, size, radius float32) ui.Element {
	p := a.pal
	sizedURL := sized(url, px)
	box := ui.Box().Style(
		style.Width(size), style.Height(size), style.Radius(radius),
		style.Align(style.Center), style.Justify(style.Center),
		style.Dynamic(func() style.Attr {
			a.watchModel()
			if bitmap(a.art.get(sizedURL, false)) != nil {
				return style.Attr{}
			}
			return style.Background(p.hover)
		}),
	)
	box.Children(func() {
		ui.DynamicOn(func() *ui.Bitmap {
			a.watchModel()
			return bitmap(a.art.get(sizedURL, false))
		}, func(bmp *ui.Bitmap) {
			if bmp == nil {
				ui.Icon(iconNote).Style(style.Width(size*0.3), style.Height(size*0.3), style.TextColor(p.faint))
			} else {
				artImage(bmp, radius, 1)
			}
		})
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

// segmented 使用 MyGo 官方分段控件保持与设置页一致的密度与主题反馈，并在改选时回调。
func segmented(selected int, onChange func(int), labels ...string) {
	sig := ui.NewSignal(selected)
	seg := ui.Segmented(sig, labels...)
	seg.Style(style.FontSize(libraryTextSize(13)))
	seg.OnChange(func() {
		next := sig.Peek()
		if next != selected && next >= 0 && next < len(labels) && onChange != nil {
			onChange(next)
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
