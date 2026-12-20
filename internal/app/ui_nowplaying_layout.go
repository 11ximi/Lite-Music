package app

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const npMaxWidth = 1280

const (
	npTabHeight      = 36
	npPaneMinHeight  = 140
	npSingleCover    = 72
	npBottomPad      = 16
	npTopGap         = 8
	npInfoCoverGap   = 12
	npInfoControlGap = 16
	npPaneTipSpace   = 48
)

// npLayout holds the widths and text-scaled vertical slots shared by the
// playback page, its tabs and its panes. Breakpoints use the available width
// inside the page margins so narrow windows stack instead of squeezing text.
type npLayout struct {
	scale    float32
	w, h     float32
	padX     float32
	contentW float32
	x        float32
	topH     float32
	bodyTop  float32
	bodyH    float32

	tabFont float32
	tabH    float32

	split bool
	leftW float32
	gap   float32

	cover     float32
	titleFont float32
	metaFont  float32
	clockFont float32
	clockLine float32
	clockW    float32
	titleRowH float32
	metaRowH  float32
	clockH    float32

	infoH     float32
	controlsH float32
	coverGap  float32
	infoGap   float32

	single   bool
	infoRowH float32

	hideSingleCover bool
	singleUpperH    float32
	singleUpperMax  float32

	wallHeaderH float32
	bottomBarH  float32
}

func npLayoutFor(c *ui.Context, w, h float32) npLayout {
	scale := textScaleNow(c)
	if scale <= 0 {
		scale = 1
	}
	padX := float32(16)
	if w >= 1000 {
		padX = 24
	}
	contentW := max(0, min(w-2*padX, npMaxWidth))
	x := max(padX, (w-contentW)/2)
	topH := max(float32(42), topBarOf(c))
	bodyTop := topH + npTopGap
	bodyH := max(0, h-bodyTop-npBottomPad)

	clockLine := float32(math.Ceil(float64(15 * scale)))
	l := npLayout{
		scale:     scale,
		w:         w,
		h:         h,
		padX:      padX,
		contentW:  contentW,
		x:         x,
		topH:      topH,
		bodyTop:   bodyTop,
		bodyH:     bodyH,
		tabFont:   13 * scale,
		tabH:      npTabHeight,
		titleFont: 22,
		metaFont:  15,
		clockFont: 12 * scale,
		clockLine: clockLine,
		clockW:    playerClockWidth * scale,
		titleRowH: float32(math.Ceil(float64(28 * scale))),
		metaRowH:  float32(math.Ceil(float64(22 * scale))),
		clockH:    clockLine + 12,
	}
	l.titleRowH = max(l.titleRowH, 32)
	l.infoH = l.titleRowH + 6 + l.metaRowH
	// progress hit, clock row, transport row and volume row.
	l.controlsH = 28 + 2 + clockLine + 8 + 44 + 4 + 28
	l.split = contentW >= 640
	if scale >= 1.5 && contentW < 1000 {
		// 放大后的中等窗口无法同时容纳左侧播放器和可读的右侧歌词/队列，
		// 直接使用单列，而不是把两栏压到不可读。
		l.split = false
	}
	l.leftW = clamp32(contentW*0.34, 240, 360)
	l.gap = 32
	if contentW >= 1000 {
		l.gap = 40
	}
	coverGap, infoGap := float32(npInfoCoverGap), float32(npInfoControlGap)
	if l.split {
		nonCover := coverGap + l.infoH + infoGap + l.controlsH
		room := bodyH - nonCover
		cover := min(l.leftW, 320, room)
		if cover < 96 {
			cover = min(96, l.leftW)
		}
		l.cover = max(0, cover)
	} else {
		l.single = true
		l.cover = npSingleCover
	}
	l.coverGap, l.infoGap = coverGap, infoGap

	// Single-column fallback: keep the information row, controls and tabs in
	// natural order and only scroll the upper control stack when height is short.
	l.hideSingleCover = bodyH < 260
	l.infoRowH = l.infoH
	if !l.hideSingleCover {
		l.infoRowH = max(l.cover, l.infoH)
	}
	upperNatural := l.infoRowH + l.infoGap + l.controlsH
	// 单列窄窗里歌词比控制区更需要完整的一屏；上方信息与控制保持独立滚动。
	// 上方视口至少先完整露出信息行，剩余高度给歌词面板。
	upperMin := min(l.infoRowH, upperNatural)
	maxPane := max(float32(npPaneMinHeight), bodyH-l.tabH-upperMin)
	paneWanted := clamp32(140+76*(scale-1), npPaneMinHeight, maxPane)
	l.singleUpperMax = max(0, bodyH-l.tabH-paneWanted)
	l.singleUpperH = min(upperNatural, l.singleUpperMax)

	// Stage and wall bottom bars: scrubber plus one row of info, transport and clock.
	bottomTitle := float32(math.Ceil(float64(17 * scale)))
	bottomMeta := float32(math.Ceil(float64(15 * scale)))
	l.bottomBarH = 28 + 8 + max(float32(36), bottomTitle+1+bottomMeta)
	l.wallHeaderH = max(96, l.titleRowH+6+l.metaRowH+8+float32(math.Ceil(float64(16*scale*1.4)))+float32(math.Ceil(float64(13*scale*1.3))))
	// 很矮的窗口保留底部当前曲目栏与可操作的封面网格；放不下完整头部和一行封面时收起头部。
	if bodyH-l.tabH-1-l.bottomBarH-l.wallHeaderH < wallTile {
		l.wallHeaderH = 0
	}
	return l
}

func clamp32(v, lo, hi float32) float32 {
	if hi < lo {
		hi = lo
	}
	return min(max(v, lo), hi)
}

func clamp01(v float32) float32 { return min(1, max(0, v)) }

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

// npActionButton is a static themed action button for playback panes.
func (a *app) npActionButton(icon *ui.SVG, label string, primary bool, size float32) ui.Element {
	p := a.pal
	bg, fg := p.hover, p.text
	hover := p.press
	if primary {
		bg, fg = p.accent, p.onAccent
		hover = p.accent.Mix(p.text, 0.12)
	}
	b := ui.ButtonBase().Label(label).Style(
		style.Height(36), style.MinHeight(32), style.Padding(0, 14), style.Gap(6),
		style.Radius(uiControlRadius), style.Align(style.Center), style.Justify(style.Center),
		style.NoShrink(true), style.Background(bg), style.TextColor(fg),
		style.Hover(style.Background(hover)), style.Pressed(style.Background(hover)),
	)
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Width(14), style.Height(14), style.NoShrink(true))
		}
		ui.Text(label).Style(style.FontSize(libraryTextSize(size)), style.FontWeight(600), style.SingleLine(true))
	})
	return b
}

// nowPlayingToastBottom keeps playback toasts clear of the visible bottom
// controls: the split-pane transport and the stage/wall bottom bar.
func nowPlayingToastBottom(c *ui.Context, a *app) float32 {
	a.watchModel()
	l := npLayoutFor(c, c.Size().Get().Width, c.Size().Get().Height)
	if a.npPane == paneStage || a.npPane == paneWall {
		return npBottomPad + l.bottomBarH + 8
	}
	if l.split {
		// The left column centers its stack; measure where the transport
		// controls start instead of assuming they sit at the window bottom.
		stack := l.cover + l.coverGap + l.infoH + l.infoGap + l.controlsH
		top := l.bodyTop + (l.bodyH-stack)/2
		controlsTop := top + l.cover + l.coverGap + l.infoH + l.infoGap
		return l.h - (controlsTop - 8)
	}
	return 28
}
