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
	p := a.pal
	s := shimmer{base: p.controlBorder.Alpha(0.14), sheen: p.controlBorder.Alpha(0.07)}
	return s.in()
}

func npShimmer() shimmer {
	c := ui.Current()
	p := ui.Untrack(func() palette { return paletteFor(c.Theme()) })
	return shimmer{base: p.controlBorder.Alpha(0.22), sheen: p.controlBorder.Alpha(0.38)}.in()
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

// homeSkeleton 在首屏加载时保留问候、推荐卡结构及与实页一致的默认首页最近播放与歌单列数。
func (a *app) homeSkeleton(s shimmer, feature bool, now time.Time) {
	a.listSurface(func() {
		c := ui.Current()
		top, _ := a.insets()
		a.underTop, a.underBottom = false, false
		type skeletonLayout struct {
			cols int
			side float32
			k    featureGeometry
		}
		ui.DynamicOn(func() skeletonLayout {
			return skeletonLayout{cols: a.columns(168), side: pagePadding(c) - 12, k: homeFeatureGeometry(c)}
		}, func(l skeletonLayout) {
			ui.Column().Key("home-skeleton").Style(
				style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip),
				style.Padding(top+pageGap, l.side, 32, l.side),
			).Children(func() {
				ui.Box().Style(style.Padding(0, 12)).Children(func() { a.homeHello(now) })
				if feature {
					ui.Box().Style(style.Padding(0, 12, cardRowGap, 12)).Children(func() { a.homeFeatureSkeleton(s, l.k) })
					ui.Box().Style(style.Padding(0, 12)).Children(func() {
						s.text(uiSectionSize, 1.375).Style(style.Width(120), style.Margin(20, 0, 12, 0))
					})
					a.homePlaylistCardsSkeleton(s, l.cols, l.cols)
					return
				}
				ui.Box().Style(style.Padding(0, 12)).Children(func() {
					s.text(uiSectionSize, 1.375).Style(style.Width(108), style.Margin(8, 0, 12, 0))
				})
				for i := range 5 {
					a.homeTrackSkeletonRow(s, i)
				}
				ui.Box().Style(style.Padding(0, 12)).Children(func() {
					s.text(uiSectionSize, 1.375).Style(style.Width(82), style.Margin(24, 0, 12, 0))
				})
				a.homePlaylistCardsSkeleton(s, l.cols, l.cols)
			})
			a.locateToolbar(-1, nil)
		})
	})
}

func (a *app) homeFeatureSkeleton(s shimmer, k featureGeometry) {
	buttonSkeleton := func(minWidth float32) {
		s.bone(uiControlRadius).Style(style.Width(minWidth), style.Height(uiControlHeight), style.NoShrink(true))
	}
	pickSkeleton := func() {
		ui.Column().Style(style.Gap(2)).Children(func() {
			for range 3 {
				ui.Row().Style(style.Height(44), style.Gap(10), style.Padding(8, 10), style.Align(style.Center)).Children(func() {
					s.bone(4).Style(style.Width(22), style.Height(22), style.NoShrink(true))
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
						s.text(13, 1.35).Style(style.Width(style.Percent(68)))
						s.text(12, 1.3).Style(style.Width(style.Percent(42)))
					})
				})
			}
		})
	}
	ui.Column().Style(
		style.Width(style.Fill), style.Padding(k.pad), style.Gap(12), style.Align(style.Stretch),
		style.Radius(uiPanelRadius), style.BorderWidth(1), style.BorderColor(a.pal.hairline), style.Background(a.pal.raised),
	).Children(func() {
		ui.Row().Style(style.Gap(16), style.Align(style.Start)).Children(func() {
			s.bone(8).Style(style.Width(k.cover), style.Height(k.cover), style.NoShrink(true))
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(5)).Children(func() {
				s.text(16, 1.35).Style(style.Width(style.Percent(78)))
				s.text(16, 1.35).Style(style.Width(style.Percent(46)))
				s.text(13, 1.4).Style(style.Width(style.Percent(62)))
				if !k.actionsBelow {
					ui.Row().Style(style.Margin(6, 0, 0, 0), style.Gap(8)).Children(func() {
						buttonSkeleton(k.playMinWidth)
						if a.library.signedOut() {
							buttonSkeleton(96)
						}
					})
				}
			})
			if k.picks && !k.picksBelow {
				ui.Box().Style(style.Width(k.picksWidth), style.NoShrink(true)).Children(func() { pickSkeleton() })
			}
		})
		if k.actionsBelow {
			ui.Row().Style(style.Gap(8)).Children(func() {
				buttonSkeleton(k.playMinWidth)
				if a.library.signedOut() {
					buttonSkeleton(96)
				}
			})
		}
		if k.picks && k.picksBelow {
			ui.Box().Style(style.Width(style.Fill)).Children(func() { pickSkeleton() })
		}
	})
}

func (a *app) homeTrackSkeletonRow(s shimmer, i int) {
	a.trackSkeletonRow(s, i, true, pageHome)
}

// trackSkeletonRow 复用真实歌曲行的列宽、文字槽与缩放高度。
func (a *app) trackSkeletonRow(s shimmer, i int, covers bool, page pageKind) {
	c := ui.Current()
	ui.DynamicOn(func() trackRowMetrics { return trackRowMetricsFor(c, page, covers) }, func(k trackRowMetrics) {
		ui.Row().Key(i).Style(
			style.Width(style.Fill), style.Height(k.rowHeight), style.MinWidth(0), style.NoShrink(true),
			style.Padding(trackRowPadY, trackRowPadX), style.Gap(trackRowGap), style.Align(style.Center),
		).Children(func() {
			ui.Box().Style(style.Width(k.indexWidth), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				s.text(k.indexFont, 1.3).Style(style.Width(k.indexFont * 12 / 13))
			})
			if k.showCover {
				s.bone(6).Style(style.Width(trackRowCover), style.Height(trackRowCover))
			}
			ui.Column().Style(style.Grow(3), style.Basis(0), style.MinWidth(0), style.Gap(trackRowLineGap)).Children(func() {
				s.text(k.titleSize, trackRowTitleLead).Style(style.Width(style.Percent(boneWidth(i) * 0.8)))
				s.text(k.subSize, trackRowSubLead).Style(style.Width(style.Percent(boneWidth(i+5) * 0.55)))
			})
			if k.showAlbum {
				ui.Box().Style(style.Grow(2), style.Basis(0), style.MinWidth(0)).Children(func() {
					s.text(k.subSize, trackRowSubLead).Style(style.Width(style.Percent(boneWidth(i+3) * 0.8)))
				})
			}
			ui.Box().Style(style.Width(trackRowHeart), style.Height(trackRowHeart), style.NoShrink(true))
			ui.Row().Style(style.Width(k.durationWidth), style.NoShrink(true), style.Justify(style.End)).Children(func() {
				s.text(k.durationFont, 1.3).Style(style.Width(k.durationFont * 2.4))
			})
		})
	})
}

// homePlaylistCardsSkeleton 按实际首页列数绘制与歌单卡相同的首屏占位。
func (a *app) homePlaylistCardsSkeleton(s shimmer, cols, n int) {
	ui.Box().Style(style.Padding(0, 12), style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(20), style.Margin(0, 0, cardRowGap, 0)).Children(func() {
		for i := range n {
			ui.Column().Key(i).Style(style.Gap(10), style.Align(style.Stretch)).Children(func() {
				s.bone(10).Style(style.AspectRatio(1))
				mediaCaptionSkeleton(s, false, true)
			})
		}
	})
}

// trackSkeleton 显示可带骨架页头的歌曲行占位。
func (a *app) trackSkeleton(s shimmer, covers bool, header func()) {
	a.listSurface(func() {
		c := ui.Current()
		top, _ := a.insets()
		a.underTop, a.underBottom = false, true
		ui.Column().Key("skeleton").Style(style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip), style.Padding(func() style.Edges {
			return style.Pad(top+pageGap, pagePadding(c)-12, 32, pagePadding(c)-12)
		})).Children(func() {
			a.startMark()
			ui.Box().Style(style.Padding(0, 12)).Children(header)
			ui.DynamicOn(func() int {
				sz := c.Size().Get()
				h := trackRowMetricsFor(c, a.route.page, covers).rowHeight
				return max(8, int(sz.Height/max(1, h)))
			}, func(rows int) {
				for i := range rows {
					a.trackSkeletonRow(s, i, covers, a.route.page)
				}
			})
		})
		a.locateToolbar(-1, nil)
	})
}

// episodeSkeleton 按节目单集的实际页头、间距与行高绘制加载占位。
func (a *app) episodeSkeleton(s shimmer) {
	a.listSurface(func() {
		c := ui.Current()
		top, _ := a.insets()
		a.underTop, a.underBottom = false, false
		ui.Column().Key("episode-skeleton").Style(
			style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip),
			style.Padding(func() style.Edges {
				return style.Pad(top+pageGap, pagePadding(c)-12, 32, pagePadding(c)-12)
			}),
		).Children(func() {
			a.startMark()
			ui.Box().Style(style.Padding(0, 12)).Children(func() {
				a.detailHeaderSkeleton(s, false)
				ui.Text(T("Episodes")).Style(style.FontSize(uiSectionSize), style.FontWeight(600), style.Margin(0, 0, 12, 0))
			})
			type episodeLayout struct {
				rows int
				k    episodeRowMetrics
			}
			ui.DynamicOn(func() episodeLayout {
				k := episodeRowMetricsFor(c)
				return episodeLayout{rows: max(6, int(c.Size().Get().Height/max(1, k.rowHeight))), k: k}
			}, func(l episodeLayout) {
				for i := range l.rows {
					a.episodeSkeletonRow(s, i, l.k)
				}
			})
			a.endMark()
		})
	})
}

func (a *app) episodeSkeletonRow(s shimmer, i int, k episodeRowMetrics) {
	ui.Row().Key(i).Style(
		style.Width(style.Fill), style.Height(k.rowHeight), style.MinWidth(0), style.NoShrink(true),
		style.Padding(trackRowPadY, trackRowPadX), style.Gap(trackRowGap), style.Align(style.Center),
	).Children(func() {
		s.bone(6).Style(style.Width(episodeRowCover), style.Height(episodeRowCover))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(trackRowLineGap)).Children(func() {
			s.text(k.titleSize, episodeRowTitleLead).Style(style.Width(style.Percent(boneWidth(i) * 0.8)))
			s.text(k.subSize, trackRowSubLead).Style(style.Width(style.Percent(boneWidth(i+5) * 0.55)))
		})
		ui.Box().Style(style.Width(episodePlaySlot), style.Height(16), style.NoShrink(true))
		ui.Row().Style(style.Width(k.durationWidth), style.NoShrink(true), style.Justify(style.End)).Children(func() {
			s.text(k.durationFont, 1.3).Style(style.Width(k.durationFont * 2.4))
		})
	})
}

func (a *app) playlistHeaderSkeleton(s shimmer) {
	a.detailHeaderSkeleton(s, false)
}

func (a *app) detailHeaderSkeleton(s shimmer, round bool) {
	a.detailHeader(round, func(radius float32) {
		s.bone(radius).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
	}, func() {
		s.text(12, 1.3).Style(style.Width(36))
		s.text(uiTitleSize, 1.28).Style(style.Width(style.Percent(48)))
		s.text(13, 1.3).Style(style.Width(style.Percent(60)))
	}, func() {
		s.bone(uiControlRadius).Style(style.Width(92), style.Height(uiControlHeight), style.NoShrink(true))
		s.bone(uiControlRadius).Style(style.Width(120), style.Height(uiControlHeight), style.NoShrink(true))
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
