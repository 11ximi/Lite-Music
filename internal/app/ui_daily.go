package app

import (
	"fmt"
	"math"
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
	featureWideWidth   = 1040
	featureCoverWidth  = 620
	featurePicksWidth  = 236
	featureTextMinimum = 320
)

func homeFeatureGeometry(c *ui.Context) featureGeometry {
	width := max(0, mainContentWidth(c)-2*pagePadding(c))
	scale := max(1, c.Preferences().TextScale)
	k := featureGeometry{width: width, cover: 88, pad: 16}
	if width >= featureCoverWidth {
		k.cover, k.pad = 112, 20
	}
	textWidth := width - 2*k.pad - k.cover - 16
	k.picks = width >= featureWideWidth
	k.picksWidth = featurePicksWidth * scale
	if k.picks {
		if textWidth-20-k.picksWidth >= featureTextMinimum*scale {
			textWidth -= 20 + k.picksWidth
		} else {
			k.picksBelow = true
		}
	}
	k.actionsBelow = textWidth < featureTextMinimum*scale
	for _, label := range []string{T("Play"), T("Pause"), T("Playing"), T("Resume")} {
		k.playMinWidth = max(k.playMinWidth, measureTextWidth(label, 14*scale)+14+8+32)
	}
	return k
}

// featureCard 是首页首个歌曲分区的推荐入口。卡片保留打开分区、独立播放和登录等动作，
// 以主题承载表面与自然高度替换全宽渐变、日期装饰和持续旋转的封面。
func (a *app) featureCard(sec *music.Section, pageID string, at int, _ time.Time) {
	songs := sec.Tracks
	if len(songs) == 0 {
		return
	}
	c := ui.Current()
	p := a.pal
	noPlayable := true
	for i := range songs {
		if !songs[i].Unavailable {
			noPlayable = false
			break
		}
	}
	actions := func(k featureGeometry) {
		ui.Row().Key("feature-actions").Style(style.Wrap(true), style.GapX(8), style.GapY(8), style.Align(style.Center)).Children(func() {
			a.dailyPlayButton(songs, k.playMinWidth, noPlayable)
			if a.library.signedOut() {
				a.heroAction(iconUser, T("Sign In"), p.surface, p.text, false).Key("sign-in").OnClick(func() {
					a.promptSignIn(a.library)
				})
			}
		})
	}
	card := ui.Box().Key("daily").Role(ui.RoleGroup).Style(
		style.Width(style.Fill), style.Radius(uiPanelRadius), style.BorderWidth(1), style.BorderColor(p.hairline),
		style.Background(p.raised), style.TextColor(p.text),
	)
	card.Children(func() {
		// 背景按钮只负责整卡打开与焦点，动作和曲目是兄弟控件，避免嵌套按钮把内部操作从无障碍树中隐藏。
		open := ui.ButtonBase().Key("open").Label(sec.Title).FocusRingOffset(-2).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Padding(0), style.Radius(uiPanelRadius), style.Background(style.Transparent),
			style.Hover(style.Background(style.Transparent)), style.Pressed(style.Background(style.Transparent)),
		)
		open.OnClick(func() {
			if sec.MorePage != "" {
				a.open(route{page: pageBrowse, id: sec.MorePage})
			} else {
				a.open(route{page: pageSection, id: pageID, query: fmt.Sprint(at)})
			}
		})
		ui.DynamicOn(func() featureGeometry { return homeFeatureGeometry(c) }, func(k featureGeometry) {
			ui.Column().Key("feature-content").PassThrough(true).Style(
				style.Width(style.Fill), style.Padding(k.pad), style.Gap(12), style.Align(style.Stretch),
			).Children(func() {
				ui.Row().Key("feature-main").Style(style.Gap(16), style.Align(style.Start)).Children(func() {
					ui.Box().Key("feature-cover").Role(ui.RoleImage).Label(T("Cover")).Style(style.Width(k.cover), style.Height(k.cover), style.NoShrink(true)).Children(func() {
						a.cover(songs[0].Album.ImageURL, 240, k.cover, 8)
					})
					ui.Column().Key("feature-copy").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(5)).Children(func() {
						ui.Text(sec.Title).TooltipTruncated().Style(
							style.FontSize(libraryTextSize(16)), style.FontWeight(600), style.LineHeight(1.35),
							style.MaxLines(2), style.MinWidth(0),
						)
						ui.Text(dailyArtists(songs)).TooltipTruncated().Style(
							style.FontSize(libraryTextSize(13)), style.TextColor(p.muted), style.LineHeight(1.4),
							style.MaxLines(2), style.MinWidth(0),
						)
						if !k.actionsBelow {
							actions(k)
						}
					})
					if k.picks && !k.picksBelow {
						a.dailyPicks(songs, k.picksWidth, false)
					}
				})
				if k.actionsBelow {
					actions(k)
				}
				if k.picks && k.picksBelow {
					a.dailyPicks(songs, k.picksWidth, true)
				}
			})
		})
	})
}

// heroAction 是首页推荐中可换行增高的整颗动作按钮；标签过长时文字和按钮一起自然增高。
func (a *app) heroAction(icon *ui.SVG, label string, bg, fg style.Color, primary bool) ui.Element {
	p := a.pal
	hoverFill := bg.Mix(fg, 0.1)
	attrs := []style.Attr{
		style.Direction(style.Horizontal), style.Height(style.Auto), style.MinHeight(uiControlHeight),
		style.MaxWidth(style.Percent(100)), style.Padding(8, 16), style.Gap(8), style.Radius(uiControlRadius),
		style.Align(style.Center), style.TextColor(fg), style.Background(bg),
		style.Hover(style.Background(hoverFill)),
	}
	if !primary {
		attrs = append(attrs, style.BorderWidth(1), style.BorderColor(p.controlBorder))
	}
	b := ui.ButtonBase().Style(attrs...).Label(label)
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(14), style.Height(14), style.NoShrink(true))
		ui.Text(label).Style(
			style.FontSize(libraryTextSize(14)), style.FontWeight(600), style.LineHeight(1.25),
			style.MinWidth(0), style.Shrink(1),
		)
	})
	return b
}

// dayCover 用首张封面的模糊配色和大日期作为推荐分区页头。
func (a *app) dayCover(songs []music.Track, now time.Time) {
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	getArt := func() *artwork {
		if len(songs) == 0 {
			return nil
		}
		return a.art.get(sized(songs[0].Album.ImageURL, 600), true)
	}
	deepAnim := ui.AnimateColorTo(func() style.Color {
		a.watchModel()
		d, _, _ := dailyColors(getArt())
		return d
	}, fade)
	richAnim := ui.AnimateColorTo(func() style.Color {
		a.watchModel()
		_, r, _ := dailyColors(getArt())
		return r
	}, fade)
	box := ui.Box().Style(
		style.Width(style.Fill), style.Height(style.Fill), style.Radius(uiPanelRadius),
		style.Align(style.Center), style.Justify(style.Center),
		style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: a.pal.cardShade}),
	)
	ui.Effect(func() {
		a.watchModel()
		deepAnim.Get()
		richAnim.Get()
		box.Repaint()
	})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		blurred := backdrop(getArt())
		p.Clip(r, 14, func() {
			p.FillGradient(r, ui.LinearGradient{Angle: 135, Oklab: true, Stops: []ui.GradientStop{
				{Color: deepAnim.Peek(), At: 0}, {Color: richAnim.Peek(), At: 1},
			}}, 0)
			if blurred != nil {
				p.ImageRegion(blurred, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.34)})
			}
		})
		p.Border(r, white.Alpha(0.1), 1, 14)
	})
	box.Children(func() {
		ui.Text(fmt.Sprint(now.Day())).Style(style.FontSize(func() float32 { return detailCoverSize(ui.Current()) * 0.53 }), style.FontWeight(800), style.LetterSpacing(-5), style.TextColor(white), style.LineHeight(1))
	})
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// dailyRate 限制推荐播放按钮的均衡条绘制频率；暂停、失焦或减少动态效果时不请求动画帧。
const dailyRate = 60

// dailyPlaying 判断当前播放列表是否属于推荐歌曲及是否正在播放。
func (a *app) dailyPlaying(songs []music.Track) (ours, playing bool) {
	q, cur := a.pl.Queue(), a.pl.Current()
	if len(songs) == 0 || cur == nil || len(q) != len(songs) || q[0].ID != songs[0].ID || q[len(q)-1].ID != songs[len(songs)-1].ID {
		return false, false
	}
	return true, a.pl.Playing()
}

// dailyColors 生成白字可读的深色、浓色和亮色；灰封面或尚未加载时使用应用红色。
func dailyColors(art *artwork) (deep, rich, glow style.Color) {
	h, s := 356.0, 0.74
	if art != nil && !art.failed {
		th, ts, _ := hsv(float64(art.tint.R)/255, float64(art.tint.G)/255, float64(art.tint.B)/255)
		if ts > 0.15 {
			h, s = th, min(max(ts*1.2, 0.5), 0.78)
		}
	}
	return hsvColor(h, s, 0.24), hsvColor(math.Mod(h+16, 360), s*0.9, 0.5), hsvColor(math.Mod(h+32, 360), s*0.55, 1)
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

// dailyPlayButton 播放或暂停推荐歌曲。标签与图标保持尺寸稳定，均衡条只在播放且窗口活跃时索帧。
func (a *app) dailyPlayButton(songs []music.Track, minWidth float32, noPlayable bool) ui.Element {
	c := ui.Current()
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
		style.MinWidth(minWidth), style.MaxWidth(style.Percent(100)), style.Padding(8, 16), style.Gap(8),
		style.Radius(uiControlRadius), style.Align(style.Center), style.TextColor(p.onAccent),
		style.Background(p.accent), style.BorderWidth(1), style.BorderColor(p.accent),
		style.Hover(style.Background(p.accent.Mix(p.onAccent, 0.12))),
		style.Pressed(style.Background(p.accent.Mix(p.onAccent, 0.2))),
		style.Disabled(style.Opacity(1)),
	).Label(labelFn).Disabled(noPlayable && !ours)
	b.OnHover(hovered.Set)
	b.Children(func() {
		type playView struct {
			playing, bars bool
			label         string
		}
		ui.DynamicOn(func() playView {
			a.watchPlay()
			_, playing := a.dailyPlaying(songs)
			label := labelFn()
			bars := playing && !hovered.Get() && c.WindowActive().Get() && !c.Preferences().ReduceMotion
			return playView{playing: playing, bars: bars, label: label}
		}, func(v playView) {
			ui.Box().Key("daily-play-icon").Style(style.Width(14), style.Height(14), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				switch {
				case v.bars:
					ui.Box().Style(style.Width(14), style.Height(13)).Draw(func(p *ui.Painter, r ui.Rect) {
						lv, live := a.pl.Levels()
						a.dailyBars.step(p.Now(), lv, live)
						drawBars(p, r, &a.dailyBars, 4, a.pal.onAccent, 2.5)
						if live || a.dailyBars.group(0, 4) > 0.01 {
							p.AnimationFrameRate(dailyRate)
						}
					})
				default:
					icon := iconPlay
					if v.playing {
						icon = iconPause
					}
					ui.Icon(icon).Style(style.Width(14), style.Height(14))
				}
			})
			ui.Text(v.label).Style(
				style.FontSize(libraryTextSize(14)), style.FontWeight(600), style.LineHeight(1.25),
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
						style.FontSize(libraryTextSize(13)), style.FontWeight(600), style.LineHeight(1.35),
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
