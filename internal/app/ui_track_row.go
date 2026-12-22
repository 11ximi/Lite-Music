package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

const (
	trackRowPadX        = 12
	trackRowPadY        = 6
	trackRowGap         = 12
	trackRowLineGap     = 3
	trackRowTitleSize   = 13.5
	trackRowSubSize     = 12
	trackRowTitleLead   = 1.35
	trackRowSubLead     = 1.3
	trackRowIndexSize   = 12.5
	trackRowIndexWidth  = 24
	trackRowDuration    = 12
	trackRowDurationW   = 52
	trackRowCover       = 34
	trackRowHeart       = 28
	trackRowMinHeight   = 48
	trackRowTitleFloor  = 56
	episodeRowTitleSize = 13.5
	episodeRowSubSize   = 12
	episodeRowTitleLead = 1.35
	episodeRowSubLead   = 1.3
	episodeRowDuration  = 12
	episodeRowCover     = 36
	episodePlaySlot     = 20
	episodeRowMinHeight = 52
)

type trackRowKey struct {
	Source string
	ID     string
}

type episodeRowKey struct {
	Show   string
	Source string
	ID     string
}

// trackRowMetrics 汇总真实歌曲行与骨架共用的缩放几何，避免两处各自近似。
type trackRowMetrics struct {
	scale           float32
	titleSize       float32
	subSize         float32
	indexFont       float32
	durationFont    float32
	indexWidth      float32
	durationWidth   float32
	rowHeight       float32
	showCover       bool
	showAlbum       bool
	titleSlotHeight float32
	subSlotHeight   float32
}

type episodeRowMetrics struct {
	scale           float32
	titleSize       float32
	subSize         float32
	durationFont    float32
	durationWidth   float32
	rowHeight       float32
	titleSlotHeight float32
	subSlotHeight   float32
}

func libraryLineHeight(size, leading float32) func() float32 {
	font := libraryTextSize(size)
	return func() float32 { return font() * leading }
}

func textScaleNow(c *ui.Context) float32 {
	scale := c.Preferences().TextScale
	if scale <= 0 {
		return 1
	}
	return scale
}

func trackRowMetricsFor(c *ui.Context, page pageKind, covers bool) trackRowMetrics {
	scale := textScaleNow(c)
	k := trackRowMetrics{
		scale:           scale,
		titleSize:       trackRowTitleSize * scale,
		subSize:         trackRowSubSize * scale,
		indexFont:       trackRowIndexSize * scale,
		durationFont:    trackRowDuration * scale,
		indexWidth:      trackRowIndexWidth * scale,
		durationWidth:   trackRowDurationW * scale,
		titleSlotHeight: trackRowTitleSize * scale * trackRowTitleLead,
		subSlotHeight:   trackRowSubSize * scale * trackRowSubLead,
		showAlbum:       page != pageAlbum && mainContentWidth(c) > 820,
		showCover:       covers,
	}
	k.rowHeight = max(trackRowMinHeight, 2*trackRowPadY+trackRowLineGap+k.titleSlotHeight+k.subSlotHeight)
	// 极窄窗高缩放下，被固定列挤压到不足 60×scale 的标题只保留一列兜底并隐藏封面。
	rowWidth := mainContentWidth(c) - 2*(pagePadding(c)-12) - 2*trackRowPadX
	gaps := 1
	children := 2 // 序号与时长
	if covers {
		gaps++
		children++
	}
	if k.showAlbum {
		children++
		gaps++
	}
	fixed := k.indexWidth + k.durationWidth + trackRowHeart
	if covers {
		fixed += trackRowCover
	}
	remaining := max(0, rowWidth-fixed-float32(gaps)*trackRowGap)
	titleBudget := remaining
	if k.showAlbum {
		titleBudget = remaining * 3 / 5
	}
	if covers && titleBudget < trackRowTitleFloor*scale {
		k.showCover = false
	}
	return k
}

func episodeRowMetricsFor(c *ui.Context) episodeRowMetrics {
	scale := textScaleNow(c)
	k := episodeRowMetrics{
		scale:           scale,
		titleSize:       episodeRowTitleSize * scale,
		subSize:         episodeRowSubSize * scale,
		durationFont:    episodeRowDuration * scale,
		durationWidth:   trackRowDurationW * scale,
		titleSlotHeight: episodeRowTitleSize * scale * episodeRowTitleLead,
		subSlotHeight:   episodeRowSubSize * scale * episodeRowSubLead,
	}
	k.rowHeight = max(episodeRowMinHeight, 2*trackRowPadY+trackRowLineGap+k.titleSlotHeight+k.subSlotHeight)
	return k
}

func rowLineSlot(height func() float32, content func()) ui.Element {
	return ui.Box().Style(style.Width(style.Fill), style.Height(height), style.MinWidth(0)).Children(content)
}

func (a *app) trackRow(tracks []music.Track, i int, covers bool, pid string) {
	c := ui.Current()
	p := a.pal
	tr := &tracks[i]
	hovered := ui.NewSignal(false)
	playing := func() bool {
		a.watchPlay()
		return sameTrack(a.pl.Current(), tr)
	}
	var root ui.Element
	root = ui.Box().Key(trackRowKey{Source: tr.Source, ID: tr.ID}).Group().Style(
		style.Width(style.Fill), style.MinWidth(0), style.Radius(uiControlRadius),
		style.Background(func() style.Color {
			if playing() {
				return p.accent.Alpha(0.09)
			}
			if hovered.Get() {
				return p.hover
			}
			return style.Transparent
		}),
	)
	root.OnHover(hovered.Set)
	root.ContextMenu(a.songItems(tr, pid))
	// 浮出的完整标题 Tooltip 会接收指针；根节点承接落在非交互内容上的按下，链接与心形仍各自单独命中。
	root.OnClick(func() {
		if !tr.Unavailable {
			a.playTrack(tracks, i)
		}
	})
	root.Children(func() {
		reason := ""
		if tr.Unavailable {
			reason = T("This song isn't available")
		}
		play := ui.ButtonBase().Key("play").Label(tr.Name).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Padding(0), style.Radius(uiControlRadius), style.Background(style.Transparent),
			style.Disabled(style.Opacity(1)),
		).AccessSelected(playing).FocusRingOffset(0)
		if tr.Unavailable {
			play.Disabled(true).Tooltip(reason)
		}
		play.OnClick(func() {
			if !tr.Unavailable {
				a.playTrack(tracks, i)
			}
		})
		ui.Row().PassThrough(true).Style(
			style.Width(style.Fill), style.MinWidth(0),
			style.MinHeight(func() float32 { return trackRowMetricsFor(c, a.route.page, covers).rowHeight }),
			style.Padding(trackRowPadY, trackRowPadX), style.Gap(trackRowGap), style.Align(style.Center),
		).Children(func() {
			ui.Box().Style(
				style.Width(libraryTextSize(trackRowIndexWidth)), style.NoShrink(true),
				style.Align(style.Center), style.Justify(style.Center),
			).Children(func() {
				ui.DynamicOn(playing, func(current bool) {
					if current {
						a.nowPlayingBars()
						return
					}
					if tr.Unavailable {
						ui.Textf("%d", i+1).Style(style.FontSize(libraryTextSize(trackRowIndexSize)), style.FontFeatures("tnum"), style.TextColor(p.muted))
						return
					}
					active := func() bool { return hovered.Get() || root.FocusWithin() }
					ui.Show(active, func() {
						ui.Icon(iconPlay).PassThrough(true).Style(style.Width(13), style.Height(13), style.TextColor(p.text))
					}, func() {
						ui.Textf("%d", i+1).Style(style.FontSize(libraryTextSize(trackRowIndexSize)), style.FontFeatures("tnum"), style.TextColor(p.muted))
					})
				})
			})
			if covers {
				ui.DynamicOn(func() bool { return trackRowMetricsFor(c, a.route.page, covers).showCover }, func(show bool) {
					if show {
						a.cover(tr.Album.ImageURL, 96, trackRowCover, 6).Style(style.NoShrink(true))
					}
				})
			}
			ui.Column().Style(style.Grow(3), style.Basis(0), style.MinWidth(0), style.Gap(trackRowLineGap)).Children(func() {
				rowLineSlot(libraryLineHeight(trackRowTitleSize, trackRowTitleLead), func() {
					ui.Text(tr.Name).TooltipTruncated().Style(
						style.Width(style.Fill), style.FontSize(libraryTextSize(trackRowTitleSize)), style.FontWeight(500),
						style.LineHeight(trackRowTitleLead), style.SingleLine(true), style.MinWidth(0),
						style.TextColor(func() style.Color {
							if playing() {
								return p.accent
							}
							return p.text
						}),
					)
				})
				rowLineSlot(libraryLineHeight(trackRowSubSize, trackRowSubLead), func() {
					if tr.Unavailable {
						ui.Text(reason).TooltipTruncated().Style(
							style.Width(style.Fill), style.FontSize(libraryTextSize(trackRowSubSize)),
							style.LineHeight(trackRowSubLead), style.SingleLine(true), style.TextColor(p.accent), style.MinWidth(0),
						)
						return
					}
					a.artistLinks(tr, p.muted, p.text).TooltipTruncated().Style(
						style.Width(style.Fill), style.FontSize(libraryTextSize(trackRowSubSize)),
						style.LineHeight(trackRowSubLead), style.SingleLine(true), style.MinWidth(0),
					)
				})
			})
			ui.DynamicOn(func() bool { return trackRowMetricsFor(c, a.route.page, covers).showAlbum }, func(show bool) {
				if !show {
					return
				}
				ui.RichText(func() {
					if tr.Album.ID == "" || !a.trackLib(tr).can("album") {
						ui.Text(tr.Album.Name)
					} else {
						a.link(tr.Album.Name, p.muted, p.text, route{page: pageAlbum, src: tr.Source, id: tr.Album.ID})
					}
				}).TooltipTruncated().Style(
					style.Grow(2), style.Basis(0), style.MinWidth(0), style.FontSize(libraryTextSize(trackRowSubSize)),
					style.LineHeight(trackRowSubLead), style.TextColor(p.muted), style.SingleLine(true),
				)
			})
			ui.Box().Style(style.Width(trackRowHeart), style.Height(trackRowHeart),
				style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center),
			).Children(func() {
				if a.trackLib(tr).canLike(tr) {
					hidden := func() bool {
						a.watchModel()
						return !a.isLiked(tr) && !hovered.Get() && !root.FocusWithin()
					}
					a.likeButton(tr, 15, p.muted, likeButtonListContext{name: tr.Name, hidden: hidden})
				}
			})
			ui.Text(clock(tr.Length())).Style(
				style.FontSize(libraryTextSize(trackRowDuration)), style.FontFeatures("tnum"), style.TextColor(p.muted),
				style.Width(libraryTextSize(trackRowDurationW)), style.NoShrink(true), style.SingleLine(true), style.TextAlign(style.End),
			)
		})
	})
}

func (a *app) episodeRow(d *showData, i int) {
	p := a.pal
	tr := &d.episodes[i]
	hovered := ui.NewSignal(false)
	playing := func() bool {
		a.watchPlay()
		return sameTrack(a.pl.Current(), tr)
	}
	var root ui.Element
	root = ui.Box().Key(episodeRowKey{Show: d.show.ID, Source: tr.Source, ID: tr.ID}).Group().Style(
		style.Width(style.Fill), style.MinWidth(0), style.Radius(uiControlRadius),
		style.Background(func() style.Color {
			if playing() {
				return p.accent.Alpha(0.09)
			}
			if hovered.Get() {
				return p.hover
			}
			return style.Transparent
		}),
	)
	root.OnHover(hovered.Set)
	root.ContextMenu(a.songItems(tr, ""))
	root.OnClick(func() {
		if !tr.Unavailable {
			a.playTrack(d.episodes, i)
		}
	})
	root.Children(func() {
		reason := ""
		if tr.Unavailable {
			reason = T("This episode isn't available")
		}
		play := ui.ButtonBase().Key("play").Label(tr.Name).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Padding(0), style.Radius(uiControlRadius), style.Background(style.Transparent),
			style.Disabled(style.Opacity(1)),
		).AccessSelected(playing).FocusRingOffset(0)
		if tr.Unavailable {
			play.Disabled(true).Tooltip(reason)
		}
		play.OnClick(func() { a.playTrack(d.episodes, i) })
		ui.Row().PassThrough(true).Style(
			style.Width(style.Fill), style.MinWidth(0),
			style.MinHeight(func() float32 { return episodeRowMetricsFor(ui.Current()).rowHeight }),
			style.Padding(trackRowPadY, trackRowPadX), style.Gap(trackRowGap), style.Align(style.Center),
		).Children(func() {
			cover := tr.Album.ImageURL
			if cover == "" {
				cover = d.show.ImageURL
			}
			a.cover(cover, 96, episodeRowCover, 6).Style(style.NoShrink(true))
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(trackRowLineGap)).Children(func() {
				rowLineSlot(libraryLineHeight(episodeRowTitleSize, episodeRowTitleLead), func() {
					ui.Text(tr.Name).TooltipTruncated().Style(
						style.Width(style.Fill), style.FontSize(libraryTextSize(episodeRowTitleSize)), style.FontWeight(500),
						style.LineHeight(episodeRowTitleLead), style.SingleLine(true), style.MinWidth(0),
						style.TextColor(func() style.Color {
							if playing() {
								return p.accent
							}
							return p.text
						}),
					)
				})
				rowLineSlot(libraryLineHeight(episodeRowSubSize, episodeRowSubLead), func() {
					if tr.Unavailable {
						ui.Text(reason).TooltipTruncated().Style(
							style.Width(style.Fill), style.FontSize(libraryTextSize(episodeRowSubSize)),
							style.LineHeight(episodeRowSubLead), style.SingleLine(true), style.TextColor(p.accent), style.MinWidth(0),
						)
					} else if tr.Published != "" {
						ui.Text(tr.Published).TooltipTruncated().Style(
							style.Width(style.Fill), style.FontSize(libraryTextSize(episodeRowSubSize)),
							style.LineHeight(episodeRowSubLead), style.SingleLine(true), style.TextColor(p.muted), style.MinWidth(0),
						)
					}
				})
			})
			ui.Box().Style(style.Width(episodePlaySlot), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Show(playing, func() { a.nowPlayingBars() })
			})
			ui.Text(clock(time.Duration(tr.Duration)*time.Millisecond)).Style(
				style.FontSize(libraryTextSize(episodeRowDuration)), style.FontFeatures("tnum"), style.TextColor(p.muted),
				style.Width(libraryTextSize(trackRowDurationW)), style.NoShrink(true), style.SingleLine(true), style.TextAlign(style.End),
			)
		})
	})
}
