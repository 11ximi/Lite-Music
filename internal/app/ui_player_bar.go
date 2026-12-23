package app

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/player"
)

// barLayout keeps text scaling and every content viewport on the same two-row budget.
type barLayout struct{ top, bottom, height, clock, scale float32 }

func barLayoutAt(scale float32) barLayout {
	if scale <= 0 {
		scale = 1
	}
	title := float32(math.Ceil(float64(17 * scale)))
	subtitle := float32(math.Ceil(float64(15 * scale)))
	top := max(float32(40), float32(math.Ceil(float64((title+subtitle+2)/2)))*2)
	bottom := max(float32(24), subtitle)
	return barLayout{top: top, bottom: bottom, height: 8 + top + bottom, clock: playerClockWidth * scale, scale: scale}
}

const (
	playerBarFloatX      = 12
	playerBarFloatBottom = 12
	playerBarReserve     = playerBarHeight + playerBarFloatBottom
	playerBarPadX        = 12
)

func playerBarHeightOf(c *ui.Context) float32 { return barLayoutAt(textScaleNow(c)).height }

// playerBarReserveOf 包含悬浮框底部留白，供页面滚动区、骨架与定位工具预留。
func playerBarReserveOf(c *ui.Context) float32 {
	return playerBarHeightOf(c) + playerBarFloatBottom
}

// barButton uses beta.13 ButtonBase for keyboard/accessibility, with the bar's
// static theme states. The shared roundButton remains available to other panes.
func (a *app) barButton(icon func() *ui.SVG, label string, size float32, selected func() bool) ui.Element {
	p := a.pal
	if selected == nil {
		selected = func() bool { return false }
	}
	b := ui.ButtonBase().Label(label).Tooltip(label).AccessSelected(selected).Style(
		style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(uiControlRadius),
		style.Align(style.Center), style.Justify(style.Center),
		ui.Animate(hoverTransition),
		style.TextColor(func() style.Color {
			if selected() {
				return p.accent
			}
			return p.muted
		}),
		style.Background(func() style.Color {
			if selected() {
				return p.selected
			}
			return style.Transparent
		}),
		style.Hover(style.Background(p.hover)),
		style.Pressed(style.Background(p.press), style.Scale(0.97)),
		style.Disabled(style.Background(style.Transparent)),
	)
	if icon != nil {
		b.Children(func() { ui.Icon(icon).Style(style.Width(14), style.Height(14)) })
	}
	return b
}

func (a *app) barIconButton(icon func() *ui.SVG, label string, iconSize, target float32, selected func() bool) ui.Element {
	b := a.barButton(nil, label, target, selected)
	if icon != nil {
		b.Children(func() { ui.Icon(icon).Style(style.Width(iconSize), style.Height(iconSize)) })
	}
	return b
}

func (a *app) barTransport() { a.barTransportWith(nil) }

func (a *app) barTransportWith(full func() bool) {
	p := a.pal
	hasTrack := func() bool { a.watchPlay(); return a.pl.Current() != nil }
	width := style.Width(float32(160))
	if full != nil {
		width = style.Width(func() style.Length {
			if full() {
				return style.Px(160)
			}
			return style.Px(92)
		})
	}
	show := func(print func()) {
		if full == nil {
			print()
			return
		}
		ui.Show(full, print)
	}
	ui.Row().Key("bar-transport").Style(width, style.NoShrink(true), style.Gap(2), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		show(func() {
			a.barIconButton(iconShuffle, T("Shuffle"), 13, 28, func() bool { a.watchPlay(); return a.pl.Shuffle() }).Key("shuffle").Disabled(func() bool { return !hasTrack() }).OnClick(func() { a.pl.ToggleShuffle(); a.playChanged() })
		})
		a.barButton(nil, T("Previous"), 28, nil).Key("prev").Disabled(func() bool { return !hasTrack() }).Children(func() { ui.Icon(iconPrev).Style(style.Width(14), style.Height(14), style.TextColor(p.text)) }).OnClick(func() { a.pl.Prev(); a.playChanged() })
		a.barButton(nil, T("Play/Pause"), 32, nil).Key("play-pause").Disabled(func() bool { return !hasTrack() }).Children(func() {
			ui.DynamicOn(func() bool { a.watchPlay(); return a.pl.Playing() }, func(playing bool) {
				icon := iconPlay
				if playing {
					icon = iconPause
				}
				ui.Icon(icon).Style(style.Width(18), style.Height(18), style.TextColor(p.text))
			})
		}).OnClick(func() { a.pl.TogglePlay(); a.playChanged() })
		a.barButton(nil, T("Next"), 28, nil).Key("next").Disabled(func() bool { return !hasTrack() }).Children(func() { ui.Icon(iconNext).Style(style.Width(14), style.Height(14), style.TextColor(p.text)) }).OnClick(func() { a.pl.Next(); a.playChanged() })
		show(func() {
			a.barButton(nil, T("Repeat"), 28, func() bool { a.watchPlay(); return a.pl.Repeat() != player.RepeatOff }).Key("repeat").Disabled(func() bool { return !hasTrack() }).Children(func() {
				ui.DynamicOn(func() int { a.watchPlay(); return int(a.pl.Repeat()) }, func(repeat int) {
					icon := iconRepeat
					if repeat == int(player.RepeatOne) {
						icon = iconRepeat1
					}
					ui.Icon(icon).Style(style.Width(13), style.Height(13))
				})
			}).OnClick(func() { a.pl.CycleRepeat(); a.playChanged() })
		})
	})
}

// barInfo keeps opening the playback page separate from artist links and Like.
func (a *app) barInfo() {
	c := ui.Current()
	p := a.pal
	type infoKey struct {
		id, source, name, cover, err string
		loading, canLike             bool
		lang                         string
	}
	ui.DynamicOn(func() infoKey {
		a.watchPlay()
		a.watchModel()
		k := infoKey{lang: a.settings.Language}
		tr := a.pl.Current()
		if tr == nil {
			return k
		}
		k.id, k.source, k.name, k.cover, k.err = tr.ID, tr.Source, tr.Name, tr.Album.ImageURL, a.pl.Err()
		k.loading, k.canLike = a.pl.Loading(), a.trackLib(tr).canLike(tr)
		return k
	}, func(k infoKey) {
		tr := a.pl.Current()
		ui.Row().Key("track-info").Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(4), style.Align(style.Center)).Children(func() {
			info := ui.Box().Key("info-group").Group().Style(style.Grow(1), style.MinWidth(0), style.Radius(8), style.Hover(style.Background(p.hover)), style.FocusWithin(style.Background(p.hover)))
			var mini, trigger ui.Element
			open := func() {
				if tr == nil {
					return
				}
				if mini.Valid() {
					if r := mini.LayoutBounds(); r.W > 0 {
						a.npFrom = r
					}
				}
				a.nowPlaying = true
				a.modelChanged()
			}
			if tr != nil {
				info.OnClick(open)
			}
			info.Children(func() {
				if tr != nil {
					trigger = ui.ButtonBase().Key("info").Label(T("Open Now Playing")).Tooltip(tr.Name).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(48), style.Bottom(0), style.Padding(0), style.Radius(8), style.Background(style.Transparent), style.Hover(style.Background(p.hover))).FocusRing(false).OnClick(open)
				}
				ui.Row().PassThrough(true).Style(style.Gap(8), style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center)).Children(func() {
					mini = ui.Box().Key("mini-cover").Style(style.Width(48), style.Height(48), style.NoShrink(true), style.Radius(npFromRadius), ui.LiveOpacity(func() float32 {
						a.watchModel()
						if a.npT > 0 && !a.npStill {
							return 0
						}
						return 1
					}))
					mini.Children(func() {
						if tr == nil {
							ui.Box().Style(style.Width(48), style.Height(48), style.Background(p.hover), style.Radius(8), style.Align(style.Center), style.Justify(style.Center)).Children(func() { ui.Icon(iconNote).Style(style.Width(18), style.Height(18), style.TextColor(p.muted)) })
						} else {
							ui.DynamicOn(func() *ui.Bitmap { a.watchModel(); return bitmap(a.art.get(sized(k.cover, 120), false)) }, func(*ui.Bitmap) { a.cover(k.cover, 120, 48, npFromRadius) })
						}
					})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						rowLineSlot(func() float32 { return float32(math.Ceil(float64(17 * textScaleNow(c)))) }, func() {
							name := T("Not Playing")
							if tr != nil {
								name = tr.Name
							}
							color := p.text
							if tr == nil {
								color = p.muted
							}
							ui.Text(name).TooltipTruncated().Style(style.Width(style.Fill), style.MinWidth(0), style.FontSize(libraryTextSize(13.5)), style.FontWeight(500), style.SingleLine(true), style.LineHeight(17.0/13.5), style.TextColor(color))
						})
						rowLineSlot(func() float32 { return float32(math.Ceil(float64(15 * textScaleNow(c)))) }, func() {
							if tr == nil {
								return
							}
							switch {
							case k.err != "":
								ui.Text(k.err).TooltipTruncated().Style(style.Width(style.Fill), style.MinWidth(0), style.FontSize(libraryTextSize(12)), style.SingleLine(true), style.LineHeight(1.25), style.TextColor(p.accent))
							case k.loading:
								ui.Text(T("Buffering…")).TooltipTruncated().Style(style.Width(style.Fill), style.MinWidth(0), style.FontSize(libraryTextSize(12)), style.SingleLine(true), style.LineHeight(1.25), style.TextColor(p.muted))
							default:
								a.artistLinks(tr, p.muted, p.text).TooltipTruncated().Style(style.Width(style.Fill), style.MinWidth(0), style.FontSize(libraryTextSize(12)), style.SingleLine(true), style.LineHeight(1.25))
							}
						})
					})
				})
			})
			if tr != nil {
				focused := ui.NewMemo(trigger.FocusVisible)
				ui.Effect(func() { focused.Get(); info.Repaint() })
				info.DrawOver(func(p *ui.Painter, r ui.Rect) {
					if focused.Peek() {
						p.FocusRing(r, 8)
					}
				})
			}
			if tr != nil {
				ui.Box().Style(style.Width(28), style.Height(28), style.NoShrink(true)).Children(func() {
					if !a.trackLib(tr).canLike(tr) {
						return
					}
					liked := func() bool { a.watchModel(); return a.isLiked(tr) }
					label := func() string {
						if liked() {
							return T("Unlike")
						}
						return T("Like")
					}
					b := a.barButton(nil, T("Like"), 28, liked).Key("bar-like").Label(label).Tooltip(label)
					b.Children(func() {
						ui.DynamicOn(liked, func(on bool) {
							icon := iconHeart
							if on {
								icon = iconHeartFill
							}
							ui.Icon(icon).Style(style.Width(14), style.Height(14))
						})
					})
					b.OnClick(func() { a.toggleLike(tr) })
				})
			}
		})
	})
}

func (a *app) barTools() {
	has := func() bool { a.watchPlay(); return a.pl.Current() != nil }
	ui.Row().Key("bar-tools").Style(style.Width(140), style.NoShrink(true), style.Gap(4), style.Align(style.Center)).Children(func() {
		if desktopLyricsAvailable() {
			a.barButton(iconDesktopLyrics, T("Desktop Lyrics"), 28, func() bool { a.watchModel(); return a.settings.DesktopLyrics }).Key("desktop-lyrics").OnClick(func() { a.setDesktopLyrics(!a.settings.DesktopLyrics); a.modelChanged() })
		} else {
			ui.Box().Style(style.Width(28), style.Height(28), style.NoShrink(true))
		}
		label := func() string {
			a.watchPlay()
			if tr := a.pl.Current(); tr != nil && tr.ShowID != "" {
				return T("About This Episode")
			}
			return T("Lyrics")
		}
		lyr := a.barButton(iconLyrics, T("Lyrics"), 28, func() bool {
			a.watchModel()
			a.watchPlay()
			if tr := a.pl.Current(); tr != nil && tr.ShowID != "" {
				return a.nowPlaying && a.npPane == paneShow
			}
			return a.nowPlaying && a.npPane == a.lyricsPaneChosen()
		}).Key("lyrics").Label(label).Tooltip(label).Disabled(func() bool { return !has() })
		lyr.OnClick(func() {
			if has() {
				a.nowPlaying, a.npPane = true, a.lyricsPaneChosen()
				a.modelChanged()
			}
		})
		a.barButton(iconQueue, T("Queue"), 28, func() bool { a.watchModel(); return a.nowPlaying && a.npPane == paneQueue }).Key("queue").Disabled(func() bool { return !has() }).OnClick(func() {
			if has() {
				a.nowPlaying, a.npPane = true, paneQueue
				a.modelChanged()
			}
		})
		a.volumeButton(a.pal.text)
	})
}

// playerBar composes beta.13 ButtonBase, SliderBase and PopoverBase. These own
// input and accessibility; Row/Column only arrange the two stable control rows.
func (a *app) playerBar() {
	c := ui.Current()
	a.tickTimes()
	ui.Watch(func() float32 { return textScaleNow(c) }, func(scale, _ float32) { a.barLayout = barLayoutAt(scale) })
	type barKey struct {
		pal  palette
		lang string
	}
	ui.DynamicOn(func() barKey {
		a.watchModel()
		c.Theme()
		return barKey{pal: a.pal, lang: a.settings.Language}
	}, func(k barKey) { a.playerBarBody(k.pal) })
}

func barInnerWidthFor(width float32) float32 {
	content := max(0, width-mainContentLeft()-shellInset-2*shellBorder)
	return content - 2*playerBarFloatX - 2*shellBorder - 2*playerBarPadX
}

// barShowTools 在窄窗隐藏右侧工具组，把宽度留给曲目信息和传输键。
func barShowTools(inner float32) bool {
	return inner >= 96+164+140+16
}

func barCenterWidthFor(width float32) float32 {
	inner := barInnerWidthFor(width)
	if !barShowTools(inner) {
		return max(96, min(160, inner-208))
	}
	return max(164, min(float32(440), inner-188-140-16))
}

func barRightWidthFor(width float32) float32 {
	inner, center := barInnerWidthFor(width), barCenterWidthFor(width)
	if !barShowTools(inner) {
		return 0
	}
	side := max(0, (inner-center-16)/2)
	if side < 180 {
		return 140
	}
	return side
}

func (a *app) playerBarBody(p palette) {
	c := ui.Current()
	clockAttrs := func() []style.Attr {
		return []style.Attr{
			style.FontSize(libraryTextSize(12)),
			style.FixedLineHeight(func() float32 { return float32(math.Ceil(float64(15 * textScaleNow(c)))) }),
			style.TextColor(p.muted), style.FontFeatures("tnum"),
			style.Width(libraryTextSize(playerClockWidth)), style.NoShrink(true), style.SingleLine(true),
		}
	}
	centerStyle := []style.Attr{
		style.Width(func() style.Length { return style.Px(barCenterWidthFor(c.Size().Get().Width)) }),
		style.NoShrink(true), style.Align(style.Stretch), style.Justify(style.Center),
	}
	showClocks := func() bool {
		return barCenterWidthFor(c.Size().Get().Width) >= 2*playerClockWidth*textScaleNow(c)+92
	}
	ui.Column().Key("player-bar").Role(ui.RoleRegion).Label(T("Playback")).Style(
		style.Position(style.Absolute),
		style.Left(playerBarFloatX+shellBorder), style.Right(playerBarFloatX+shellBorder),
		style.Bottom(playerBarFloatBottom+shellBorder),
		style.Height(func() float32 { return playerBarHeightOf(c) }), style.Padding(3, playerBarPadX), style.MinWidth(0),
		style.Radius(uiPanelRadius), style.BorderWidth(1), style.BorderColor(p.hairline),
		style.Background(p.raised),
		style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Spread: -6, Color: p.cardShade}),
	).MaterialFunc(func() ui.Material {
		a.watchModel()
		return a.wallpaperPanelMaterial(c, p)
	}).Children(func() {
		showTools := func() bool { return barShowTools(barInnerWidthFor(c.Size().Get().Width)) }
		ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(84), style.MinHeight(0)).Children(a.barInfo)
			ui.Column().Key("bar-center").Style(centerStyle...).Children(func() {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Height(func() float32 { return barLayoutAt(textScaleNow(c)).top }),
					style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center),
				).Children(func() { a.barTransportWith(showTools) })
				ui.Row().Style(
					style.Width(style.Fill),
					style.Height(func() float32 { return barLayoutAt(textScaleNow(c)).bottom }),
					style.NoShrink(true), style.Gap(6), style.Align(style.Center),
				).Children(func() {
					ui.Show(showClocks, func() {
						attrs := clockAttrs()
						attrs = append(attrs, style.TextAlign(style.End))
						ui.Text(func() string { a.watchPlay(); a.watchClock(); return clock(a.pl.Position()) }).Style(attrs...)
					})
					a.scrubber(&a.barScrub, p.controlBorder, p.accent, 28, p.accent, true).Key("bar-scrub").
						Style(style.Grow(1), style.MinWidth(0)).
						Disabled(func() bool { a.watchPlay(); return a.pl.Current() == nil || a.pl.Duration() <= 0 })
					ui.Show(showClocks, func() {
						ui.Text(func() string { a.watchPlay(); a.watchClock(); return clock(a.pl.Duration()) }).Style(clockAttrs()...)
					})
				})
			})
			ui.Show(showTools, func() {
				ui.Row().Style(
					style.Width(func() style.Length { return style.Px(barRightWidthFor(c.Size().Get().Width)) }),
					style.NoShrink(true), style.Align(style.Center), style.Justify(style.End),
				).Children(func() {
					a.barTools()
				})
			})
		})
	})
}
