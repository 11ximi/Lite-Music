package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

var white = style.RGB(255, 255, 255)

// npSpring 控制播放页滑入、从播放器封面展开及下拉回弹。
var npSpring = ui.SpringOptions{Duration: 340 * time.Millisecond}

// npFade 在减少动态效果时使用原位淡入淡出。
var npFade = ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true}

var (
	npLayerAnim = &ui.Transition{Animation: ui.Animation{Spring: npSpring}, Opacity: true, Pose: true}
	npTabAnim   = &ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond}, Colors: true, Opacity: true}
	npLineAnim  = &ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.08}}, Pose: true, Opacity: true, Colors: true}
)

// npState 记录展开状态并同步窗口标题栏按钮主题。
func (a *app) npState() (open, settled bool) {
	open = a.nowPlaying && a.pl.Current() != nil
	if open != a.npOpen {
		a.npOpen = open
		if a.win != nil {
			buttons := mygo.ThemeSystem
			if open {
				buttons = mygo.ThemeDark
			}
			a.win.SetWindowButtonsTheme(buttons)
		}
	}
	return open, true
}

// npAtRest 仅在完全打开且未拖动，或完全关闭时返回 true。
func (a *app) npAtRest(open bool) bool {
	if open {
		return a.npT >= 1 && a.npShift == 0 && !a.npHeld
	}
	return a.npT <= 0
}

// nowPlayingLayer 覆盖整个窗口，支持底部滑入或封面展开过渡及下拉手势关闭。
func (a *app) nowPlayingLayer() {
	a.ensureSignals()
	c := ui.Current()
	size := c.Size()

	openMemo := ui.NewMemo(func() bool {
		a.sigUI.playRev.Get()
		return a.sigUI.nowPlayingSig.Get() && a.pl.Current() != nil
	})
	npOpenT := ui.AnimateTo(func() float32 {
		if openMemo.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Spring: npSpring})

	pullSig := ui.NewSignal(float32(0))
	heldSig := ui.NewSignal(false)
	pullSpring := ui.AnimateTo(func() float32 {
		if heldSig.Get() {
			return pullSig.Get()
		}
		return 0
	}, ui.Animation{Spring: npSpring})

	shiftMemo := ui.NewMemo(func() float32 {
		h := max(size.Get().Height, 1)
		if heldSig.Get() {
			return ui.Rubberband(pullSig.Get(), 0, h, h)
		}
		return pullSpring.Get()
	})

	// 同步 npT、npShift、npHeld 及覆盖状态（Watch 避免 OwnedWrites）。
	ui.Watch(func() [3]float32 {
		open := openMemo.Get()
		t := npOpenT.Get()
		sh := shiftMemo.Get()
		held := heldSig.Get()
		a.npOpen = open
		a.npT = t
		a.npShift = sh
		a.npHeld = held
		if !open && t <= 0.001 {
			a.npT = 0
			a.queueAt, a.wallState.track = -1, ""
		}
		covered := float32(0)
		if open && t >= 0.999 && sh == 0 && !held {
			covered = 1
		}
		return [3]float32{covered, t, sh}
	}, func(v, _ [3]float32) {
		want := v[0] > 0.5
		if a.sigUI.npCoveredSig.Peek() != want {
			a.sigUI.npCoveredSig.Set(want)
		}
	})

	visibleMemo := ui.NewMemo(func() bool {
		return (openMemo.Get() || npOpenT.Get() > 0.001) && a.pl.Current() != nil
	})

	ui.Show(visibleMemo, func() {
		var dragStartY float32
		var dragLastT time.Time
		var dragVelY float32

		layer := ui.Box().Key("now-playing-layer").Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Dynamic(func() style.Attr {
				a.sigUI.settingsRev.Get()
				sz := size.Get()
				w, h := max(sz.Width, 1), max(sz.Height, 1)
				t := npOpenT.Get()
				shift := shiftMemo.Get()
				reduce := c.Preferences().ReduceMotion
				if reduce {
					if t < 1 {
						return style.Opacity(max(t, 0))
					}
					return style.Attr{}
				}
				if !a.settings.GrowFromCover {
					k := 1 - clamp01(t)
					if k > 0 || shift != 0 {
						return style.Y(h*k + shift)
					}
					return style.Attr{}
				}
				k := 1 - clamp01(t)
				pulled := clamp01(shift / h)
				if k == 0 && shift == 0 {
					return style.Attr{}
				}
				from := a.npFromRect(w, h)
				radius := npFromRadius*k + 28*clamp01(shift/120)
				clip := style.ClipInset(style.Inset{
					Top:    from.Y * k,
					Right:  max(0, w-from.X-from.W) * k,
					Bottom: max(0, h-from.Y-from.H) * k,
					Left:   from.X * k,
					Radius: radius,
				})
				if shift != 0 {
					sc := 1 - 0.12*pulled
					return style.Of(clip, style.Origin(0.5, 0), style.Scale(sc), style.Y(shift))
				}
				return clip
			}),
		).PassThrough(func() bool {
			return !openMemo.Get()
		}).OnPointer(func(ev ui.PointerEvent) {
			if !openMemo.Peek() {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					heldSig.Set(true)
					dragStartY = ev.Y
					dragLastT = c.Now()
					dragVelY = 0
					a.npPull = 0
				}
			case ui.PointerMove:
				if heldSig.Peek() {
					now := c.Now()
					dy := ev.Y - dragStartY
					if dt := now.Sub(dragLastT).Seconds(); dt > 0.001 {
						dragVelY = (dy - pullSig.Peek()) / float32(dt)
					}
					dragLastT = now
					if dy > 0 {
						a.npPull = dy
						pullSig.Set(dy)
					} else {
						a.npPull = 0
						pullSig.Set(0)
					}
				}
			case ui.PointerRelease, ui.PointerCancel:
				if heldSig.Peek() {
					heldSig.Set(false)
					now := c.Now()
					if now.Sub(dragLastT) > 100*time.Millisecond {
						dragVelY = 0
					}
					h := max(size.Get().Height, 1)
					y := pullSig.Peek()
					if y > h*0.18 || (y > 24 && dragVelY > 320) {
						a.nowPlaying = false
						a.syncSignals()
					}
					a.npPull = 0
					pullSig.Set(0)
				}
			}
		})
		layer.Children(func() { a.nowPlayingView() })
	})
}

// npFromRect 优先使用播放器最近显示的封面位置，尚未布局时估算位置。
func (a *app) npFromRect(w, h float32) ui.Rect {
	if a.npFrom.W > 0 {
		return a.npFrom
	}
	return ui.Rect{X: w/2 - 320, Y: h - 74, W: 44, H: 44}
}

// npMorph 在保留式引擎下直接返回封面容器（过渡由 nowPlayingLayer 和 Transition 接管）。
func (a *app) npMorph(e ui.Element) ui.Element {
	return e
}

// npBreathe 在页面打开时平滑调整封面呼吸缩放。
func (a *app) npBreathe(e ui.Element, scale float32) {
	e.Style(
		style.Scale(scale),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}}, Pose: true}),
	)
}

// npRadius 返回封面圆角半径。
func (a *app) npRadius(r, size float32) float32 {
	return min(r, size/2)
}

const npFromRadius = 10

// npRise 为播放页子区域附加优雅的入场过渡。
func (a *app) npRise(e ui.Element, n int) ui.Element {
	delay := time.Duration(n) * 35 * time.Millisecond
	return e.Style(
		style.Enter(style.Opacity(0), style.Y(14)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: npSpring, Delay: delay}, Opacity: true, Pose: true}),
	)
}

func (a *app) nowPlayingView() {
	a.ensureSignals()
	c := ui.Current()
	pl := a.pl
	size := c.Size()
	pointerInSig := ui.NewSignal(false)

	root := ui.Box().Key("now-playing").Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Background(style.Hex("#0e101c")), style.TextColor(white),
	).OnHover(func(in bool) {
		pointerInSig.Set(in)
	})

	root.Children(func() {
		ui.Dynamic(func() {
			a.sigUI.playRev.Get()
			a.sigUI.npPaneSig.Get()
			a.sigUI.artRev.Get()
			a.sigUI.settingsRev.Get()
			a.sigUI.libRev.Get()
			a.sigUI.rev.Get()

			tr := pl.Current()
			if tr == nil {
				return
			}
			w, h := size.Get().Width, size.Get().Height
			art := a.art.get(sized(tr.Album.ImageURL, 600), true)
			shown := art
			if art == nil && tr.Album.ImageURL != "" {
				shown = a.npArt
			}
			a.npArt = shown
			tint := style.RGB(92, 108, 168)
			if shown != nil && !shown.failed {
				tint = shown.tint
			}
			accent := tint.Mix(white, 0.45)

			// 封面流体背景与可选雾效。
			a.backdrop(shown, tint)
			if a.trackLib(tr).can("comments") {
				a.commentsFor(tr)
			}

			episode := tr.ShowID != ""
			switch {
			case episode && a.npPane != paneShow && a.npPane != paneCaptions && a.npPane != paneQueue && a.npPane != paneComments:
				a.npPane = paneShow
				if a.captionsOn() {
					a.npPane = paneCaptions
				}
			case episode && a.npPane == paneCaptions && !a.captionsShown():
				a.npPane = paneShow
			case !episode && (a.npPane == paneShow || a.npPane == paneCaptions):
				a.npPane = a.lyricsPaneChosen()
			}
			if a.npPane == paneComments && !a.trackLib(tr).can("comments") {
				a.npPane = paneQueue
			}
			if a.npPane != paneQueue {
				a.queueAt = -1
			}
			if a.npPane != paneWall {
				a.wallState.track = ""
			}

			// 方案 C 双态常驻顶栏：无鼠标悬停时保持 0.72 清晰可读，悬停升至 1.0。
			topRevealStyle := style.Of(
				style.Dynamic(func() style.Attr {
					if pointerInSig.Get() {
						return style.Opacity(1)
					}
					return style.Opacity(0.72)
				}),
				ui.Animate(npTabAnim),
			)

			// 顶部拖动条 + 左上角收起胶囊 + 独立定位的完整标签胶囊（切换面板或评论数变化时位置绝不偏移）。
			ui.Box().Key("np-topbar").DragWindow().Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
				style.Height(topBar()+14),
				topRevealStyle,
			).Children(func() {
				// 左上返回胶囊
				closeBtn := ui.ButtonBase().Key("close").Label(T("Close")).FocusRing(false).Style(
					style.Position(style.Absolute), style.Left(24), style.Top(10),
					style.Width(32), style.Height(32), style.Radius(16),
					style.Align(style.Center), style.Justify(style.Center),
					style.Background(white.Alpha(0.10)),
					style.BorderWidth(1), style.BorderColor(white.Alpha(0.14)),
					style.TextColor(white.Alpha(0.85)),
					style.Hover(style.Background(white.Alpha(0.18)), style.TextColor(white)),
					ui.Animate(npTabAnim),
				).OnClick(func() {
					a.nowPlaying = false
					a.syncSignals()
				})
				closeBtn.Children(func() {
					ui.Icon(iconDown).Style(style.Width(16), style.Height(16))
				})

				// 左锚定毛玻璃分段胶囊（与主列左边缘对齐，评论数增长或舞台按钮出现时 Lyrics 标签坐标纹丝不动）
				ui.Row().Key("tabs").Style(
					style.Position(style.Absolute), style.Top(10), style.Left(npSideX(w)),
					style.Height(32), style.Padding(3), style.Radius(16), style.Gap(2),
					style.Align(style.Center),
					style.Background(white.Alpha(0.08)),
					style.BorderWidth(1), style.BorderColor(white.Alpha(0.12)),
				).Children(func() {
					a.paneTabs()
				})

				// 右上：舞台模式显示 Flow / Steps / Tilt + Sparks 切换器
				if a.npPane == paneStage {
					ui.Row().Style(
						style.Position(style.Absolute), style.Right(24), style.Top(10),
						style.Height(32), style.Align(style.Center),
					).Children(func() {
						a.stageStyleButton()
					})
				}
			})

			// 1. 歌词律动舞台（100% 完整保留 Folia Flow / Steps / Tilt + Sparks + 静默热评！）
			if a.npPane == paneStage {
				ui.Column().Style(style.Position(style.Absolute), style.Top(topBar()+14), style.Left(0), style.Right(0), style.Bottom(0)).Children(func() {
					a.stage(tr, accent)
					a.stageBar(tr, art, accent)
				})
				return
			}

			// 2. 封面墙（100% 完整保留）
			if a.npPane == paneWall {
				a.wallPane(tr, art, accent, w, h, pointerInSig.Peek())
				return
			}

			// 3. 标准两列播放页（歌词 / 队列 / 评论 / 节目 / 字幕）
			side := float32(math.Min(float64(w)*0.36, 420))
			coverSize := min(side, max(200, h-420))
			side = max(coverSize, 280)
			padX := npSideX(w)

			ui.Row().Style(
				style.Position(style.Absolute), style.Top(topBar()+16), style.Left(0), style.Right(0), style.Bottom(0),
				style.Padding(0, padX, 40, padX), style.Gap(68), style.Align(style.Stretch),
			).Children(func() {
				ui.Column().Style(style.Width(side), style.Gap(0)).Children(func() {
					ui.Box().Key("over-cover").Style(style.Grow(1), style.Basis(0), style.MinHeight(24))
					a.npMorph(ui.Box().Key("cover-morph").Style(style.Width(coverSize), style.Height(coverSize), style.AlignSelf(style.Start))).Children(func() {
						a.npCover(tr, art, coverSize)
					})

					a.npRise(ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(32, 0, 16, 0)), 1).Children(func() {
						ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
							if r := pl.Radio(); r != "" {
								a.radioChip(r)
							}
							ui.Text(tr.Name).Style(style.FontSize(22), style.FontWeight(700), style.LetterSpacing(-0.4), style.SingleLine(true))
							a.artistLinks(tr, white.Alpha(0.62), white, true).Style(style.FontSize(14.5), style.SingleLine(true))
						})
						a.likeButton(tr, 20, white.Alpha(0.72))
						a.songMenu(tr, 20, white.Alpha(0.72)).Style(style.Margin(0, -8, 0, 0))
					})

					a.npRise(a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.92), 16, accent.Mix(white, 0.35)).Key("np-scrub"), 2)

					a.npRise(ui.Row().Style(style.Height(18), style.Align(style.Center)), 2).Children(func() {
						ui.Text(func() string { return clock(a.sigUI.posSig.Get()) }).Style(
							style.FontSize(11), style.Font(monoFont), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.52)),
						)
						ui.Spacer()
						qualityBadge(pl.Stream())
						ui.Spacer()
						ui.Text(func() string {
							pos := a.sigUI.posSig.Get()
							a.sigUI.playRev.Get()
							if pl.Loading() {
								return T("Buffering…")
							}
							return "-" + clock(pl.Duration()-pos)
						}).Style(
							style.FontSize(11), style.Font(monoFont), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.52)),
						)
					})

					a.npRise(ui.Box().Style(style.Margin(14, 0, 18, 0)), 3).Children(func() {
						a.transport(white, white.Alpha(0.46), accent, 26)
					})
					a.npRise(ui.Row().Style(style.Justify(style.Center)), 4).Children(func() {
						a.volumeSlider(white.Alpha(0.72), white.Alpha(0.18), 180)
					})
					ui.Box().Key("under-controls").Style(style.Grow(1), style.Basis(0))
				})

				pane := ui.Column().Key("pane").Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
				a.npRise(pane, 2)
				pane.Children(func() {
					ui.Box().Style(style.Height(16))
					switch a.npPane {
					case paneLyrics:
						a.lyricsPane(tr, h)
					case paneComments:
						a.commentsPane(tr)
					case paneShow:
						a.showPane(tr)
					case paneCaptions:
						a.captionsPane(tr, h)
					default:
						a.queuePane()
					}
				})
			})
		})
	})
}

const npMaxWidth = 1280

func npSideX(w float32) float32 {
	return max(64, (w-npMaxWidth)/2)
}

const npTabsHeight = 32

const npCoverTop = npTabsHeight + 20

func npTabsRow(w float32) ui.Element {
	return ui.Row().Key("tabs").Style(
		style.Position(style.Absolute), style.Top(topBar()), style.Left(npSideX(w)),
		style.Height(npTabsHeight), style.Gap(6), style.Align(style.Center),
	)
}

// reveal 采用双态可见性：非悬停态保留 0.42 微透明，悬停态平滑升至 1.0。
func reveal(e ui.Element, shown bool) ui.Element {
	op := float32(0.42)
	if shown {
		op = 1
	}
	return e.Style(style.Opacity(op), ui.Animate(npTabAnim))
}

func (a *app) lyricsPaneChosen() int {
	if a.settings.LyricsStage {
		return paneStage
	}
	return paneLyrics
}

const (
	paneLyrics = iota
	paneQueue
	paneStage
	paneComments
	paneShow
	paneCaptions
	paneWall
)

type npTab struct {
	pane  int
	label string
}

func (a *app) npTabs() []npTab {
	tr := a.pl.Current()
	var tabs []npTab
	if tr != nil && tr.ShowID != "" {
		tabs = []npTab{{paneShow, T("About")}}
		if a.captionsShown() {
			tabs = append(tabs, npTab{paneCaptions, T("Captions")})
		}
		tabs = append(tabs, npTab{paneQueue, T("Queue")})
	} else {
		tabs = []npTab{{paneLyrics, T("Lyrics")}, {paneStage, T("Stage")}, {paneQueue, T("Queue")}, {paneWall, T("Wall")}}
	}
	if tr != nil && a.trackLib(tr).can("comments") {
		tabs = append(tabs, npTab{paneComments, T("Comments")})
	}
	return tabs
}

func (a *app) paneTabs() {
	for _, t := range a.npTabs() {
		a.paneTab(t.pane, t.label)
	}
}

func (a *app) choosePane(i int) {
	a.npPane = i
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.settings.save()
	}
	a.syncSignals()
}

func (a *app) radioChip(name string) {
	exit := Tf("Leave %s", radioLabel(name))
	chip := ui.ButtonBase().Group().Key("radio-chip").Style(
		style.Gap(5), style.Padding(3, 6, 3, 8), style.Margin(0, 0, 4, -8),
		style.Radius(999), style.Align(style.Center), style.AlignSelf(style.Start),
		style.Background(style.Transparent), style.TextColor(white.Alpha(0.62)),
		style.Hover(style.Background(white.Alpha(0.12)), style.TextColor(white.Alpha(0.9))),
		ui.Animate(npTabAnim),
	).FocusRing(false).Label(exit).Tooltip(exit)
	chip.Children(func() {
		ui.Icon(iconRadio).Style(style.Width(12), style.Height(12))
		ui.Text(radioLabel(name)).Style(style.FontSize(11.5), style.FontWeight(700), style.LetterSpacing(0.3))
		ui.Icon(iconX).Style(style.Width(11), style.Height(11), style.Opacity(0.5), style.GroupHover(style.Opacity(1)))
	})
	chip.OnClick(func() {
		a.exitRadio()
	})
}

func qualityBadge(st *music.Stream) {
	if st == nil || st.Quality != "lossless" && st.Type != "flac" && st.Type != "wav" {
		return
	}
	ui.Text(T("Lossless")).Style(
		style.FontSize(9.5), style.FontWeight(800), style.Font(monoFont), style.LetterSpacing(0.6),
		style.TextColor(style.Hex("#f5d58a")), style.Padding(1, 6), style.Radius(4),
		style.BorderWidth(1), style.BorderColor(style.Hex("#f5d58a").Alpha(0.55)),
	)
}

// stageBar 方案 C 舞台底部悬浮液态玻璃胶囊播控，让歌词律动画面拥有最大视觉沉浸区。
func (a *app) stageBar(tr *music.Track, art *artwork, accent style.Color) {
	a.ensureSignals()
	pl := a.pl
	ui.Row().Key("stage-dock-wrap").Style(
		style.Padding(8, 24, 24, 24), style.Justify(style.Center),
	).Children(func() {
		dockBg := style.RGBA(20, 22, 34, 0.78)
		dock := ui.Column().Key("stage-dock").Style(
			style.Grow(1), style.MaxWidth(720), style.Height(64),
			style.Radius(22), style.Overflow(style.Clip),
			style.Background(dockBg),
			style.BorderWidth(1), style.BorderColor(white.Alpha(0.14)),
			style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 32, Spread: -8, Color: style.RGBA(0, 0, 0, 0.56)}),
		)
		if a.glass {
			dock.Material(glass.Glass{Tint: dockBg, Clarity: 0.32})
		}
		dock.Children(func() {
			ui.Row().Style(style.Grow(1), style.Padding(0, 16, 0, 10), style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Row().Style(style.Grow(1.5), style.Basis(0), style.MinWidth(0), style.Gap(10), style.Align(style.Center)).Children(func() {
					a.cover(tr.Album.ImageURL, 120, 40, 10)
					ui.Column().Style(style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						ui.Text(tr.Name).Style(style.FontSize(13), style.FontWeight(700), style.SingleLine(true))
						a.artistLinks(tr, white.Alpha(0.64), white).Style(style.FontSize(11.5), style.SingleLine(true))
					})
					a.likeButton(tr, 16, white.Alpha(0.72))
					a.songMenu(tr, 16, white.Alpha(0.72)).Style(style.Margin(0, 0, 0, -8))
				})
				a.transport(white, white.Alpha(0.55), accent, 19)
				ui.Row().Style(style.Grow(0.65), style.Basis(0), style.MinWidth(0), style.Justify(style.End), style.Align(style.Center)).Children(func() {
					ui.Text(func() string {
						pos := a.sigUI.posSig.Get()
						a.sigUI.playRev.Get()
						return clock(pos) + " / " + clock(pl.Duration())
					}).Style(style.FontSize(11), style.Font(monoFont), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.62)))
				})
			})
			ui.Box().Style(style.Width(style.Fill), style.Padding(0, 18, 4, 18)).Children(func() {
				a.scrubber(&a.npScrub, white.Alpha(0.14), accent.Mix(white, 0.35), 6, accent.Mix(white, 0.35)).Key("stage-scrub").Style(style.Width(style.Fill))
			})
		})
	})
}

func (a *app) paneTab(i int, label string) {
	active := a.npPane == i
	bg, fg := style.Transparent, white.Alpha(0.76)
	if active {
		bg, fg = white.Alpha(0.22), white
	}
	b := ui.ButtonBase().Key(i).Style(
		style.Height(26), style.Padding(0, 13), style.Radius(13),
		style.Align(style.Center), style.Justify(style.Center),
		style.Background(bg),
		style.Hover(style.Background(white.Alpha(0.12))),
		ui.Animate(npTabAnim),
	).FocusRing(false).Label(label)
	b.Children(func() {
		if i != paneComments {
			ui.Text(label).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(fg))
			return
		}
		n, text := a.commentCount(), ""
		if n > 0 {
			text = " " + count(n)
		}
		ui.Text(label).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(fg))
		rollCount(&a.tabCount, n, text, fg)
	})
	b.OnClick(func() {
		a.choosePane(i)
	})
}

func (a *app) lyricsPane(tr *music.Track, h float32) {
	a.ensureSignals()
	pl := a.pl
	lines, loaded := pl.Lyrics()
	if len(lines) == 0 {
		col := ui.Column().Style(style.Grow(1))
		if loaded {
			col.Style(style.Align(style.Center), style.Justify(style.Center))
		}
		dim, _ := a.quietShown(col, tr, lines, loaded)
		quietUnder(col, dim)
		col.Children(func() {
			if !loaded {
				lyricsSkeleton(npShimmer())
				return
			}
			ui.Text(T("No lyrics. Enjoy the music.")).Style(style.FontSize(24), style.FontWeight(700), style.TextColor(white.Alpha(0.4)))
		})
		a.quietCard(dim, h*0.18)
		return
	}
	if key := tr.Source + "\x00" + tr.ID; a.lyricTrack != key {
		a.lyricTrack, a.lyricAt = key, -2
		a.lyricScroll = ui.NewScrollState()
	}

	scroll := ui.ScrollView().Key("lyrics").Style(
		style.Grow(1), style.Padding(28, 8, h*0.48, 0),
	).TrackScroll(a.lyricScroll)
	// 上下羽化渐隐遮罩（MyGo 1.0 Element.Mask）。
	scroll.Mask(ui.Mask{
		Image: ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: style.Transparent, At: 0},
				{Color: style.RGB(0, 0, 0), At: 0.12},
				{Color: style.RGB(0, 0, 0), At: 0.84},
				{Color: style.Transparent, At: 1},
			},
		},
	})
	dim, quiet := a.quietShown(scroll, tr, lines, loaded)
	if dim > 0.98 {
		scroll.Style(style.Invisible(true))
	}
	defer a.quietCard(dim, h*0.18)
	a.timedLines(scroll, lines, linesStyle{size: 29, weight: 700, lineHeight: 1.28, quiet: quiet}, nil)
}

type linesStyle struct {
	size       float32
	weight     int
	lineHeight float32
	quiet      bool
}

// timedLines 使用细粒度信号驱动当前行高亮与逐字点亮，不再整树重建歌词列表。
func (a *app) timedLines(scroll ui.Element, lines []lyrics.Line, st linesStyle, foot func()) {
	c := ui.Current()
	pl := a.pl
	lang := lyrics.Lang(lines)
	posSig := ui.NewSignal(pl.Position())
	curMemo := ui.NewMemo(func() int {
		return lyrics.Index(lines, posSig.Get())
	})
	sel := ui.NewSelector(curMemo)

	// 精确定时器：仅在逐字变化或切行时推进 posSig，无字词停顿时完全静止零消耗。
	var cancel func()
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	ui.OnCleanup(stop)
	var schedule func()
	schedule = func() {
		stop()
		if !pl.Playing() {
			return
		}
		pos := pl.Position()
		posSig.Set(pos)
		cur := lyrics.Index(lines, pos)
		var next time.Duration
		if cur >= 0 && cur < len(lines) && len(lines[cur].Words) > 0 {
			for _, wd := range lines[cur].Words {
				end := wd.Start + max(50*time.Millisecond, wd.End-wd.Start)
				if pos >= end {
					continue
				}
				delay := 40 * time.Millisecond
				if pos < wd.Start {
					delay = wd.Start - pos
				}
				if next == 0 || delay < next {
					next = delay
				}
			}
		}
		if cur+1 < len(lines) {
			toNext := lines[cur+1].At - pos + 20*time.Millisecond
			if toNext > 0 && (next == 0 || toNext < next) {
				next = toNext
			}
		}
		if next > 0 {
			cancel = c.After(next, schedule)
		}
	}
	ui.Watch(func() [2]uint64 {
		p := uint64(0)
		if a.sigUI.playingSig.Get() {
			p = 1
		}
		return [2]uint64{a.sigUI.playRev.Get(), p}
	}, func(_, _ [2]uint64) {
		posSig.Set(pl.Position())
		schedule()
	})

	lineEls := make([]ui.Element, len(lines))
	scroll.Children(func() {
		ui.Column().Style(style.Gap(8)).Children(func() {
			for i, l := range lines {
				idx := i
				ln := l
				isCur := func() bool { return sel.Is(idx) }
				line := ui.ButtonBase().Key(idx).Style(
					style.Direction(style.Vertical), style.Align(style.Start),
					style.Padding(10, 12), style.Radius(12), style.Gap(5),
					style.Origin(0, 0.5),
					style.Background(style.Transparent),
					style.Hover(style.Background(white.Alpha(0.06))),
					style.Dynamic(func() style.Attr {
						on := isCur()
						alpha := float32(0.46)
						scale := float32(0.95)
						if on {
							alpha = 1
							scale = 1
						}
						if st.quiet {
							alpha *= quietFaded
						}
						return style.Of(style.Opacity(alpha), style.Scale(scale))
					}),
					ui.Animate(npLineAnim),
				).FocusRing(false).Label(ln.Text)
				lineEls[idx] = line
				line.Children(func() {
					if len(ln.Words) > 0 {
						ui.Show(isCur, func() {
							ui.RichText(func() {
								for wi, wd := range ln.Words {
									word := wd
									ui.Text(word.Text).Key(wi).Style(style.TextColor(func() style.Color {
										lit := clamp01(float32((posSig.Get() - word.Start).Seconds() / max(0.05, (word.End-word.Start).Seconds())))
										return white.Alpha(0.38 + 0.62*lit)
									}))
								}
							}).Key("words").Lang(lang).Style(
								style.FontSize(st.size), style.FontWeight(style.Weight(st.weight)),
								style.LineHeight(st.lineHeight), style.LetterSpacing(-0.4),
							)
						}, func() {
							ui.Text(ln.Text).Lang(lang).Style(
								style.FontSize(st.size), style.FontWeight(style.Weight(st.weight)),
								style.LineHeight(st.lineHeight), style.LetterSpacing(-0.4), style.TextColor(white),
							)
						})
					} else {
						ui.Text(ln.Text).Lang(lang).Style(
							style.FontSize(st.size), style.FontWeight(style.Weight(st.weight)),
							style.LineHeight(st.lineHeight), style.LetterSpacing(-0.4), style.TextColor(white),
						)
					}
					if ln.Translation != "" {
						ui.Text(ln.Translation).Style(style.FontSize(16), style.FontWeight(500), style.TextColor(white.Alpha(0.76)))
					}
				})
				line.OnClick(func() {
					pl.Seek(ln.At)
				})
			}
		})
		if foot != nil {
			foot()
		}
	})

	// 切行时将当前行平滑滚动到面板约三分之一处；首次挂载等待布局完成后立即对齐。
	scrollSize := scroll.Size()
	ui.Effect(func() {
		cur := curMemo.Get()
		boxSz := scrollSize.Get()
		if boxSz.Height <= 0 {
			return
		}
		if cur == a.lyricAt {
			return
		}
		if cur < 0 || cur >= len(lineEls) {
			a.lyricAt = cur
			a.lyricScroll.ScrollTo(0, 0)
			return
		}
		el := lineEls[cur]
		if !el.Valid() {
			return
		}
		elSz := el.Size().Get()
		if elSz.Height <= 0 {
			return
		}
		box := scroll.Bounds()
		lb := el.LayoutBounds()
		if lb.H <= 0 || box.H <= 0 {
			return
		}
		prev := a.lyricAt
		a.lyricAt = cur
		target := max(0, lb.Y-box.Y+a.lyricScroll.Y()-box.H*0.3)
		if prev >= 0 {
			a.lyricScroll.ScrollTo(0, target, ui.Smooth)
		} else {
			a.lyricScroll.ScrollTo(0, target)
		}
	})
}

// lyricGlide 保留类型名以兼容旧字段引用。
type lyricGlide struct{}

// queuePane 按播放顺序列出完整队列并标记当前曲目，补齐清晰分区头与曲目计数。
func (a *app) queuePane() {
	a.ensureSignals()
	pl := a.pl
	order, at := pl.PlayOrder()
	mixed := false
	queue := pl.Queue()
	for _, tr := range queue {
		if tr.Source != queue[0].Source {
			mixed = true
			break
		}
	}
	// 清晰的队列头：标题 + 计数 + 清空/定位按钮
	ui.Row().Key("queue-actions").Style(
		style.Height(32), style.Padding(0, 10, 0, 10), style.Gap(6), style.Align(style.Center),
	).Children(func() {
		ui.Text(fmt.Sprintf("%s · %d", T("Queue"), len(order))).Style(
			style.FontSize(12.5), style.FontWeight(600), style.Font(monoFont), style.TextColor(white.Alpha(0.58)),
		)
		ui.Spacer()
		if pl.Radio() == "" && at+1 < len(order) {
			iconButton(iconTrash, 15, white.Alpha(0.65), T("Clear Upcoming Songs")).Key("queue-clear").
				Menu(func(m *ui.Menu) {
					m.Item(T("Clear Upcoming Songs")).OnClick(func() {
						a.queueEdit(func() bool { return a.pl.ClearUpcoming() })
					})
				})
		}
		if at >= 0 {
			iconButton(iconLocate, 15, white.Alpha(0.65), T("Locate Current Song")).Key("queue-locate").OnClick(func() {
				if a.sigUI.queueScrollTo != nil {
					a.sigUI.queueScrollTo(at, style.Center)
				}
			})
		}
	})

	list := ui.List(order, func(i int) int { return i }, func(i int, r ui.ListRow) {
		tr := &pl.Queue()[i]
		playing := r.Index() == at
		items := a.queueItems(*tr, i)
		tip := tr.Name
		if names := tr.ArtistNames(); names != "" {
			tip += " · " + names
		}
		bg := style.Transparent
		if playing {
			bg = white.Alpha(0.14)
		}
		row := ui.ButtonBase().Key(i).Style(
			style.Height(56), style.Padding(0, 10, 0, 10), style.Gap(10), style.Radius(12), style.Align(style.Center),
			style.Background(bg),
			style.Hover(style.Background(white.Alpha(0.09))),
			ui.Animate(npTabAnim),
		).FocusRing(false).Label(tr.Name).Tooltip(tip).ContextMenu(items)
		if tr.Unavailable {
			row.Style(style.Opacity(0.4))
		}
		row.Children(func() {
			a.cover(tr.Album.ImageURL, 96, 40, 7)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.Name).Style(style.FontSize(13.5), style.FontWeight(600), style.SingleLine(true))
				a.artistLinks(tr, white.Alpha(0.55), white).Style(style.FontSize(12), style.SingleLine(true))
			})
			if playing {
				ui.Icon(iconPlay).Style(style.Width(12), style.Height(12), style.TextColor(white.Alpha(0.88))).Label(T("Current Song"))
			}
			if mixed {
				name := tr.Source
				if lib := a.libOf(tr.Source); lib != nil {
					name = T(lib.src.Info().Name)
				}
				ui.Text(name).Style(style.FontSize(10), style.TextColor(white.Alpha(0.6)), style.SingleLine(true), style.MaxWidth(68)).Tooltip(name)
			}
			ui.Text(clock(tr.Length())).Style(style.FontSize(12), style.Font(monoFont), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.55)))
			iconButton(iconMore, 16, white.Alpha(0.65), Tf("Queue Actions: %s", tr.Name)).Key("q-more").Menu(items)
		})
		row.OnClick(func() {
			if !tr.Unavailable && !playing {
				pl.Jump(i)
			}
		})
	})
	list.Key("queue").Style(style.Grow(1), style.Padding(8, 0, 40, 0), style.Gap(2))
	a.sigUI.queueScrollTo = func(idx int, align style.Alignment) {
		list.ScrollTo(idx, align)
	}
	if at >= 0 && at != a.queueAt {
		if a.queueAt < 0 {
			list.ScrollTo(at, style.Start)
		} else {
			list.ScrollTo(at, 0)
		}
		a.queueAt = at
	}
}
