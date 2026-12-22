package app

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// featureGeometry 按可用宽度与文本缩放安排首页推荐卡片，避免窄窗和放大文字挤出动作或推荐曲目。
type featureGeometry struct {
	width, cover, pad float32
	picks, picksBelow bool
	actionsBelow      bool
	picksWidth        float32
	playMinWidth      float32
}

const (
	featureWideWidth   = 980
	featureCoverWidth  = 600
	featurePicksWidth  = 212
	featureTextMinimum = 300
	dailyHeight        = 176
	dailyRadius        = uiPanelRadius
)

func homeFeatureGeometry(c *ui.Context) featureGeometry {
	width := max(0, mainContentWidth(c)-2*pagePadding(c))
	scale := max(1, c.Preferences().TextScale)
	k := featureGeometry{width: width, cover: 96, pad: 16}
	if width >= featureCoverWidth {
		k.cover = 128
	}
	k.picks = width >= featureWideWidth
	k.picksWidth = featurePicksWidth * scale
	textWidth := width - 2*k.pad - k.cover - 16
	if k.picks {
		textWidth -= 16 + k.picksWidth
	}
	k.actionsBelow = textWidth < featureTextMinimum*scale
	for _, label := range []string{T("Play"), T("Pause"), T("Playing"), T("Resume")} {
		k.playMinWidth = max(k.playMinWidth, measureTextWidthFor(c, label, 12.5*scale)+40)
	}
	return k
}

// featureCard 是首页首个歌曲分区的推荐入口。卡片只承载标题、播放/登录动作、
// 可选前三首推荐与封面，统一使用主题表面，不再绘制独立渐变和装饰动画。
func (a *app) featureCard(sec *music.Section, pageID string, at int, now time.Time) {
	c := ui.Current()
	songs := sec.Tracks
	if len(songs) == 0 {
		return
	}
	type layout struct {
		width, scale float32
	}
	ui.DynamicOn(func() layout {
		return layout{
			width: max(0, mainContentWidth(c)-2*pagePadding(c)),
			scale: max(1, textScaleNow(c)),
		}
	}, func(k layout) {
		p := a.pal
		coverSize := float32(96)
		if k.width >= featureCoverWidth {
			coverSize = 128
		}
		picks := k.width >= featureWideWidth
		picksWidth := featurePicksWidth * k.scale
		noPlayable := true
		for i := range songs {
			if !songs[i].Unavailable {
				noPlayable = false
				break
			}
		}
		minWidth := float32(104)
		labels := []string{T("Play"), T("Pause"), T("Playing"), T("Resume")}
		if noPlayable {
			labels = append(labels, T("This song isn't available"))
		}
		for _, label := range labels {
			minWidth = max(minWidth, measureTextWidthFor(c, label, 12.5*k.scale)+40)
		}
		morePage := sec.MorePage
		card := ui.Box().Key("daily").Role(ui.RoleGroup).Label(sec.Title).Style(
			style.Width(style.Fill), style.MinHeight(dailyHeight),
			style.Radius(dailyRadius), style.BorderWidth(1), style.BorderColor(p.hairline),
			style.Background(p.surface),
		)
		card.Children(func() {
			open := ui.ButtonBase().Key("open").Label(T("Open")+" "+sec.Title).Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
				style.Padding(0), style.Radius(dailyRadius), style.Background(style.Transparent),
				style.Hover(style.Background(style.Transparent)), style.Pressed(style.Background(style.Transparent)),
			).FocusRingOffset(-2)
			open.OnClick(func() {
				if morePage != "" {
					a.open(route{page: pageBrowse, id: morePage})
				} else {
					a.open(route{page: pageSection, id: pageID, query: strconv.Itoa(at)})
				}
			})
			ui.Row().PassThrough(true).Style(
				style.Width(style.Fill), style.Padding(16), style.Gap(16), style.Align(style.Center),
			).Children(func() {
				ui.Column().PassThrough(true).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
					ui.Text(i18n.Today(now)).Style(style.FontSize(libraryTextSize(12)), style.FontWeight(500), style.TextColor(p.muted), style.MaxLines(1))
					ui.Text(sec.Title).Style(
						style.FontSize(libraryTextSize(18)), style.FontWeight(600), style.LineHeight(1.25),
						style.LetterSpacing(-0.2), style.TextColor(p.text), style.MaxLines(2), style.MinWidth(0),
					)
					ui.Text(dailyArtists(songs)).Style(style.FontSize(libraryTextSize(12)), style.TextColor(p.muted), style.MaxLines(1))
					ui.Row().Style(style.Margin(8, 0, 0, 0), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
						a.dailyPlayButton(songs, minWidth, noPlayable)
						if a.library.signedOut() {
							a.heroAction(iconUser, T("Sign In"), p.raised, p.text, false).Key("sign-in").OnClick(func() {
								a.promptSignIn(a.library)
							})
						}
					})
				})
				if picks {
					a.dailyPicks(songs, picksWidth, false)
				}
				ui.Box().Key("feature-cover").Role(ui.RoleImage).Label(T("Cover")).Style(
					style.Width(coverSize), style.Height(coverSize), style.NoShrink(true), style.Radius(10),
				).Children(func() { a.cover(songs[0].Album.ImageURL, 600, coverSize, 10) })
			})
		})
	})
}

// heroAction 是首页推荐与电台中可换行增高的整颗动作按钮；标签过长时文字和按钮一起自然增高。
// 外观沿用设置页动作按钮：28 DIP 最小高、8 DIP 圆角、12.5 DIP/500 文案。
func (a *app) heroAction(icon *ui.SVG, label string, bg, fg style.Color, primary bool) ui.Element {
	p := a.pal
	hoverFill := bg.Mix(fg, 0.1)
	attrs := []style.Attr{
		style.Direction(style.Horizontal), style.Height(style.Auto), style.MinHeight(uiControlHeight),
		style.MaxWidth(style.Percent(100)), style.Padding(4, 10), style.Gap(6), style.Radius(uiControlRadius),
		style.Align(style.Center), style.NoShrink(true), style.TextColor(fg), style.Background(bg),
		ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true, Pose: true}),
		style.Hover(style.Background(hoverFill)),
		style.Pressed(style.Scale(0.97)),
	}
	if !primary {
		attrs = append(attrs, style.BorderWidth(1), style.BorderColor(p.hairline))
	}
	b := ui.ButtonBase().Style(attrs...).Label(label)
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(14), style.Height(14), style.NoShrink(true))
		ui.Text(label).Style(
			style.FontSize(libraryTextSize(12.5)), style.FontWeight(500), style.LineHeight(1.25),
			style.MinWidth(0), style.Shrink(1),
		)
	})
	return b
}

// dailyPlaying 判断当前播放列表是否属于推荐歌曲及是否正在播放。
func (a *app) dailyPlaying(songs []music.Track) (ours, playing bool) {
	q, cur := a.pl.Queue(), a.pl.Current()
	if len(songs) == 0 || cur == nil || len(q) != len(songs) || q[0].ID != songs[0].ID || q[len(q)-1].ID != songs[len(songs)-1].ID {
		return false, false
	}
	return true, a.pl.Playing()
}

// dailyArtists 显示前几位歌手及歌曲数。
func dailyArtists(songs []music.Track) string {
	var names []string
	seen := map[string]bool{}
	for i := range songs {
		if len(songs[i].Artists) == 0 {
			continue
		}
		n := songs[i].Artists[0].Name
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		names = append(names, n)
		if len(names) == 3 {
			break
		}
	}
	if len(names) == 0 {
		return i18n.Songs(len(songs))
	}
	return Tf("%s and more · %s", strings.Join(names, ", "), i18n.Songs(len(songs)))
}

// dailyPlayButton 播放或暂停推荐歌曲。标签与图标保持尺寸稳定。
func (a *app) dailyPlayButton(songs []music.Track, minWidth float32, noPlayable bool) ui.Element {
	p := a.pal
	hovered := ui.NewSignal(false)
	ours, _ := a.dailyPlaying(songs)
	labelFn := func() string {
		a.watchPlay()
		ours, playing := a.dailyPlaying(songs)
		switch {
		case noPlayable && !ours:
			return T("This song isn't available")
		case playing && hovered.Get():
			return T("Pause")
		case playing:
			return T("Playing")
		case ours:
			return T("Resume")
		default:
			return T("Play")
		}
	}
	b := ui.ButtonBase().Key("daily-play").Style(
		style.Direction(style.Horizontal), style.Height(style.Auto), style.MinHeight(uiControlHeight),
		style.MinWidth(minWidth), style.MaxWidth(style.Percent(100)), style.Padding(4, 10), style.Gap(6),
		style.Radius(uiControlRadius), style.Align(style.Center), style.NoShrink(true), style.TextColor(p.onAccent),
		style.Background(p.accent), style.BorderWidth(1), style.BorderColor(p.accent),
		ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true, Pose: true}),
		style.Hover(style.Background(p.accent.Mix(p.onAccent, 0.12))),
		style.Pressed(style.Background(p.accent.Mix(p.onAccent, 0.2)), style.Scale(0.97)),
		style.Disabled(style.Opacity(1)),
	).Label(labelFn).Disabled(noPlayable && !ours)
	b.OnHover(hovered.Set)
	b.Children(func() {
		type playView struct {
			playing bool
			label   string
		}
		ui.DynamicOn(func() playView {
			a.watchPlay()
			_, playing := a.dailyPlaying(songs)
			return playView{playing: playing, label: labelFn()}
		}, func(v playView) {
			icon := iconPlay
			if v.playing {
				icon = iconPause
			}
			ui.Icon(icon).Style(style.Width(14), style.Height(14))
			ui.Text(v.label).Style(
				style.FontSize(libraryTextSize(12.5)), style.FontWeight(500), style.LineHeight(1.25),
				style.MinWidth(0), style.Shrink(1),
			)
		})
	})
	b.OnClick(func() {
		ours, _ := a.dailyPlaying(songs)
		if ours {
			a.pl.TogglePlay()
		} else {
			a.pl.PlayQueue(songs, firstPlayable(songs))
		}
		a.playChanged()
	})
	return b
}

// dailyPicks 在宽窗显示前三首推荐歌曲；当前曲目使用主题选中态和可辨认的播放标记。
func (a *app) dailyPicks(songs []music.Track, width float32, below bool) {
	p := a.pal
	styleAttrs := []style.Attr{
		style.Direction(style.Vertical), style.Gap(2), style.MinWidth(0),
	}
	if below {
		styleAttrs = append(styleAttrs, style.Width(style.Fill))
	} else {
		styleAttrs = append(styleAttrs, style.Width(width), style.NoShrink(true))
	}
	ui.Column().Key("picks").Style(styleAttrs...).Children(func() {
		for i := range min(3, len(songs)) {
			idx := i
			tr := &songs[i]
			row := ui.ButtonBase().Key(tr.ID).Style(
				style.Direction(style.Horizontal), style.Height(style.Auto), style.MinHeight(44),
				style.Gap(10), style.Padding(8, 10), style.Radius(uiControlRadius), style.Align(style.Center),
				style.Background(func() style.Color {
					a.watchPlay()
					if dayOurs, _ := a.dailyPlaying(songs); dayOurs && sameTrack(a.pl.Current(), tr) {
						return p.selected
					}
					return style.Transparent
				}),
				style.Hover(style.Background(p.hover)),
				style.Pressed(style.Background(p.press)),
				style.Disabled(style.Opacity(1)),
			).Label(tr.Name).Disabled(tr.Unavailable).ContextMenu(a.songItems(tr, "")).
				AccessSelected(func() bool {
					a.watchPlay()
					ours, _ := a.dailyPlaying(songs)
					return ours && sameTrack(a.pl.Current(), tr)
				})
			if tr.Unavailable {
				row.Tooltip(T("This song isn't available"))
			}
			row.Children(func() {
				ui.DynamicOn(func() bool {
					a.watchPlay()
					ours, _ := a.dailyPlaying(songs)
					return ours && sameTrack(a.pl.Current(), tr)
				}, func(current bool) {
					ui.Box().Key("pick-mark").Style(style.Width(22), style.Height(22), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						if current {
							ui.Icon(iconPlay).Style(style.Width(12), style.Height(12), style.TextColor(p.accent))
						} else {
							ui.Textf("%02d", idx+1).Style(style.FontSize(libraryTextSize(12)), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(p.muted))
						}
					})
				})
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(1)).Children(func() {
					ui.Text(tr.Name).TooltipTruncated().Style(
						style.FontSize(libraryTextSize(13.5)), style.FontWeight(500), style.LineHeight(1.3),
						style.MaxLines(2), style.MinWidth(0),
					)
					if tr.Unavailable {
						ui.Text(T("This song isn't available")).Style(
							style.FontSize(libraryTextSize(12)), style.TextColor(p.accent), style.LineHeight(1.3), style.MaxLines(2),
						)
					} else {
						a.artistLinks(tr, p.muted, p.text).Style(
							style.FontSize(libraryTextSize(12)), style.MaxLines(2), style.LineHeight(1.3), style.MinWidth(0),
						)
					}
				})
			})
			row.OnClick(func() {
				a.playTrack(songs, idx)
				a.playChanged()
				a.modelChanged()
			})
		}
	})
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}
