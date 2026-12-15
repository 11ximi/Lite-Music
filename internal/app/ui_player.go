package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/plugins/glass"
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
func (a *app) scrubber(c *ui.Context, st *scrubState, track, fill ui.Color, height float32, smoke ui.Color) ui.Element {
	pl := a.pl
	dur := pl.Duration().Seconds()
	if !st.active && !st.held {
		st.v = pl.Position().Seconds()
	}
	s := ui.SliderBase(c, &st.v, 0, max(dur, 1)).Height(height).FocusRing(false).Label(T("Progress")).Cursor(ui.CursorPointer)
	// 按下和松手事件无论指针位置都交给轨道，并继续传递到跟随指针的滑块。
	s.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			st.held = ev.Button == 0
		case ui.InputPointerUp:
			st.held = false
		}
		return false
	})
	pressed := st.held
	switch {
	case pressed:
		st.active = true
	case st.active:
		// 松手后跳转，但避开精确末尾，防止刚恢复播放就切歌。
		st.active = false
		pl.Seek(secs(min(st.v, max(0, dur-1))))
	case s.Changed():
		pl.Seek(secs(min(st.v, max(0, dur-1))))
	}
	hot := s.Hovered() || pressed
	thick := float32(4)
	if hot {
		thick = 6
	}
	thick = s.AnimateTo("thick", thick, ui.Snappy)
	knob := float32(0)
	if hot {
		knob = 1
	}
	knob = s.AnimateTo("knob", knob, ui.Snappy)
	// 暂停和拖动期间让烟雾逐渐消散。
	smoking := float32(0)
	if smoke.A > 0 && a.settings.Smoke && pl.Playing() && !pl.Loading() && !st.active {
		smoking = 1
	}
	smoking = s.AnimateTo("smoke", smoking, ui.Animation{Duration: 600 * time.Millisecond})
	active := c.WindowActive()
	s.Draw(func(p *ui.Painter, r ui.Rect) {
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
		if smoking > 0.01 {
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
			p.Shadow(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, k/2, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.3))
			p.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, fill, k/2)
		}
		switch {
		case active && smoking > 0.01 && (pl.Playing() || smoking < 1):
			// 烟雾每秒绘制 30 帧已足够平滑，相比 120 Hz 屏幕全速绘制仅需四分之一开销。
			p.After(time.Second / 30)
		case active && pl.Playing() && !st.active && dur > 0:
			// 进度填充移动一个屏幕像素后才重绘，不必每帧更新。
			perPixel := dur / float64(r.W*p.Scale())
			p.After(max(16*time.Millisecond, secs(perPixel)))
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
func drawSmoke(p *ui.Painter, x, y float32, now time.Time, loud float32, color ui.Color, shown float32) {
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
func (a *app) tickTimes(c *ui.Context) {
	if !a.pl.Playing() || !a.pl.Ready() {
		a.audioWall = time.Time{}
		return
	}
	pos := a.pl.Position()
	if audioLogging() {
		now := time.Now()
		// tickTimes 每帧都会运行，只在接近一秒时取样，否则每帧重置会永远测不到停顿。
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
	c.After(time.Second - pos%time.Second + 10*time.Millisecond)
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
func (a *app) volumeButton(c *ui.Context, color ui.Color) {
	label := T("Mute")
	if a.volume == 0 {
		label = T("Unmute")
	}
	// 绑定滑杆前保留当前正值，首次从已加载的低音量拖到零也能恢复。
	if a.volume > 0 {
		a.mutedFrom = a.volume
	}
	b := iconButton(c.Key("volume-button"), volumeIcon(a.volume), 16, color, label)
	// Popover 在 Esc 或外部点击时先关闭 open；本轮不要被上一帧的悬停状态重新打开。
	if !a.volumeOpen && a.volumeHot {
		a.volumeDismissed = true
		a.volumeHot = false
	}
	if !b.Hovered() {
		a.volumeDismissed = false
	}
	a.volumeOpen = !a.volumeDismissed && (b.Hovered() || a.volumeOpen && a.volumeHot)
	if b.Clicked() {
		a.toggleMute()
	}
	b.HandleInput(func(ev ui.InputEvent) bool { return a.scrollVolume(ev) })
	pop := popoverColors(a.pal.dark)
	sliderActive := false
	panel := ui.PopoverBase(c.Key("volume-popover"), b, &a.volumeOpen, func(panel ui.Element) {
		panel.AttachTo(b, ui.AnchorTop, ui.AnchorBottom).Width(52).Padding(11, 0, 12, 0).
			Radius(12).Background(pop.fill).Border(0.5, pop.edge).Shadow(0, 10, 28, -6, ui.RGBA(0, 0, 0, 0.28)).
			AlignItems(ui.Center).Gap(8).Label(T("Volume"))
		tone := a.pal.text
		if a.volume == 0 {
			tone = a.pal.accent
		}
		ui.Textf(c, "%d%%", int(a.volume*100+0.5)).FontSize(12).FontWeight(500).FontFeatures("tnum").
			TextColor(tone).Width(36).TextAlign(ui.Center)
		slider := a.nativeVolumeSlider(c, pop)
		_, held := slider.PressedButton()
		sliderActive = held
	})
	if panel != (ui.Element{}) {
		// 滚轮落在百分比或留白上时也调整音量，不穿透去滚动后方内容。
		panel.HandleInput(func(ev ui.InputEvent) bool { return a.scrollVolume(ev) })
	}
	a.volumeHot = b.Hovered() || sliderActive || panel.Hovered()
	if panel.Dismissed() {
		a.volumeDismissed = true
		a.volumeHot = false
	}
	// 指针移出后只靠悬停变化可能不会再请求一帧；补一帧完成收起。
	if a.volumeOpen && !a.volumeHot {
		c.After(time.Millisecond)
	}
}

type popover struct {
	fill, edge, track, knob ui.Color
}

func popoverColors(dark bool) popover {
	if dark {
		return popover{fill: ui.Hex("#2b2b2e"), edge: ui.RGBA(255, 255, 255, 0.14), track: ui.RGBA(255, 255, 255, 0.16), knob: ui.Hex("#ececec")}
	}
	return popover{fill: ui.Hex("#f6f6f6"), edge: ui.RGBA(0, 0, 0, 0.12), track: ui.RGBA(0, 0, 0, 0.12), knob: ui.Hex("#ffffff")}
}

func (a *app) nativeVolumeSlider(c *ui.Context, pop popover) ui.Element {
	const knob, track = 20, 4
	s := ui.SliderBase(c.Key("volume"), &a.volume, 0, 1).Vertical().Size(knob+8, 124).PaddingY(knob / 2).
		Step(0.01).FocusRing(false).Label(T("Volume"))
	if s.Changed() {
		a.setVolume(a.volume)
	}
	s.HandleInput(func(ev ui.InputEvent) bool { return a.scrollVolume(ev) })
	pressed := s.Pressed()
	v := float32(a.volume)
	accent := a.pal.accent
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		top, foot := r.Y+knob/2, r.Y+r.H-knob/2
		x := r.X + (r.W-track)/2
		y := foot - (foot-top)*v
		p.Fill(ui.Rect{X: x, Y: top - track/2, W: track, H: foot - top + track}, pop.track, track/2)
		p.Fill(ui.Rect{X: x, Y: y, W: track, H: foot - y + track/2}, accent, track/2)
		k := ui.Rect{X: r.X + (r.W-knob)/2, Y: y - knob/2, W: knob, H: knob}
		p.Shadow(k, knob/2, 0, 0.5, 1.5, 0, ui.RGBA(0, 0, 0, 0.3))
		p.Shadow(k, knob/2, 0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.12))
		fill := pop.knob
		if pressed {
			fill = fill.Mix(ui.RGB(0, 0, 0), 0.06)
		}
		p.Fill(k, fill, knob/2)
		p.Stroke(k, ui.RGBA(0, 0, 0, 0.08), knob/2, 0.5)
	})
	return s
}

const wheelVolumeStep = 0.03

// scrollVolume 向上滚动增大音量；触控板按距离，鼠标滚轮按事件固定步长，避免系统滚动行数使单格改变三分之一音量。
func (a *app) scrollVolume(ev ui.InputEvent) bool {
	if ev.Kind != ui.InputScroll {
		return false
	}
	a.setVolume(a.volume - volumeScroll(ev))
	return true
}

// volumeScroll 返回向下调节的音量变化量。
func volumeScroll(ev ui.InputEvent) float64 {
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

func (a *app) muteButton(c *ui.Context, color ui.Color) {
	icon := iconVolume
	if a.volume == 0 {
		icon = iconMute
	}
	if iconButton(c.Key("mute"), icon, 16, color, T("Mute")).Clicked() {
		a.toggleMute()
	}
}

func (a *app) volumeSlider(c *ui.Context, color, track ui.Color, width float32) {
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		a.muteButton(c, color)
		s := ui.SliderBase(c.Key("volume"), &a.volume, 0, 1).Width(width).Height(16).FocusRing(false).Label(T("Volume"))
		if s.Changed() {
			a.setVolume(a.volume)
		}
		hot := s.Hovered() || s.Pressed()
		thick := float32(4)
		if hot {
			thick = 5
		}
		thick = s.AnimateTo("thick", thick, ui.Snappy)
		v := float32(a.volume)
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + (r.H-thick)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(thick, r.W*v), H: thick}, color, thick/2)
		})
	})
}

func (a *app) transport(c *ui.Context, color, dim, on ui.Color, size float32) {
	pl := a.pl
	ui.Row(c).Gap(size * 0.5).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		shuffle := dim
		if pl.Shuffle() {
			shuffle = on
		}
		if iconButton(c.Key("shuffle"), iconShuffle, size*0.62, shuffle, T("Shuffle")).Clicked() {
			pl.ToggleShuffle()
		}
		if iconButton(c.Key("prev"), iconPrev, size*0.85, color, T("Previous")).Clicked() {
			pl.Prev()
		}
		if playButton(c.Key("play"), pl.Playing(), size*1.25, color).Clicked() {
			pl.TogglePlay()
		}
		if iconButton(c.Key("next"), iconNext, size*0.85, color, T("Next")).Clicked() {
			pl.Next()
		}
		repeat, ricon := dim, iconRepeat
		switch pl.Repeat() {
		case player.RepeatAll:
			repeat = on
		case player.RepeatOne:
			repeat, ricon = on, iconRepeat1
		}
		if iconButton(c.Key("repeat"), ricon, size*0.62, repeat, T("Repeat")).Clicked() {
			pl.CycleRepeat()
		}
	})
}

// playerBar 在内容底部显示曲目信息、控制、进度和音量。
func (a *app) playerBar(c *ui.Context) {
	p := a.pal
	pl := a.pl
	tr := pl.Current()
	a.tickTimes(c)
	// 底层有内容时显示磨砂边缘及顶部细线。
	edge := ui.Box(c.Key("bottom-edge")).Absolute().Left(0).Right(0).Bottom(0).Height(playerBarHeight).
		Material(glass.ScrollEdge{Hard: true, Bottom: true, Background: a.settings.edgeBackground(c, p.bg)})
	edge.Opacity(edgeShown(edge, a.underBottom))
	// 控制区保持居中，两侧平分剩余空间；窄屏中控制区可缩到 140 逻辑像素，歌曲区仍保留封面、部分标题和心形按钮。
	const controls = 4*32 + 3*4 // 桌面歌词、歌词、队列和扬声器
	ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Height(playerBarHeight).PaddingX(20).Gap(20).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).Basis(0).MinWidth(150).Children(func() {
			if tr == nil {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(48, 48).Radius(8).Background(p.hover).Center().Children(func() {
						ui.Icon(c, iconNote).Size(18, 18).TextColor(p.faint)
					})
					ui.Text(c, T("Not Playing")).FontSize(13).TextColor(p.muted)
				})
				return
			}
			info := ui.ButtonBase(c.Key("info")).Gap(12).AlignItems(ui.Center).FocusRing(false).Shrink(1).MinWidth(0).Label(T("Open Now Playing"))
			hovered := info.Hovered()
			info.Children(func() {
				// 播放页从封面展开时，播放器隐藏自己的封面。
				mini := ui.Box(c.Key("mini-cover")).Size(48, 48).Shrink(0)
				if b := mini.LayoutBounds(); b.W > 0 {
					a.npFrom = b
				}
				if a.npT > 0 && !a.npStill {
					mini.Opacity(0)
				}
				mini.Children(func() {
					a.cover(c, tr.Album.ImageURL, 120, 48, npFromRadius).Shadow(0, 2, 8, 0, p.cardShade)
					if hovered {
						ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(8).Center().
							Background(ui.RGBA(0, 0, 0, 0.35)).TextColor(ui.RGB(255, 255, 255)).Children(func() {
							ui.Icon(c, iconDown).Size(18, 18).Rotate(180)
						})
					}
				})
				ui.Column(c).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, tr.Name).FontSize(13.5).FontWeight(600).SingleLine()
					// 等待原因替代歌手名显示。
					var sub string
					color := p.muted
					switch {
					case pl.Loading():
						sub = T("Buffering…")
					case pl.Err() != "":
						sub, color = pl.Err(), p.accent
					}
					if sub == "" {
						a.artistLinks(c, tr, p.muted, p.text).FontSize(12).SingleLine()
					} else {
						ui.Text(c, sub).FontSize(12).TextColor(color).SingleLine()
					}
				})
			})
			if info.Clicked() {
				a.nowPlaying = true
			}
			a.likeButton(c.Key("like"), tr, 16, p.muted).Margin(0, 0, 0, 4).Shrink(0)
		})

		ui.Column(c).Width(440).Shrink(1).MinWidth(300).Gap(0).AlignItems(ui.Stretch).Children(func() {
			a.transport(c, p.text, p.muted, p.accent, 18)
			ui.Row(c).Gap(10).AlignItems(ui.Center).Margin(-4, 0, 0, 0).Children(func() {
				ui.Text(c, clock(pl.Position())).FontSize(10.5).FontFeatures("tnum").TextColor(p.faint).Width(34).TextAlign(ui.End)
				a.scrubber(c.Key("bar-scrub"), &a.barScrub, p.press, p.text.Alpha(0.75), 14, p.accent).Grow(1)
				ui.Text(c, clock(pl.Duration())).FontSize(10.5).FontFeatures("tnum").TextColor(p.faint).Width(34)
			})
		})

		ui.Row(c).Grow(1).Basis(0).MinWidth(controls).Justify(ui.End).AlignItems(ui.Center).Gap(4).Children(func() {
			// 桌面歌词入口放在播放栏，不必先打开设置。
			if desktopLyricsAvailable() {
				desktopLyrics := p.muted
				if a.settings.DesktopLyrics {
					desktopLyrics = p.accent
				}
				if iconButton(c.Key("desktop-lyrics"), iconDesktopLyrics, 16, desktopLyrics, T("Desktop Lyrics")).Clicked() {
					a.setDesktopLyrics(!a.settings.DesktopLyrics)
				}
			}
			lyr := p.muted
			if a.nowPlaying {
				lyr = p.accent
			}
			label := T("Lyrics")
			if tr != nil && tr.ShowID != "" {
				label = T("About This Episode")
			}
			if iconButton(c.Key("lyrics"), iconLyrics, 16, lyr, label).Clicked() && tr != nil {
				a.nowPlaying, a.npPane = true, a.lyricsPaneChosen()
			}
			if iconButton(c.Key("queue"), iconQueue, 16, p.muted, T("Queue")).Clicked() && tr != nil {
				a.nowPlaying, a.npPane = true, paneQueue
			}
			a.volumeButton(c, p.text.Alpha(0.75))
		})
	})
}
