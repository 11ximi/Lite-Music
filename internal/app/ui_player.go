package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/player"
)

// scrubState 保存拖动中的进度值及烟雾使用的音乐强度。
type scrubState struct {
	v float64
	// held 从按下持续到松手，不受指针移出细轨道后 Pressed 变 false 的影响。
	held   bool
	active bool // 上一帧以来已拖动，松手时跳转一次
	level  barState
}

func secs(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// scrubber 显示播放进度，悬停时加粗并显示滑块，点击或拖动松手时跳转。
// 启用烟雾时显示随音量增强的彗星光迹、发光头部和上升烟雾。
func (a *app) scrubber(st *scrubState, track, fill style.Color, height float32, smoke style.Color) ui.Element {
	a.ensureSignals()
	c := ui.Current()
	pl := a.pl
	valSig := ui.NewSignal(pl.Position().Seconds())
	hoveredSig := ui.NewSignal(false)
	pressedSig := ui.NewSignal(false)

	durFn := func() float64 {
		a.sigUI.playRev.Get()
		return max(pl.Duration().Seconds(), 1)
	}
	hotFn := func() bool { return hoveredSig.Get() || pressedSig.Get() }
	thick := ui.AnimateTo(func() float32 {
		if hotFn() {
			return 6
		}
		return 3.5
	}, ui.Snappy)
	knob := ui.AnimateTo(func() float32 {
		if hotFn() {
			return 1
		}
		return 0
	}, ui.Snappy)
	smoking := ui.AnimateTo(func() float32 {
		a.sigUI.playRev.Get()
		a.sigUI.settingsRev.Get()
		if smoke.A > 0 && a.settings.Smoke && pl.Playing() && !pl.Loading() && !pressedSig.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 600 * time.Millisecond})

	el := ui.SliderBase(valSig, 0, durFn).
		OnChange(func() {
			st.v = valSig.Peek()
			if !st.held {
				dur := pl.Duration().Seconds()
				pl.Seek(secs(min(st.v, max(0, dur-1))))
			}
		}).
		Style(style.Height(height), style.Cursor(style.CursorPointer)).
		FocusRing(false).Label(T("Progress")).
		OnHover(func(in bool) { hoveredSig.Set(in) }).
		OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					st.held = true
					st.active = true
					pressedSig.Set(true)
				}
			case ui.PointerRelease, ui.PointerCancel:
				if st.held {
					st.held = false
					st.active = false
					pressedSig.Set(false)
					st.v = valSig.Peek()
					dur := pl.Duration().Seconds()
					pl.Seek(secs(min(st.v, max(0, dur-1))))
				}
			}
		})

	active := c.WindowActive()
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		dur := pl.Duration().Seconds()
		at := valSig.Peek()
		if !st.active && !st.held {
			at = pl.Position().Seconds()
			st.v = at
		}
		frac := float32(0)
		if dur > 0 {
			frac = float32(min(1, max(0, at/dur)))
		}
		th := thick.Peek()
		kn := knob.Peek()
		sm := smoking.Peek()
		y := r.Y + (r.H-th)/2
		head, cy := r.X+r.W*frac, r.Y+r.H/2
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: th}, track, th/2)
		if got, ok := pl.Downloaded(); ok && float32(got) < 1 {
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * float32(got), H: th}, track, th/2)
		}
		played := ui.Rect{X: r.X, Y: y, W: max(th, head-r.X), H: th}
		if sm > 0.01 {
			p.FillGradient(played, ui.LinearGradient{Angle: 90, Oklab: true,
				From: fill.Mix(smoke, sm).Alpha(0.3), To: fill.Mix(smoke, 0.8*sm)}, th/2)
			lv, live := pl.Levels()
			st.level.step(p.Now(), lv, live)
			bass := st.level.group(0, 6)
			drawSmoke(p, head, cy, p.Now(), bass, smoke, sm)
			glow := 9 + 8*bass
			p.Shadow(ui.Rect{X: head, Y: cy}, 0, 0, 0, glow, 2.5+2.5*bass, smoke.Alpha(0.95*sm))
			core := th * (1 + 0.25*bass)
			p.Fill(ui.Rect{X: head - core/2, Y: cy - core/2, W: core, H: core}, white.Mix(smoke, 0.15).Alpha(sm), core/2)
		} else {
			p.Fill(played, fill, th/2)
		}
		if kn > 0.01 {
			k := 12 * kn
			p.Shadow(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, k/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.3))
			p.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, fill, k/2)
		}
		winActive := active.Peek()
		switch {
		case winActive && sm > 0.01 && (pl.Playing() || sm < 1):
			p.RepaintAfter(time.Second / 30)
		case winActive && pl.Playing() && !st.active && dur > 0:
			perPixel := dur / float64(max(r.W*p.Scale(), 1))
			p.RepaintAfter(max(16*time.Millisecond, secs(perPixel)))
		}
	})
	ui.Effect(func() {
		thick.Get()
		knob.Get()
		smoking.Get()
		active.Get()
		a.sigUI.playRev.Get()
		a.sigUI.posSig.Get()
		if !st.active && !st.held {
			st.v = pl.Position().Seconds()
		}
		el.Repaint()
	})
	return el
}

// 烟丝依次从播放头产生，向后上方漂移并放大淡出；位置仅由时间计算，无需保存跨帧状态。
const (
	smokeLife  = 1.4 // 秒
	smokeWisps = 36  // 最多同时存在的烟丝
)

// drawSmoke 按 loud（0 到 1）调整烟雾密度，shown 控制整体透明度。
func drawSmoke(p *ui.Painter, x, y float32, now time.Time, loud float32, color style.Color, shown float32) {
	t := float64(now.UnixMilli()) / 1000
	interval := smokeLife / smokeWisps
	first := math.Floor(t / interval)
	for j := range smokeWisps {
		k := first - float64(j)
		age := float32(t - k*interval)
		if age < 0 || age > smokeLife {
			continue
		}
		r := func(o float64) float32 { return lineRandom(k, o) }
		if r(5) > 0.6+0.4*loud {
			continue
		}
		f := age / smokeLife
		wx := x - age*(12+22*r(1))
		wy := y - age*(12+18*r(2)) + float32(math.Sin(float64(age)*(2.5+2*float64(r(3)))+float64(r(4))*2*math.Pi))*6*f
		size := 3 + f*(12+10*r(4))
		alpha := 0.5 * float32(math.Pow(float64(1-f), 1.4)) * shown * (0.75 + 0.5*loud)
		p.Shadow(ui.Rect{X: wx, Y: wy}, 0, 0, 0, size, size*0.45, color.Alpha(alpha))
	}
}

// tickTimes 在播放进入下一秒时只更新 posSig，不再整树重建，并在诊断模式下记录输出停顿。
func (a *app) tickTimes() {
	a.ensureSignals()
	c := ui.Current()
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
		if !a.pl.Playing() || !a.pl.Ready() {
			a.audioWall = time.Time{}
			return
		}
		pos := a.pl.Position()
		a.sigUI.posSig.Set(pos)
		if audioLogging() {
			now := time.Now()
			if a.audioWall.IsZero() || now.Sub(a.audioWall) >= 900*time.Millisecond {
				elapsed := now.Sub(a.audioWall)
				if !a.audioWall.IsZero() && audioStalled(pos-a.audioAt, elapsed) {
					fields := map[string]any{
						"advancedMilliseconds": (pos - a.audioAt).Milliseconds(),
						"elapsedMilliseconds":  elapsed.Milliseconds(),
						"positionMilliseconds": pos.Milliseconds(),
					}
					if err := audio.Err(); err != nil {
						fields["outputError"] = err.Error()
					}
					recordAudioEvent("output-stall", fields)
				}
				a.audioAt, a.audioWall = pos, now
			}
		}
		delay := time.Second - pos%time.Second + 10*time.Millisecond
		cancel = c.After(delay, schedule)
	}
	ui.Effect(func() {
		a.sigUI.playRev.Get()
		a.sigUI.playingSig.Get()
		schedule()
	})
}

// audioStalled 判断两次每秒采样之间输出位置是否明显落后于经过的时间；
// 跳转、循环和暂停造成的负值或大幅前进不算，只用于诊断。
func audioStalled(advanced, elapsed time.Duration) bool {
	if advanced < 0 || elapsed < 500*time.Millisecond {
		return false
	}
	return elapsed-advanced >= 250*time.Millisecond
}

// volumeButton 悬停展开竖直音量弹层，单击静音；滚轮在按钮或弹层上调节音量。
func (a *app) volumeButton(color style.Color) {
	a.ensureSignals()
	c := ui.Current()
	if a.volume > 0 {
		a.mutedFrom = a.volume
	}
	btnHover := ui.NewSignal(false)
	panelHover := ui.NewSignal(false)
	sliderHeld := ui.NewSignal(false)

	var closeTimer func()
	cancelClose := func() {
		if closeTimer != nil {
			closeTimer()
			closeTimer = nil
		}
	}
	ui.OnCleanup(cancelClose)

	syncOpen := func() {
		hot := btnHover.Peek() || panelHover.Peek() || sliderHeld.Peek()
		a.volumeHot = hot
		if hot {
			cancelClose()
			if !a.volumeDismissed {
				a.volumeOpen = true
				a.sigUI.volumeOpenSig.Set(true)
			}
		} else {
			cancelClose()
			closeTimer = c.After(time.Millisecond, func() {
				if !btnHover.Peek() && !panelHover.Peek() && !sliderHeld.Peek() {
					a.volumeOpen = false
					a.sigUI.volumeOpenSig.Set(false)
				}
			})
		}
	}

	b := roundButton(16, color, T("Mute")).Key("volume-btn").
		Label(func() string {
			if a.sigUI.volumeSig.Get() == 0 {
				return T("Unmute")
			}
			return T("Mute")
		}).
		OnClick(func() { a.toggleMute() }).
		OnScroll(a.scrollVolume).
		OnHover(func(in bool) {
			btnHover.Set(in)
			if !in {
				a.volumeDismissed = false
			}
			syncOpen()
		})
	b.Children(func() {
		ui.Icon(func() *ui.SVG { return volumeIcon(a.sigUI.volumeSig.Get()) }).Style(style.Width(16), style.Height(16))
	})

	pop := popoverColors(a.pal.dark)
	ui.PopoverBase(b, a.sigUI.volumeOpenSig, func(panel ui.Element) {
		panel.Key("volume-popover").Style(
			style.Width(52), style.Padding(11, 0, 12, 0),
			style.Radius(14), style.Background(pop.fill),
			style.BorderWidth(0.5), style.BorderColor(pop.edge),
			style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: -6, Color: style.RGBA(0, 0, 0, 0.28)}),
			style.Align(style.Center), style.Gap(8),
		).Label(T("Volume")).
			OnScroll(a.scrollVolume).
			OnHover(func(in bool) {
				panelHover.Set(in)
				syncOpen()
			})
		ui.Text(func() string {
			return clockPercent(a.sigUI.volumeSig.Get())
		}).Style(
			style.FontSize(11.5), style.FontWeight(500), style.Font(monoFont), style.FontFeatures("tnum"),
			style.Width(36), style.TextAlign(style.Center),
			style.TextColor(func() style.Color {
				if a.sigUI.volumeSig.Get() == 0 {
					return a.pal.accent
				}
				return a.pal.text
			}),
		)
		a.nativeVolumeSlider(pop, sliderHeld, syncOpen)
	}, ui.Placement{Side: ui.SideTop, Align: style.Center, Offset: 8})

	ui.Watch(a.sigUI.volumeOpenSig.Get, func(open, _ bool) {
		a.volumeOpen = open
		if !open && btnHover.Peek() {
			a.volumeDismissed = true
		}
	})
}

func clockPercent(v float64) string {
	return formatInt(int(v*100+0.5)) + "%"
}

func formatInt(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

type popover struct {
	fill, edge, track, knob style.Color
}

func popoverColors(dark bool) popover {
	if dark {
		return popover{fill: style.Hex("#20222b"), edge: style.RGBA(255, 255, 255, 0.14), track: style.RGBA(255, 255, 255, 0.16), knob: style.Hex("#ececec")}
	}
	return popover{fill: style.Hex("#faf9f6"), edge: style.RGBA(28, 27, 25, 0.12), track: style.RGBA(28, 27, 25, 0.12), knob: style.Hex("#ffffff")}
}

func (a *app) nativeVolumeSlider(pop popover, heldSig *ui.Signal[bool], onHeldChange func()) ui.Element {
	a.ensureSignals()
	const knob, track = 20, 4
	el := ui.SliderBase(a.sigUI.volumeSig, 0, 1, ui.SliderOptions{Orientation: ui.Vertical, Step: 0.01}).
		OnChange(func() { a.setVolume(a.sigUI.volumeSig.Peek()) }).
		Key("volume").
		Style(style.Width(knob+8), style.Height(124), style.Padding(knob/2, 0, knob/2, 0)).
		FocusRing(false).Label(T("Volume")).
		OnScroll(a.scrollVolume).
		OnPointer(func(ev ui.PointerEvent) {
			if heldSig == nil {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				heldSig.Set(true)
				if onHeldChange != nil {
					onHeldChange()
				}
			case ui.PointerRelease, ui.PointerCancel:
				heldSig.Set(false)
				if onHeldChange != nil {
					onHeldChange()
				}
			}
		})
	accent := a.pal.accent
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		v := float32(a.sigUI.volumeSig.Peek())
		top, foot := r.Y+knob/2, r.Y+r.H-knob/2
		x := r.X + (r.W-track)/2
		y := foot - (foot-top)*v
		p.Fill(ui.Rect{X: x, Y: top - track/2, W: track, H: foot - top + track}, pop.track, track/2)
		p.Fill(ui.Rect{X: x, Y: y, W: track, H: foot - y + track/2}, accent, track/2)
		k := ui.Rect{X: r.X + (r.W-knob)/2, Y: y - knob/2, W: knob, H: knob}
		p.Shadow(k, knob/2, 0, 0.5, 1.5, 0, style.RGBA(0, 0, 0, 0.3))
		p.Shadow(k, knob/2, 0, 1, 4, 0, style.RGBA(0, 0, 0, 0.12))
		fill := pop.knob
		if heldSig != nil && heldSig.Peek() {
			fill = fill.Mix(style.RGB(0, 0, 0), 0.06)
		}
		p.Fill(k, fill, knob/2)
		p.Border(k, style.RGBA(0, 0, 0, 0.08), 0.5, knob/2)
	})
	ui.Effect(func() {
		a.sigUI.volumeSig.Get()
		if heldSig != nil {
			heldSig.Get()
		}
		el.Repaint()
	})
	return el
}

const wheelVolumeStep = 0.03

// scrollVolume 向上滚动增大音量；触控板按距离，鼠标滚轮按事件固定步长，避免系统滚动行数使单格改变三分之一音量。
func (a *app) scrollVolume(ev ui.ScrollEvent) bool {
	a.setVolume(a.volume - volumeScroll(ev))
	return true
}

// volumeScroll 返回向下调节的音量变化量。
func volumeScroll(ev ui.ScrollEvent) float64 {
	if ev.Precise {
		return float64(ev.DY) / 400
	}
	switch {
	case ev.DY > 0:
		return wheelVolumeStep
	case ev.DY < 0:
		return -wheelVolumeStep
	}
	return 0
}

func volumeIcon(v float64) *ui.SVG {
	switch {
	case v == 0:
		return iconMute
	case v < 0.4:
		return iconVolumeLow
	default:
		return iconVolume
	}
}

func (a *app) muteButton(color style.Color) {
	a.ensureSignals()
	b := roundButton(16, color, T("Mute")).Key("mute").OnClick(func() {
		a.toggleMute()
	})
	b.Children(func() {
		ui.Icon(func() *ui.SVG {
			if a.sigUI.volumeSig.Get() == 0 {
				return iconMute
			}
			return iconVolume
		}).Style(style.Width(16), style.Height(16))
	})
}

func (a *app) volumeSlider(color, track style.Color, width float32) {
	a.ensureSignals()
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		a.muteButton(color)
		hot := ui.NewSignal(false)
		thick := ui.AnimateTo(func() float32 {
			if hot.Get() {
				return 5
			}
			return 4
		}, ui.Snappy)
		el := ui.SliderBase(a.sigUI.volumeSig, 0, 1).
			OnChange(func() { a.setVolume(a.sigUI.volumeSig.Peek()) }).
			Key("volume").Style(style.Width(width), style.Height(16)).FocusRing(false).Label(T("Volume")).
			OnHover(func(in bool) { hot.Set(in) })
		el.Draw(func(p *ui.Painter, r ui.Rect) {
			th := thick.Peek()
			v := float32(a.sigUI.volumeSig.Peek())
			y := r.Y + (r.H-th)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: th}, track, th/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(th, r.W*v), H: th}, color, th/2)
		})
		ui.Effect(func() {
			thick.Get()
			a.sigUI.volumeSig.Get()
			el.Repaint()
		})
	})
}

func (a *app) transport(color, dim, on style.Color, size float32) {
	a.ensureSignals()
	pl := a.pl
	ui.Row().Style(style.Gap(size*0.5), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		sh := roundButton(size*0.62, dim, T("Shuffle")).Key("shuffle").Style(
			style.TextColor(func() style.Color {
				a.sigUI.playRev.Get()
				if pl.Shuffle() {
					return on
				}
				return dim
			}),
		).OnClick(func() { pl.ToggleShuffle(); a.bumpPlayback() })
		sh.Children(func() { ui.Icon(iconShuffle).Style(style.Width(size*0.62), style.Height(size*0.62)) })

		iconButton(iconPrev, size*0.85, color, T("Previous")).Key("prev").OnClick(func() {
			pl.Prev()
		})
		playButton(func() bool {
			a.sigUI.playRev.Get()
			return a.sigUI.playingSig.Get()
		}, size*1.25, color).Key("play-pause").OnClick(func() {
			pl.TogglePlay()
		})
		iconButton(iconNext, size*0.85, color, T("Next")).Key("next").OnClick(func() {
			pl.Next()
		})

		rep := roundButton(size*0.62, dim, T("Repeat")).Key("repeat").Style(
			style.TextColor(func() style.Color {
				a.sigUI.playRev.Get()
				if pl.Repeat() != player.RepeatOff {
					return on
				}
				return dim
			}),
		).OnClick(func() { pl.CycleRepeat(); a.bumpPlayback() })
		rep.Children(func() {
			ui.Icon(func() *ui.SVG {
				a.sigUI.playRev.Get()
				if pl.Repeat() == player.RepeatOne {
					return iconRepeat1
				}
				return iconRepeat
			}).Style(style.Width(size*0.62), style.Height(size*0.62))
		})
	})
}

// playerBar 方案 C 底部悬浮液态玻璃播放胶囊：单行紧凑浮岛 + 边缘融合细进度轨，
// 零整树重建的细粒度时间与播放状态绑定。
func (a *app) playerBar() {
	a.ensureSignals()
	p := a.pal
	pl := a.pl
	a.tickTimes()

	// 底部渐进式柔和遮罩，确保滚动列表在浮岛后方柔和淡出。
	edgeColor := p.bg
	ui.Box().Key("bottom-edge").PassThrough(true).Style(
		style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(playerBarHeight+18),
		ui.GradientFill(ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: edgeColor.Alpha(0), At: 0},
				{Color: edgeColor.Alpha(0.76), At: 0.65},
				{Color: edgeColor.Alpha(0.95), At: 1},
			},
		}),
	)

	dockBg := style.RGBA(20, 21, 29, 0.96)
	dockBorder := style.RGBA(255, 255, 255, 0.14)
	dockShadow := style.RGBA(0, 0, 0, 0.56)
	if !p.dark {
		dockBg = style.RGBA(253, 252, 249, 0.96)
		dockBorder = style.RGBA(28, 27, 25, 0.11)
		dockShadow = style.RGBA(28, 27, 25, 0.18)
	}

	// 悬浮液态玻璃胶囊外层居中容器。
	ui.Row().Key("player-dock-wrap").PassThrough(true).Style(
		style.Position(style.Absolute), style.Left(16), style.Right(16), style.Bottom(16),
		style.Justify(style.Center),
	).Children(func() {
		dock := ui.Column().Key("player-dock").Style(
			style.Grow(1), style.MaxWidth(720), style.MinWidth(480), style.Height(64),
			style.Radius(20), style.Overflow(style.Clip),
			style.Background(dockBg),
			style.BorderWidth(1), style.BorderColor(dockBorder),
			style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 32, Spread: -8, Color: dockShadow}),
		)
		if a.glass {
			dock.Material(glass.Glass{Tint: dockBg, Clarity: 0.35})
		}
		dock.Children(func() {
			// 主播控行（高度 58px，预留底部 6px 给贴边进度轨）。
			ui.Row().Style(
				style.Grow(1), style.Padding(0, 14, 0, 10), style.Gap(14), style.Align(style.Center),
			).Children(func() {
				// 左侧：封面 + 歌名/歌手 + 喜欢。
				ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(160), style.Align(style.Center)).Children(func() {
					ui.Dynamic(func() {
						a.sigUI.playRev.Get()
						a.sigUI.trackKeySig.Get()
						tr := pl.Current()
						if tr == nil {
							ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
								ui.Box().Style(style.Width(42), style.Height(42), style.Radius(11), style.Background(p.hover), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
									ui.Icon(iconNote).Style(style.Width(16), style.Height(16), style.TextColor(p.faint))
								})
								ui.Text(T("Not Playing")).Style(style.FontSize(12.5), style.TextColor(p.muted))
							})
							return
						}
						info := ui.ButtonBase().Group().Key("info").Style(
							style.Gap(10), style.Align(style.Center), style.Shrink(1), style.MinWidth(0),
						).FocusRing(false).Label(T("Open Now Playing")).OnClick(func() {
							a.nowPlaying = true
							a.syncSignals()
						})
						info.Children(func() {
							mini := ui.Box().Key("mini-cover").Style(style.Width(42), style.Height(42), style.NoShrink(true)).Draw(func(_ *ui.Painter, r ui.Rect) {
								a.npFrom = r
							})
							mini.Children(func() {
								a.cover(tr.Album.ImageURL, 120, 42, 10).Style(
									style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: p.cardShade}),
								)
								ui.Box().Style(
									style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
									style.Radius(10), style.Align(style.Center), style.Justify(style.Center),
									style.Background(style.RGBA(0, 0, 0, 0.35)), style.TextColor(style.RGB(255, 255, 255)),
									style.Opacity(0), style.GroupHover(style.Opacity(1)),
								).Children(func() {
									ui.Icon(iconDown).Style(style.Width(16), style.Height(16), style.Rotate(180))
								})
							})
							ui.Column().Style(style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
								ui.Text(tr.Name).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true))
								var sub string
								color := p.muted
								switch {
								case pl.Loading():
									sub = T("Buffering…")
								case pl.Err() != "":
									sub, color = pl.Err(), p.accent
								}
								if sub == "" {
									a.artistLinks(tr, p.muted, p.text).Style(style.FontSize(11.5), style.SingleLine(true))
								} else {
									ui.Text(sub).Style(style.FontSize(11.5), style.TextColor(color), style.SingleLine(true))
								}
							})
						})
						a.likeButton(tr, 15, p.muted).Style(style.Margin(0, 0, 0, 4), style.NoShrink(true))
					})
				})

				// 中间：紧凑播放控制。
				a.transport(p.text, p.muted, p.accent, 16)

				// 右侧：等宽时间码 + 桌面歌词 / 伴侣分栏 / Now Playing 歌词 / 队列 / 音量。
				ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(170), style.Justify(style.End), style.Align(style.Center), style.Gap(2)).Children(func() {
					ui.Text(func() string {
						pos := a.sigUI.posSig.Get()
						a.sigUI.playRev.Get()
						return clock(pos) + " / " + clock(pl.Duration())
					}).Style(style.FontSize(10.5), style.Font(monoFont), style.FontFeatures("tnum"), style.TextColor(p.faint), style.Margin(0, 6, 0, 0), style.SingleLine(true))

					if desktopLyricsAvailable() {
						dl := roundButton(15, p.muted, T("Desktop Lyrics")).Key("desktop-lyrics-btn").Style(
							style.TextColor(func() style.Color {
								a.sigUI.settingsRev.Get()
								if a.settings.DesktopLyrics {
									return p.accent
								}
								return p.muted
							}),
						).OnClick(func() {
							a.setDesktopLyrics(!a.settings.DesktopLyrics)
						})
						dl.Children(func() { ui.Icon(iconDesktopLyrics).Style(style.Width(15), style.Height(15)) })
					}

					// 歌词按钮：播客单集显示节目简介，音乐打开 Now Playing 歌词。
					lyrBtn := roundButton(15, p.muted, T("Lyrics")).Key("lyrics-btn").Label(func() string {
						a.sigUI.playRev.Get()
						a.sigUI.trackKeySig.Get()
						if tr := pl.Current(); tr != nil && tr.ShowID != "" {
							return T("About This Episode")
						}
						return T("Lyrics")
					}).Style(
						style.TextColor(func() style.Color {
							if a.sigUI.nowPlayingSig.Get() || a.sigUI.companionOpenSig.Get() && a.sigUI.companionTabSig.Get() == 0 {
								return p.accent
							}
							return p.muted
						}),
					).OnClick(func() {
						if tr := pl.Current(); tr != nil {
							a.nowPlaying, a.npPane = true, a.lyricsPaneChosen()
							a.syncSignals()
						}
					})
					lyrBtn.Children(func() { ui.Icon(iconLyrics).Style(style.Width(15), style.Height(15)) })

					// 队列按钮：宽屏切换右侧伴侣分栏，或在无分栏时打开 Now Playing 队列。
					qBtn := roundButton(15, p.muted, T("Queue")).Key("queue-btn").Style(
						style.TextColor(func() style.Color {
							if a.sigUI.companionOpenSig.Get() && a.sigUI.companionTabSig.Get() == 1 {
								return p.accent
							}
							return p.muted
						}),
					).OnClick(func() {
						if tr := pl.Current(); tr != nil {
							a.nowPlaying, a.npPane = true, paneQueue
							a.syncSignals()
						}
					})
					qBtn.Children(func() { ui.Icon(iconQueue).Style(style.Width(15), style.Height(15)) })

					a.volumeButton(p.text.Alpha(0.75))
				})
			})

			// 底部内缩细进度轨（距胶囊左右圆角内缩 18px，彻底消除圆角处毛刺裁切）。
			ui.Box().Style(style.Width(style.Fill), style.Padding(0, 18, 4, 18)).Children(func() {
				a.scrubber(&a.barScrub, p.hairline, p.accent, 6, p.accent).Key("bar-scrub").Style(style.Width(style.Fill))
			})
		})
	})
}
