package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/player"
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
func (a *app) scrubber(st *scrubState, track, fill style.Color, height float32, smoke style.Color, bottomBar ...bool) ui.Element {
	c := ui.Current()
	bar := len(bottomBar) > 0 && bottomBar[0]
	pl := a.pl
	initVal := st.v
	if !st.active && !st.held {
		initVal = pl.Position().Seconds()
		st.v = initVal
	}
	valSig := ui.NewSignal(initVal)
	hovered := ui.NewSignal(false)
	held := ui.NewSignal(st.held)
	active := ui.NewSignal(st.active)

	s := ui.SliderBase(valSig, 0.0, func() float64 {
		a.watchPlay()
		return max(pl.Duration().Seconds(), 1)
	}).Style(style.Height(height), style.Cursor(style.CursorPointer)).FocusRing(false).Label(T("Progress"))

	if bar {
		s.FocusRing(true).FocusRingOffset(0).Style(style.Padding(0, 6))
	}
	s.OnHover(hovered.Set)
	// 按下和松手事件无论指针位置都交给轨道，并继续传递到跟随指针的滑块。
	s.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				st.held = true
				st.active = true
				held.Set(true)
				active.Set(true)
			}
		case ui.PointerRelease:
			if st.held {
				st.held = false
				held.Set(false)
				if st.active {
					// 松手后跳转，但避开精确末尾，防止刚恢复播放就切歌。
					st.active = false
					active.Set(false)
					st.v = valSig.Peek()
					dur := pl.Duration().Seconds()
					pl.Seek(secs(min(st.v, max(0, dur-1))))
					a.playChanged()
				}
			}
		case ui.PointerCancel:
			st.held = false
			st.active = false
			held.Set(false)
			active.Set(false)
		}
	})
	s.OnChange(func() {
		st.v = valSig.Peek()
		if !st.held {
			dur := pl.Duration().Seconds()
			pl.Seek(secs(min(st.v, max(0, dur-1))))
			a.playChanged()
		}
		s.Repaint()
	})

	thickAnim := ui.AnimateTo(func() float32 {
		if hovered.Get() || held.Get() || bar && s.FocusVisible() {
			return 6
		}
		return 4
	}, ui.Snappy)
	knobAnim := ui.AnimateTo(func() float32 {
		if hovered.Get() || held.Get() || bar && s.FocusVisible() {
			return 1
		}
		return 0
	}, ui.Snappy)
	// 暂停和拖动期间让烟雾逐渐消散。
	smokeAnim := ui.AnimateTo(func() float32 {
		a.watchPlay()
		a.watchModel()
		if smoke.A > 0 && a.settings.Smoke && pl.Playing() && !pl.Loading() && !active.Get() && (!bar || c.WindowActive().Get() && !c.Preferences().ReduceMotion) {
			return 1
		}
		return 0
	}, ui.Animation{Duration: func() time.Duration {
		if bar {
			return 120 * time.Millisecond
		}
		return 600 * time.Millisecond
	}()})

	winActive := c.WindowActive()
	ui.Watch(func() float64 {
		a.watchPlay()
		if active.Get() || held.Get() {
			return st.v
		}
		return pl.Position().Seconds()
	}, func(pos, _ float64) {
		if !st.active && !st.held {
			st.v = pos
			valSig.Set(pos)
		}
	})
	ui.Effect(func() {
		a.watchPlay()
		a.watchModel()
		thickAnim.Get()
		knobAnim.Get()
		smokeAnim.Get()
		winActive.Get()
		s.Repaint()
	})

	s.Draw(func(p *ui.Painter, r ui.Rect) {
		if bar {
			r.X += 6
			r.W = max(0, r.W-12)
		}
		dur := pl.Duration().Seconds()
		thick := thickAnim.Peek()
		knob := knobAnim.Peek()
		smoking := smokeAnim.Peek()
		isWinActive := winActive.Peek()
		at := st.v
		if !st.active {
			at = pl.Position().Seconds()
		}
		frac := float32(0)
		if dur > 0 {
			frac = float32(min(1, max(0, at/dur)))
		}
		y := r.Y + (r.H-thick)/2
		head, cy := r.X+r.W*frac, r.Y+r.H/2
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
		// 已下载部分使用稍浅颜色。
		if got, ok := pl.Downloaded(); ok && float32(got) < 1 {
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * float32(got), H: thick}, track, thick/2)
		}
		played := ui.Rect{X: r.X, Y: y, W: max(thick, head-r.X), H: thick}
		if bar && smoking > 0.01 {
			p.Fill(played, fill, thick/2)
			p.Clip(ui.Rect{X: r.X - 6, Y: r.Y, W: r.W + 12, H: r.H}, 0, func() { drawBarSmoke(p, head, cy, smoke, smoking, float32(a.volume)) })
		} else if smoking > 0.01 {
			p.FillGradient(played, ui.LinearGradient{Angle: 90, Oklab: true,
				From: fill.Mix(smoke, smoking).Alpha(0.3), To: fill.Mix(smoke, 0.8*smoking)}, thick/2)
			lv, live := pl.Levels()
			st.level.step(p.Now(), lv, live)
			bass := st.level.group(0, 6)
			drawSmoke(p, head, cy, p.Now(), bass, smoke, smoking)
			// 头部光晕随低音增强。
			glow := 9 + 8*bass
			p.Shadow(ui.Rect{X: head, Y: cy}, 0, 0, 0, glow, 2.5+2.5*bass, smoke.Alpha(0.95*smoking))
			core := thick * (1 + 0.25*bass)
			p.Fill(ui.Rect{X: head - core/2, Y: cy - core/2, W: core, H: core}, white.Mix(smoke, 0.15).Alpha(smoking), core/2)
		} else {
			p.Fill(played, fill, thick/2)
		}
		if knob > 0.01 {
			k := 12 * knob
			if !bar {
				p.Shadow(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, k/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.3))
			}
			p.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, fill, k/2)
		}
		switch {
		case isWinActive && smoking > 0.01 && (pl.Playing() || smoking < 1):
			// 烟雾每秒绘制 30 帧已足够平滑，相比 120 Hz 屏幕全速绘制仅需四分之一开销。
			p.RepaintAfter(time.Second / 30)
		case isWinActive && pl.Playing() && !st.active && dur > 0:
			// 进度填充移动一个屏幕像素后才重绘，不必每帧更新。
			perPixel := dur / float64(r.W*p.Scale())
			p.RepaintAfter(max(16*time.Millisecond, secs(perPixel)))
		}
	})
	return s
}

// 烟丝依次从播放头产生，向后上方漂移并放大淡出；位置仅由时间计算，无需保存跨帧状态。
const (
	smokeLife  = 1.4 // 秒
	smokeWisps = 36  // 最多立即调整的音量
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
		// 每缕烟有独立漂移、上升、卷曲和生长参数，安静时减少数量。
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

// tickTimes 在播放进入下一秒时刷新时间显示，并在诊断模式下记录输出停顿。
func (a *app) tickTimes() {
	c := ui.Current()
	tick := ui.NewSignal(uint64(0))
	var cancel func()
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	ui.OnCleanup(stop)
	ui.Effect(func() {
		a.watchPlay()
		tick.Get()
		visible := a.watchVisible()
		active := c.WindowActive().Get()
		stop()
		if !a.pl.Playing() || !a.pl.Ready() || !active || !visible {
			a.audioWall = time.Time{}
			return
		}
		pos := a.pl.Position()
		if audioLogging() {
			now := time.Now()
			// 只在接近一秒时取样，否则频繁重置会永远测不到停顿。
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
		cancel = c.After(time.Second-pos%time.Second+10*time.Millisecond, func() {
			cancel = nil
			tick.Set(tick.Peek() + 1)
			a.clockChanged()
		})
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
	c := ui.Current()
	// 绑定滑杆前保留当前正值，首次从已加载的低音量拖到零也能恢复。
	if a.volume > 0 {
		a.mutedFrom = a.volume
	}

	openSig := ui.NewSignal(a.volumeOpen)
	btnHovered := ui.NewSignal(false)
	panelHovered := ui.NewSignal(false)
	buttonFocused := ui.NewSignal(false)
	panelFocused := ui.NewSignal(false)
	sliderHeld := ui.NewSignal(false)
	var closeCancel func()
	cancelClose := func() {
		if closeCancel != nil {
			closeCancel()
			closeCancel = nil
		}
	}
	ui.OnCleanup(cancelClose)

	updateHover := func() {
		hot := btnHovered.Peek() || panelHovered.Peek() || sliderHeld.Peek() || buttonFocused.Peek() || panelFocused.Peek()
		a.volumeHot = hot
		if hot {
			cancelClose()
			if !a.volumeDismissed && (btnHovered.Peek() || buttonFocused.Peek() || openSig.Peek()) {
				a.volumeOpen = true
				openSig.Set(true)
			}
			return
		}
		if openSig.Peek() && closeCancel == nil {
			closeCancel = c.After(time.Millisecond, func() {
				closeCancel = nil
				if !btnHovered.Peek() && !panelHovered.Peek() && !sliderHeld.Peek() && !buttonFocused.Peek() && !panelFocused.Peek() {
					a.volumeOpen = false
					a.volumeHot = false
					openSig.Set(false)
				}
			})
		}
	}

	// Popover 在 Esc 或外部点击时关闭 openSig；本轮不要被悬停状态立刻重新打开。
	ui.Watch(openSig.Get, func(open, wasOpen bool) {
		if !open && wasOpen {
			cancelClose()
			a.volumeOpen = false
			a.volumeHot = false
			panelHovered.Set(false)
			panelFocused.Set(false)
			sliderHeld.Set(false)
			// Focus returns after the panel is disposed. Suppress that synthetic
			// transition too; only a new anchor hover/focus cycle can reopen it.
			a.volumeDismissed = true
		}
	})

	label := func() string {
		a.watchPlay()
		a.watchModel()
		if a.volume == 0 {
			return T("Unmute")
		}
		return T("Mute")
	}
	b := a.barButton(nil, T("Mute"), 28, func() bool { a.watchModel(); return a.volume == 0 }).Key("volume-button").Label(label).Tooltip(label)
	b.Children(func() {
		ui.DynamicOn(func() *ui.SVG {
			a.watchPlay()
			a.watchModel()
			return volumeIcon(a.volume)
		}, func(ic *ui.SVG) {
			ui.Icon(ic).Style(style.Width(14), style.Height(14))
		})
	})
	b.OnHover(func(in bool) {
		if !buttonFocused.Peek() {
			a.volumeDismissed = false
		}
		btnHovered.Set(in)
		updateHover()
	})
	ui.Watch(b.FocusVisible, func(on, _ bool) {
		if !on && !openSig.Peek() && !btnHovered.Peek() {
			a.volumeDismissed = false
		}
		buttonFocused.Set(on)
		updateHover()
	})
	b.OnClick(func() {
		a.toggleMute()
		a.playChanged()
		a.modelChanged()
	})
	b.OnScroll(func(ev ui.ScrollEvent) bool { return a.scrollVolume(ev) })

	ui.PopoverBase(b, openSig, func(panel ui.Element) {
		pop := popoverColorsFrom(a.pal)
		panel.Key("volume-popover").Style(
			style.Direction(style.Vertical),
			style.Width(func() float32 { return max(64, float32(math.Ceil(float64(40*textScaleNow(c))))+24) }),
			style.Padding(12, 0),
			style.Radius(uiPanelRadius),
			style.Background(pop.fill),
			style.BorderWidth(1),
			style.BorderColor(pop.edge),
			style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: -6, Color: a.pal.cardShade}),
			style.Align(style.Center),
			style.Gap(8),
		).Label(T("Volume"))
		panel.MaterialFunc(a.floatingGlassMaterial(c, func() palette { return a.uiPalette(c) }))
		ui.Watch(panel.FocusWithin, func(on, _ bool) { panelFocused.Set(on); updateHover() })
		// The pointer-only bridge spans the placement gap without changing panel geometry.
		ui.Box().Style(style.Position(style.Absolute), style.Bottom(-8), style.Left(0), style.Right(0), style.Height(8)).OnHover(func(on bool) { panelHovered.Set(on); updateHover() })
		panel.OnHover(func(in bool) {
			panelHovered.Set(in)
			updateHover()
		})
		// 滚轮落在百分比或留白上时也调整音量，不穿透去滚动后方内容。
		panel.OnScroll(func(ev ui.ScrollEvent) bool { return a.scrollVolume(ev) })
		ui.Text(func() string {
			a.watchPlay()
			a.watchModel()
			return fmt.Sprintf("%d%%", int(a.volume*100+0.5))
		}).Style(
			style.FontSize(libraryTextSize(12)), style.LineHeight(1.25), style.FontWeight(500), style.FontFeatures("tnum"),
			style.TextColor(func() style.Color {
				a.watchPlay()
				a.watchModel()
				if a.volume == 0 {
					return a.pal.accent
				}
				return a.pal.text
			}),
			style.Width(libraryTextSize(40)), style.TextAlign(style.Center),
		)
		slider := a.nativeVolumeSlider(pop)
		slider.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					sliderHeld.Set(true)
					updateHover()
				}
			case ui.PointerRelease, ui.PointerCancel:
				sliderHeld.Set(false)
				updateHover()
			}
		})
	}, ui.Placement{Side: ui.SideTop, Align: style.Center, Offset: 8, EdgeMargin: 8})
}

func (a *app) nativeVolumeSlider(pop popover) ui.Element {
	const knob, track = 20, 4
	volSig := ui.NewSignal(a.volume)
	pressed := ui.NewSignal(false)
	s := ui.SliderBase(volSig, 0.0, 1.0, ui.SliderOptions{Orientation: ui.Vertical, Step: 0.01}).
		Key("volume").
		Style(style.Width(32), style.Height(124), style.Padding(knob/2, 0, knob/2, 0)).
		Label(T("Volume"))
	s.OnChange(func() {
		a.setVolume(volSig.Peek())
		a.playChanged()
		a.modelChanged()
	})
	s.OnScroll(func(ev ui.ScrollEvent) bool { return a.scrollVolume(ev) })
	s.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				pressed.Set(true)
			}
		case ui.PointerRelease, ui.PointerCancel:
			pressed.Set(false)
		}
	})
	ui.Watch(func() float64 {
		a.watchPlay()
		a.watchModel()
		return a.volume
	}, func(v, _ float64) {
		if volSig.Peek() != v {
			volSig.Set(v)
		}
		s.Repaint()
	})
	ui.Effect(func() {
		volSig.Get()
		pressed.Get()
		s.Repaint()
	})
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		v := float32(a.volume)
		accent := a.pal.accent
		top, foot := r.Y+knob/2, r.Y+r.H-knob/2
		x := r.X + (r.W-track)/2
		y := foot - (foot-top)*v
		p.Fill(ui.Rect{X: x, Y: top - track/2, W: track, H: foot - top + track}, pop.track, track/2)
		p.Fill(ui.Rect{X: x, Y: y, W: track, H: foot - y + track/2}, accent, track/2)
		k := ui.Rect{X: r.X + (r.W-knob)/2, Y: y - knob/2, W: knob, H: knob}
		fill := pop.knob
		if pressed.Peek() {
			fill = a.pal.press
		}
		p.Fill(k, fill, knob/2)
		p.Border(k, pop.edge, 1, knob/2)
	})
	return s
}

const wheelVolumeStep = 0.03

// scrollVolume 向上滚动增大音量；触控板按距离，鼠标滚轮按事件固定步长，避免系统滚动行数使单格改变三分之一音量。
func (a *app) scrollVolume(ev ui.ScrollEvent) bool {
	a.setVolume(a.volume - volumeScroll(ev))
	a.playChanged()
	a.modelChanged()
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
		return iconMute()
	case v < 0.4:
		return iconVolumeLow()
	default:
		return iconVolume()
	}
}

func (a *app) muteButton(color style.Color) {
	b := roundButton(16, color, T("Mute")).Key("mute")
	b.Children(func() {
		ui.DynamicOn(func() *ui.SVG {
			a.watchPlay()
			a.watchModel()
			if a.volume == 0 {
				return iconMute()
			}
			return iconVolume()
		}, func(ic *ui.SVG) {
			ui.Icon(ic).Style(style.Width(16), style.Height(16))
		})
	})
	b.OnClick(func() {
		a.toggleMute()
		a.playChanged()
		a.modelChanged()
	})
}

func (a *app) volumeSlider(color, track style.Color, width float32) {
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		a.muteButton(color)
		volSig := ui.NewSignal(a.volume)
		hovered := ui.NewSignal(false)
		pressed := ui.NewSignal(false)
		s := ui.SliderBase(volSig, 0.0, 1.0).Key("volume").Style(style.Width(width), style.Height(16)).FocusRing(false).Label(T("Volume"))
		s.OnChange(func() {
			a.setVolume(volSig.Peek())
			a.playChanged()
			a.modelChanged()
		})
		s.OnHover(hovered.Set)
		s.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					pressed.Set(true)
				}
			case ui.PointerRelease, ui.PointerCancel:
				pressed.Set(false)
			}
		})
		s.OnScroll(func(ev ui.ScrollEvent) bool { return a.scrollVolume(ev) })
		thickAnim := ui.AnimateTo(func() float32 {
			if hovered.Get() || pressed.Get() {
				return 5
			}
			return 4
		}, ui.Snappy)
		ui.Watch(func() float64 {
			a.watchPlay()
			a.watchModel()
			return a.volume
		}, func(v, _ float64) {
			if volSig.Peek() != v {
				volSig.Set(v)
			}
			s.Repaint()
		})
		ui.Effect(func() {
			volSig.Get()
			thickAnim.Get()
			s.Repaint()
		})
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			thick := thickAnim.Peek()
			v := float32(a.volume)
			y := r.Y + (r.H-thick)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(thick, r.W*v), H: thick}, color, thick/2)
		})
	})
}

func (a *app) transport(color, dim, on style.Color, size float32) {
	pl := a.pl
	ui.Row().Style(style.Gap(size*0.5), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		bShuffle := roundButton(size*0.62, dim, T("Shuffle")).Key("shuffle").Style(
			style.TextColor(func() style.Color {
				a.watchPlay()
				if pl.Shuffle() {
					return on
				}
				return dim
			}),
		)
		bShuffle.Children(func() { ui.Icon(iconShuffle).Style(style.Width(size*0.62), style.Height(size*0.62)) })
		bShuffle.OnClick(func() {
			pl.ToggleShuffle()
		})

		iconButton(iconPrev, size*0.85, color, T("Previous")).Key("prev").OnClick(func() {
			pl.Prev()
		})

		bPlay := roundButton(size*1.25, color, T("Play/Pause")).Key("play-pause")
		bPlay.Children(func() {
			playPauseReactive(func() bool {
				a.watchPlay()
				return pl.Playing()
			}, size*1.25)
		})
		bPlay.OnClick(func() {
			pl.TogglePlay()
		})

		iconButton(iconNext, size*0.85, color, T("Next")).Key("next").OnClick(func() {
			pl.Next()
		})

		bRepeat := roundButton(size*0.62, dim, T("Repeat")).Key("repeat").Style(
			style.TextColor(func() style.Color {
				a.watchPlay()
				switch pl.Repeat() {
				case player.RepeatAll, player.RepeatOne:
					return on
				default:
					return dim
				}
			}),
		)
		bRepeat.Children(func() {
			ui.DynamicOn(func() *ui.SVG {
				a.watchPlay()
				if pl.Repeat() == player.RepeatOne {
					return iconRepeat1()
				}
				return iconRepeat()
			}, func(ic *ui.SVG) {
				ui.Icon(ic).Style(style.Width(size*0.62), style.Height(size*0.62))
			})
		})
		bRepeat.OnClick(func() {
			pl.CycleRepeat()
		})
	})
}
