package app

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/player"
)

// barLayout keeps text scaling and every content viewport on the same two-row budget.
type barLayout struct{ top, bottom, height, clock, scale float32 }

func barLayoutAt(scale float32) barLayout {
	if scale <= 0 {
		scale = 1
	}
	title := float32(math.Ceil(float64(17 * scale)))
	subtitle := float32(math.Ceil(float64(15 * scale)))
	top := max(float32(48), float32(math.Ceil(float64((title+subtitle+2)/2)))*2)
	bottom := max(float32(28), subtitle)
	return barLayout{top: top, bottom: bottom, height: 8 + top + bottom, clock: playerClockWidth * scale, scale: scale}
}

const (
	playerBarFloatX      = 12
	playerBarFloatBottom = 12
	playerBarReserve     = playerBarHeight + playerBarFloatBottom
)

func playerBarHeightOf(c *ui.Context) float32 { return barLayoutAt(textScaleNow(c)).height }

// playerBarReserveOf 包含悬浮框底部留白，供页面滚动区、骨架与定位工具预留。
func playerBarReserveOf(c *ui.Context) float32 {
	return playerBarHeightOf(c) + playerBarFloatBottom
}

// barButton uses beta.13 ButtonBase for keyboard/accessibility, with the bar's
// static theme states. The shared roundButton remains available to other panes.
func (a *app) barButton(icon *ui.SVG, label string, size float32, selected func() bool) ui.Element {
	p := a.pal
	if selected == nil {
		selected = func() bool { return false }
	}
	b := ui.ButtonBase().Label(label).Tooltip(label).AccessSelected(selected).Style(
		style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(uiControlRadius),
		style.Align(style.Center), style.Justify(style.Center),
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
		style.Hover(style.Background(p.hover)), style.Pressed(style.Background(p.press)),
		style.Disabled(style.Background(style.Transparent)),
	)
	if icon != nil {
		b.Children(func() { ui.Icon(icon).Style(style.Width(16), style.Height(16)) })
	}
	return b
}

func (a *app) barTransport() {
	p := a.pal
	hasTrack := func() bool { a.watchPlay(); return a.pl.Current() != nil }
	ui.Row().Key("bar-transport").Style(style.Width(180), style.NoShrink(true), style.Gap(4), style.Align(style.Center)).Children(func() {
		a.barButton(iconShuffle, T("Shuffle"), 32, func() bool { a.watchPlay(); return a.pl.Shuffle() }).Key("shuffle").Disabled(func() bool { return !hasTrack() }).OnClick(func() { a.pl.ToggleShuffle(); a.playChanged() })
		a.barButton(nil, T("Previous"), 32, nil).Key("prev").Disabled(func() bool { return !hasTrack() }).Children(func() { ui.Icon(iconPrev).Style(style.Width(18), style.Height(18), style.TextColor(p.text)) }).OnClick(func() { a.pl.Prev(); a.playChanged() })
		a.barButton(nil, T("Play/Pause"), 36, nil).Key("play-pause").Disabled(func() bool { return !hasTrack() }).Children(func() {
			ui.DynamicOn(func() bool { a.watchPlay(); return a.pl.Playing() }, func(playing bool) {
				icon := iconPlay
				if playing {
					icon = iconPause
				}
				ui.Icon(icon).Style(style.Width(22), style.Height(22), style.TextColor(p.text))
			})
		}).OnClick(func() { a.pl.TogglePlay(); a.playChanged() })
		a.barButton(nil, T("Next"), 32, nil).Key("next").Disabled(func() bool { return !hasTrack() }).Children(func() { ui.Icon(iconNext).Style(style.Width(18), style.Height(18), style.TextColor(p.text)) }).OnClick(func() { a.pl.Next(); a.playChanged() })
		a.barButton(nil, T("Repeat"), 32, func() bool { a.watchPlay(); return a.pl.Repeat() != player.RepeatOff }).Key("repeat").Disabled(func() bool { return !hasTrack() }).Children(func() {
			ui.DynamicOn(func() int { a.watchPlay(); return int(a.pl.Repeat()) }, func(repeat int) {
				icon := iconRepeat
				if repeat == int(player.RepeatOne) {
					icon = iconRepeat1
				}
				ui.Icon(icon).Style(style.Width(16), style.Height(16))
			})
		}).OnClick(func() { a.pl.CycleRepeat(); a.playChanged() })
	})
}

// barInfo keeps opening the playback page separate from artist links and Like.
func (a *app) barInfo() {
	c := ui.Current()
	p := a.pal
	type infoKey struct {
		id, source, name, cover, err string
		loading, canLike             bool
	}
	ui.DynamicOn(func() infoKey {
		a.watchPlay()
		a.watchModel()
		tr := a.pl.Current()
		if tr == nil {
			return infoKey{}
		}
		return infoKey{tr.ID, tr.Source, tr.Name, tr.Album.ImageURL, a.pl.Err(), a.pl.Loading(), a.trackLib(tr).canLike(tr)}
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
							ui.Text(name).TooltipTruncated().Style(style.Width(style.Fill), style.MinWidth(0), style.FontSize(libraryTextSize(13.5)), style.FontWeight(600), style.SingleLine(true), style.LineHeight(17.0/13.5), style.TextColor(color))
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
			ui.Box().Style(style.Width(32), style.Height(32), style.NoShrink(true)).Children(func() {
				if tr == nil || !a.trackLib(tr).canLike(tr) {
					return
				}
				liked := func() bool { a.watchModel(); return a.isLiked(tr) }
				label := func() string {
					if liked() {
						return T("Unlike")
					}
					return T("Like")
				}
				b := a.barButton(nil, T("Like"), 32, liked).Key("bar-like").Label(label).Tooltip(label)
				b.Children(func() {
					ui.DynamicOn(liked, func(on bool) {
						icon := iconHeart
						if on {
							icon = iconHeartFill
						}
						ui.Icon(icon).Style(style.Width(16), style.Height(16))
					})
				})
				b.OnClick(func() { a.toggleLike(tr) })
			})
		})
	})
}

func (a *app) barTools() {
	has := func() bool { a.watchPlay(); return a.pl.Current() != nil }
	ui.Row().Key("bar-tools").Style(style.Width(140), style.NoShrink(true), style.Gap(4), style.Align(style.Center)).Children(func() {
		if desktopLyricsAvailable() {
			a.barButton(iconDesktopLyrics, T("Desktop Lyrics"), 32, func() bool { a.watchModel(); return a.settings.DesktopLyrics }).Key("desktop-lyrics").OnClick(func() { a.setDesktopLyrics(!a.settings.DesktopLyrics); a.modelChanged() })
		} else {
			ui.Box().Style(style.Width(32), style.Height(32), style.NoShrink(true))
		}
		label := func() string {
			a.watchPlay()
			if tr := a.pl.Current(); tr != nil && tr.ShowID != "" {
				return T("About This Episode")
			}
			return T("Lyrics")
		}
		lyr := a.barButton(iconLyrics, T("Lyrics"), 32, func() bool {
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
		a.barButton(iconQueue, T("Queue"), 32, func() bool { a.watchModel(); return a.nowPlaying && a.npPane == paneQueue }).Key("queue").Disabled(func() bool { return !has() }).OnClick(func() {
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
	ui.DynamicOn(func() palette { a.watchModel(); c.Theme(); return a.pal }, func(p palette) { a.playerBarBody(p) })
}

func (a *app) playerBarBody(p palette) {
	c := ui.Current()
	ui.Column().Key("player-bar").Role(ui.RoleRegion).Label(T("Playback")).Style(
		style.Position(style.Absolute), style.Left(playerBarFloatX), style.Right(playerBarFloatX), style.Bottom(playerBarFloatBottom),
		style.Height(func() float32 { return playerBarHeightOf(c) }), style.Padding(3, 16), style.MinWidth(0),
		style.Radius(uiPanelRadius), style.BorderWidth(1), style.BorderColor(p.hairline),
		style.Background(p.raised),
		style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Spread: -6, Color: p.cardShade}),
	).Children(func() {
		ui.Row().Style(style.Height(func() float32 { return barLayoutAt(textScaleNow(c)).top }), style.NoShrink(true), style.Align(style.Center), style.Gap(func() float32 {
			if mainContentWidth(c) >= 800 {
				return 12
			}
			return 8
		})).Children(func() {
			ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(a.barInfo)
			a.barTransport()
			a.barTools()
		})
		ui.Row().Style(style.Height(func() float32 { return barLayoutAt(textScaleNow(c)).bottom }), style.NoShrink(true), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(func() string { a.watchPlay(); return clock(a.pl.Position()) }).Style(style.FontSize(libraryTextSize(12)), style.FixedLineHeight(func() float32 { return float32(math.Ceil(float64(15 * textScaleNow(c)))) }), style.TextColor(p.muted), style.FontFeatures("tnum"), style.Width(libraryTextSize(playerClockWidth)), style.NoShrink(true), style.SingleLine(true), style.TextAlign(style.End))
			a.scrubber(&a.barScrub, p.controlBorder, p.accent, 28, p.accent, true).Key("bar-scrub").Style(style.Grow(1)).Disabled(func() bool { a.watchPlay(); return a.pl.Current() == nil || a.pl.Duration() <= 0 })
			ui.Text(func() string { a.watchPlay(); return clock(a.pl.Duration()) }).Style(style.FontSize(libraryTextSize(12)), style.FixedLineHeight(func() float32 { return float32(math.Ceil(float64(15 * textScaleNow(c)))) }), style.TextColor(p.muted), style.FontFeatures("tnum"), style.Width(libraryTextSize(playerClockWidth)), style.NoShrink(true), style.SingleLine(true))
		})
	})
}
