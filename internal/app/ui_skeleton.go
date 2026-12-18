package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 骨架按最终内容尺寸占位，加载完成后替换而不移动布局；同一视图的浅色微光同步扫过所有块。

type shimmer struct {
	base, sheen style.Color
	span        float32 // 微光带扫过的宽度：窗口宽度
	still       bool    // 减少动态效果：不绘制微光带
}

const (
	shimmerPeriod = 1600 * time.Millisecond
	shimmerSweep  = 1100 * time.Millisecond // 周期内的微光带位置；之后静止
	shimmerBand   = 260                     // 逻辑像素
)

func (a *app) pageShimmer() shimmer {
	s := shimmer{base: style.RGBA(0, 0, 0, 0.06), sheen: style.RGBA(0, 0, 0, 0.022)}
	if a.pal.dark {
		s.base, s.sheen = white.Alpha(0.07), white.Alpha(0.13)
	}
	return s.in()
}

func npShimmer() shimmer {
	return shimmer{base: white.Alpha(0.1), sheen: white.Alpha(0.2)}.in()
}

func (s shimmer) in() shimmer {
	c := ui.Current()
	s.span = c.Size().Peek().Width
	s.still = ui.Untrack(func() bool { return c.Preferences().ReduceMotion })
	return s
}

// paint 按圆角绘制骨架块。
func (s shimmer) paint(p *ui.Painter, r ui.Rect, radius float32) {
	if s.still || r.W <= 0 {
		p.Fill(r, s.base, radius)
		return
	}
	at := time.Duration(p.Now().UnixNano() % int64(shimmerPeriod))
	if at >= shimmerSweep {
		p.Fill(r, s.base, radius)
		p.RepaintAfter(shimmerPeriod - at)
		return
	}
	p.AnimationFrameRate(60)
	t := float32(at) / float32(shimmerSweep)
	x := -shimmerBand/2 + t*(s.span+shimmerBand)
	if x+shimmerBand/2 < r.X || x-shimmerBand/2 > r.X+r.W {
		p.Fill(r, s.base, radius)
		return
	}
	// 微光带可以部分位于块外。
	along := func(x float32) float32 { return (x - r.X) / r.W }
	p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: s.base, At: along(x - shimmerBand/2)},
		{Color: s.sheen, At: along(x)},
		{Color: s.base, At: along(x + shimmerBand/2)},
	}}, radius)
}

func (s shimmer) bone(radius float32) ui.Element {
	return ui.Box().Style(style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) { s.paint(p, r, radius) })
}

// text 骨架沿用文本行高和宽度，仅字形高度区域着色。
func (s shimmer) text(size, lineHeight float32) ui.Element {
	return ui.Box().Style(style.NoShrink(true), style.Height(size*lineHeight)).Draw(func(p *ui.Painter, r ui.Rect) {
		h := size * 0.78
		s.paint(p, ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: r.W, H: h}, h*0.32)
	})
}

// boneWidths 以百分比变化模拟不同行长。
var boneWidths = [...]float32{62, 44, 78, 53, 70, 38, 66, 49, 82, 57, 41, 73}

func boneWidth(i int) float32 { return boneWidths[i%len(boneWidths)] }

// homeSkeleton 支持普通卡片首页及推荐卡片开头的自定义首页。
func (a *app) homeSkeleton(s shimmer, feature bool) {
	ui.Column().Key("home-skeleton").Style(style.Padding(0, 12, 0, 12)).Children(func() {
		if !feature {
			ui.DynamicOn(func() int { return a.columns(168) * 2 }, func(cols int) {
				a.playlistCardsSkeleton(s, cols, 168, false)
			})
			return
		}
		s.bone(dailyRadius).Style(style.Height(dailyHeight))
		ui.Box().Style(style.Margin(34, 0, 14, 0)).Children(func() { s.text(19, 1.3).Style(style.Width(120)) })
		ui.DynamicOn(func() int { return a.columns(156) }, func(cols int) {
			a.playlistCardsSkeleton(s, cols, 156, false)
		})
	})
}

// playlistCardsSkeleton 按最小列宽绘制 n 张歌单骨架，freq 控制更新频率行。
func (a *app) playlistCardsSkeleton(s shimmer, n int, min float32, freq bool) {
	ui.Box().Style(style.Columns(func() style.TrackList { return style.Repeat(a.columns(min), style.Fr(1)) }), style.GapX(20), style.GapY(28)).Children(func() {
		for i := range n {
			ui.Column().Key(i).Style(style.Gap(10), style.Align(style.Stretch)).Children(func() {
				s.bone(10).Style(style.AspectRatio(1))
				ui.Column().Style(style.Gap(0)).Children(func() {
					s.text(13, 1.35).Style(style.Width(style.Percent(92)))
					s.text(13, 1.35).Style(style.Width(style.Percent(boneWidth(i))))
				})
				if freq {
					s.text(12, 1.3).Style(style.Width(style.Percent(40)), style.Margin(-6, 0, 0, 0))
				}
			})
		}
	})
}

// trackSkeleton 显示可带骨架页头的歌曲行占位。
func (a *app) trackSkeleton(s shimmer, covers bool, header func()) {
	c := ui.Current()
	top, bottom := a.insets()
	a.underTop, a.underBottom = false, true
	type layoutKey struct {
		rows int
		wide bool
	}
	ui.Column().Key("skeleton").Style(style.Grow(1), style.Padding(func() style.Edges {
		return style.Pad(top+pageGap, pagePadding(c)-12, bottom+32, pagePadding(c)-12)
	})).Children(func() {
		a.startMark()
		ui.Box().Style(style.Padding(0, 12)).Children(header)
		ui.DynamicOn(func() layoutKey {
			sz := c.Size().Get()
			return layoutKey{rows: max(8, int(sz.Height/54)), wide: mainContentWidth(c) > 820}
		}, func(k layoutKey) {
			for i := range k.rows {
				ui.Row().Key(i).Style(style.Height(54), style.NoShrink(true), style.Padding(0, 12, 0, 12), style.Gap(14), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Width(26), style.Align(style.Center), style.Justify(style.Center)).Children(func() { s.text(13, 1.3).Style(style.Width(12)) })
					if covers {
						s.bone(6).Style(style.Width(38), style.Height(38))
					}
					ui.Column().Style(style.Grow(3), style.Basis(0), style.MinWidth(0), style.Gap(3)).Children(func() {
						s.text(14, 1.3).Style(style.Width(style.Percent(boneWidth(i) * 0.8)))
						s.text(12.5, 1.3).Style(style.Width(style.Percent(boneWidth(i+5) * 0.55)))
					})
					if k.wide {
						ui.Box().Style(style.Grow(2), style.Basis(0), style.MinWidth(0)).Children(func() {
							s.text(12.5, 1.3).Style(style.Width(style.Percent(boneWidth(i+3) * 0.8)))
						})
					}
					ui.Box().Style(style.Width(32), style.Height(32))
					ui.Row().Style(style.Width(52), style.NoShrink(true), style.Justify(style.End)).Children(func() { s.text(12.5, 1.3).Style(style.Width(30)) })
				})
			}
		})
	})
}

func (a *app) playlistHeaderSkeleton(s shimmer) {
	c := ui.Current()
	size := func() style.Length { return style.Px(detailCoverSize(c)) }
	ui.Row().Style(style.Gap(uiGroupGap), style.Align(style.End), style.Padding(0, 0, 24, 0)).Children(func() {
		s.bone(uiPanelRadius).Style(style.Width(size), style.Height(size), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			s.text(12, 1.3).Style(style.Width(36))
			s.text(uiTitleSize, 1.28).Style(style.Width(style.Percent(48)))
			s.text(13, 1.3).Style(style.Width(180))
			ui.Column().Style(style.Margin(2, 0, 0, 0)).Children(func() {
				s.text(12.5, 1.45).Style(style.Width(style.Percent(78)))
				s.text(12.5, 1.45).Style(style.Width(style.Percent(52)))
			})
			ui.Row().Style(style.Gap(10), style.Margin(10, 0, 0, 0)).Children(func() {
				s.bone(uiControlRadius).Style(style.Width(92), style.Height(uiControlHeight))
				s.bone(uiControlRadius).Style(style.Width(120), style.Height(uiControlHeight))
			})
		})
	})
}

func commentSkeleton(s shimmer, n int) {
	for i := range n {
		ui.Row().Key(i).Style(style.Padding(12), style.Gap(12), style.Align(style.Start)).Children(func() {
			s.bone(17).Style(style.Width(34), style.Height(34))
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				s.text(13, 1.3).Style(style.Width(60 + boneWidth(i)))
				ui.Column().Children(func() {
					s.text(15, 1.55).Style(style.Width(style.Percent(94)))
					if i%3 != 2 {
						s.text(15, 1.55).Style(style.Width(style.Percent(boneWidth(i + 2))))
					}
				})
				s.text(11.5, 1.3).Style(style.Width(96))
			})
		})
	}
}

func lyricsSkeleton(s shimmer) {
	ui.Column().Style(style.Gap(6), style.Padding(0, 8, 0, 0)).Children(func() {
		for i := range 7 {
			ui.Box().Key(i).Style(style.Padding(10, 12)).Children(func() {
				s.text(30, 1.25).Style(style.Width(style.Percent(boneWidth(i+1) * 0.9)))
			})
		}
	})
}

func stageSkeleton(s shimmer, f, w float32) {
	ui.Row().Style(style.Wrap(true), style.Justify(style.Center), style.Align(style.Center), style.Padding(0, w*0.1), style.Gap(f*0.35)).Children(func() {
		for i, n := range []float32{2.2, 1.3, 3.1, 1.8} {
			s.bone(f*0.22).Key(i).Style(style.Width(f*n), style.Height(f*0.85))
		}
	})
}
