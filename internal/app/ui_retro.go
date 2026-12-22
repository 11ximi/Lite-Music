package app

import (
	"math"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 播放页可用唱盘或磁带代替封面，并保留倾斜、拖动和甩动手势。
// 旋转完全由播放位置决定，暂停即停，跳转即同步；动画只请求绘制，不重建视图。
var playerStyles = []struct{ id, label string }{
	{"", N("Cover")},
	{"vinyl", N("Vinyl")},
	{"cassette", N("Cassette")},
}

// retroFrameRate 限制旋转部件绘制频率，无需跟随屏幕刷新率。
const retroFrameRate = 30

// 转速以每秒播放时间对应的角度计，唱片为每分钟 33⅓ 转，卷轴使用近似观感速度。
const (
	vinylTurn = 200
	reelTurn  = 150
)

// retroPlayer 按 style 绘制曲目，art 提供封面，tint 提供主色。
func (a *app) retroPlayer(style string, tr *music.Track, art *artwork, size float32, tint mygostyle.Color) {
	switch style {
	case "cassette":
		a.cassette(tr, art, size, tint)
	default:
		a.turntable(art, size, tint)
	}
}

// spinning 按播放位置计算角度，播放中请求下一次绘制，减少动态效果时保持静止。
func (a *app) spinning(p *ui.Painter, speed float64, active bool) float32 {
	if p.Preferences().ReduceMotion {
		return 0
	}
	if active && a.pl.Playing() {
		p.AnimationFrameRate(retroFrameRate)
	}
	return float32(math.Mod(a.pl.Position().Seconds()*speed, 360))
}

// progress 返回 0 到 1 的播放进度。
func (a *app) progress() float32 {
	d := a.pl.Duration()
	if d <= 0 {
		return 0
	}
	return clamp01(float32(a.pl.Position().Seconds() / d.Seconds()))
}

// circle 返回指定圆的外接正方形，供填充或描边。
func circle(x, y, r float32) ui.Rect { return ui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r} }

var black = mygostyle.RGB(0, 0, 0)

// turntable 以封面作为唱片标签，唱臂随进度靠近中心，暂停后抬起回到支架。
func (a *app) turntable(art *artwork, size float32, tint mygostyle.Color) {
	pl := a.pl
	bmp := bitmap(art)
	parts := retroBitmaps()
	armAnim := ui.AnimateTo(func() float32 {
		a.watchPlay()
		if pl.Playing() {
			return 1
		}
		return 0
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 900 * time.Millisecond, Bounce: 0.08}})
	active := ui.Current().WindowActive()
	deck := ui.Box().Key("turntable").Style(
		mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill),
		mygostyle.Radius(func() float32 { return a.npRadius(16, size) }),
		mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 30, Blur: 60, Spread: -12, Color: mygostyle.RGBA(0, 0, 0, 0.6)}),
	)
	ui.Effect(func() {
		a.watchModel()
		a.watchPlay()
		armAnim.Get()
		active.Get()
		deck.Repaint()
	})
	deck.Draw(func(p *ui.Painter, r ui.Rect) {
		on := armAnim.Peek()
		s := r.W
		p.Image(parts.deck, r, ui.FillBox)
		cx, cy := r.X+deckCX*s, r.Y+deckCY*s

		// 标签随唱片一起旋转。
		lr := deckRecord * deckLabel * s
		spin := a.spinning(p, vinylTurn, active.Peek())
		p.Transform(ui.Rotation(spin).Around(cx, cy), func() {
			p.Clip(circle(cx, cy, lr), lr, func() {
				p.Fill(circle(cx, cy, lr), tint, lr)
				if bmp != nil {
					p.Image(bmp, circle(cx, cy, lr), ui.Cover)
				} else {
					// 无封面标签用色带表现旋转。
					p.Fill(ui.Rect{X: cx - lr, Y: cy - lr*0.16, W: 2 * lr, H: lr * 0.32}, white.Alpha(0.22), 0)
				}
			})
		})
		// 纸面接受左上光照，边沿略沉入黑胶。
		p.FillGradient(circle(cx, cy, lr), ui.LinearGradient{Angle: 135, From: white.Alpha(0.12), To: black.Alpha(0.18)}, lr)
		p.FillRadialGradient(circle(cx, cy, lr), ui.RadialGradient{Stops: []ui.GradientStop{
			{Color: black.Alpha(0), At: 0}, {Color: black.Alpha(0), At: 0.82}, {Color: black.Alpha(0.35), At: 1},
		}}, lr)
		sp := 0.011 * s
		p.FillRadialGradient(circle(cx+sp*0.4, cy+sp*0.6, sp*1.6), ui.RadialGradient{Stops: []ui.GradientStop{
			{Color: black.Alpha(0.5), At: 0}, {Color: black.Alpha(0), At: 1},
		}}, sp*1.6)
		p.FillRadialGradient(circle(cx, cy, sp), ui.RadialGradient{Center: ui.Point{X: 0.35, Y: 0.3}, Stops: []ui.GradientStop{
			{Color: mygostyle.Hex("#ffffff"), At: 0}, {Color: mygostyle.Hex("#a5a5ac"), At: 0.45}, {Color: mygostyle.Hex("#34343a"), At: 1},
		}}, sp)

		// 播放时点亮频闪灯。
		lamp := clamp01(on)
		if lamp > 0.01 {
			lx, ly := r.X+deckLampX*s, r.Y+deckLampY*s
			p.FillRadialGradient(circle(lx, ly, 0.06*s), ui.RadialGradient{Stops: []ui.GradientStop{
				{Color: mygostyle.RGBA(255, 70, 40, 0.75*lamp), At: 0}, {Color: mygostyle.RGBA(255, 60, 30, 0.25*lamp), At: 0.3}, {Color: mygostyle.RGBA(255, 60, 30, 0), At: 1},
			}}, 0.06*s)
			p.Fill(circle(lx, ly, 0.009*s), mygostyle.RGBA(255, 190, 160, lamp), 0.009*s)
		}

		// 唱臂静止时指向唱片旁，播放时唱针半径随剩余进度减小。
		px, py := r.X+deckPivotX*s, r.Y+deckPivotY*s
		stx, sty := armStylus()
		reach, offset := math.Hypot(stx, sty), math.Atan2(sty, stx)
		d := math.Hypot(deckCX-deckPivotX, deckCY-deckPivotY)
		needle := float64(lerp(deckRecord*0.955, deckRecord*deckLabel*1.2, a.progress()))
		cos := (reach*reach + d*d - needle*needle) / (2 * reach * d)
		toward := math.Atan2(deckCY-deckPivotY, deckCX-deckPivotX)
		played := float32(toward - math.Acos(max(-1, min(1, cos))) - offset)
		angle := lerp(deckRest, played, on) * 180 / math.Pi
		arm := func(img *ui.Bitmap, dx, dy float32) {
			x, y := px+dx, py+dy
			p.Transform(ui.Rotation(angle).Around(x, y), func() {
				p.Image(img, ui.Rect{X: x - armBack*s, Y: y - armSide*s, W: (armBack + armFront) * s, H: 2 * armSide * s}, ui.FillBox)
			})
		}
		// 唱臂抬起时阴影更远、更柔。
		lift := s * (0.01 + 0.016*(1-on))
		arm(parts.armShadow, lift*0.7, lift)
		arm(parts.arm, 0, 0)

		// 按钮文字与当前转速指示灯以 (x, y) 为中心绘制。
		say := func(text string, x, y, size float32, color mygostyle.Color) {
			st := mygostyle.Of(mygostyle.FontSize(size), mygostyle.FontWeight(700), mygostyle.LetterSpacing(size*0.08), mygostyle.TextColor(color))
			l := p.ShapeText(text, st, 0)
			p.Text(l, x-l.Width/2, y-l.Height/2, color)
		}
		say("START", r.X+0.0975*s, r.Y+0.934*s, 0.016*s, black.Alpha(0.55))
		say("33", r.X+0.205*s, r.Y+0.937*s, 0.015*s, white.Alpha(0.75))
		say("45", r.X+0.273*s, r.Y+0.937*s, 0.015*s, white.Alpha(0.45))
		led := mygostyle.Hex("#4a1d18")
		if pl.Playing() {
			led = mygostyle.Hex("#ff6a4a")
			p.FillRadialGradient(circle(r.X+0.205*s, r.Y+0.904*s, 0.012*s), ui.RadialGradient{Stops: []ui.GradientStop{
				{Color: led.Alpha(0.6), At: 0}, {Color: led.Alpha(0), At: 1},
			}}, 0.012*s)
		}
		p.Fill(circle(r.X+0.205*s, r.Y+0.904*s, 0.0035*s), led, 0.0035*s)
	})
}

// cassette 显示手写曲名和封面，随播放将磁带从左卷轴收至右卷轴。
func (a *app) cassette(tr *music.Track, art *artwork, size float32, tint mygostyle.Color) {
	bmp := bitmap(art)
	parts := retroBitmaps()
	w, h := size, size*tapeHeight
	pen := mygostyle.Hex("#1d2a6b")
	active := ui.Current().WindowActive()
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
		shell := ui.Box().Key("cassette").Style(mygostyle.Width(w), mygostyle.Height(h), mygostyle.Radius(w*tapeCorner), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 30, Blur: 60, Spread: -12, Color: mygostyle.RGBA(0, 0, 0, 0.6)}))
		ui.Effect(func() {
			a.watchModel()
			a.watchPlay()
			active.Get()
			shell.Repaint()
		})
		shell.Draw(func(p *ui.Painter, r ui.Rect) {
			s := r.W
			at := func(x, y float32) (float32, float32) { return r.X + x*s, r.Y + y*s }

			// 先绘制窗口内的暗色塑料和卷轴。
			wx, wy := at(0.2, 0.24)
			win := ui.Rect{X: wx, Y: wy, W: 0.6 * s, H: 0.15 * s}
			p.Fill(win, mygostyle.Hex("#151517"), 0.075*s)
			done := float64(a.progress())
			hub, full := tapeHub*s, tapeFull*s
			wound := func(f float64) float32 {
				return float32(math.Sqrt(float64(hub*hub) + float64(full*full-hub*hub)*f))
			}
			spin := a.spinning(p, reelTurn, active.Peek())
			p.Clip(win, 0.075*s, func() {
				for i, f := range []float64{1 - done, done} {
					x, y := at([]float32{tapeReelL, tapeReelR}[i], tapeReelY)
					t := wound(f)
					// 先画壳体阴影，再画带环形高光的棕色磁带。
					p.FillRadialGradient(circle(x+2, y+3, t+6), ui.RadialGradient{Stops: []ui.GradientStop{
						{Color: black.Alpha(0.6), At: 0}, {Color: black.Alpha(0.6), At: t / (t + 6)}, {Color: black.Alpha(0), At: 1},
					}}, t+6)
					p.Fill(circle(x, y, t), mygostyle.Hex("#2c1e16"), t)
					p.FillConicGradient(circle(x, y, t), ui.ConicGradient{Angle: float32(lightTurn*180/math.Pi) + 90, Stops: []ui.GradientStop{
						{Color: mygostyle.RGBA(255, 220, 190, 0), At: 0},
						{Color: mygostyle.RGBA(255, 220, 190, 0.22), At: 0.25},
						{Color: mygostyle.RGBA(255, 220, 190, 0), At: 0.4},
						{Color: mygostyle.RGBA(255, 220, 190, 0), At: 0.6},
						{Color: mygostyle.RGBA(255, 220, 190, 0.16), At: 0.75},
						{Color: mygostyle.RGBA(255, 220, 190, 0), At: 0.9},
					}}, t)
					for k := float32(1); k < 6; k++ {
						g := hub + (t-hub)*k/6
						p.Border(circle(x, y, g), black.Alpha(0.12+0.06*float32(int(k)%2)), 0.5, g)
					}
					p.Border(circle(x, y, t), black.Alpha(0.5), 1, t)
				}
			})
			hw, _ := ui.ImageSize(parts.hub)
			across := hw / tapePixels * s
			for _, rx := range []float32{tapeReelL, tapeReelR} {
				x, y := at(rx, tapeReelY)
				p.Transform(ui.Rotation(spin).Around(x, y), func() {
					p.Image(parts.hub, ui.Rect{X: x - across/2, Y: y - across/2, W: across, H: across}, ui.FillBox)
				})
			}

			// 再覆盖外壳，标签底部使用封面色带，角落印封面。
			p.Image(parts.cassette, r, ui.FillBox)
			lx, ly := at(0.06, tapeLabelY0)
			label := ui.Rect{X: lx, Y: ly, W: 0.88 * s, H: (tapeLabelY1 - tapeLabelY0) * s}
			p.Clip(label, 0.018*s, func() {
				_, y0 := at(0, 0.398)
				_, y1 := at(0, 0.418)
				p.Fill(ui.Rect{X: label.X, Y: y0, W: label.W, H: y1 - y0}, tint.Alpha(0.88), 0)
				p.Fill(ui.Rect{X: label.X, Y: y1, W: label.W, H: 0.012 * s}, tint.Mix(white, 0.4).Alpha(0.88), 0)
			})
			cx, cy := at(0.088, 0.262)
			cover := ui.Rect{X: cx, Y: cy, W: 0.095 * s, H: 0.095 * s}
			p.Fill(cover, tint, 0)
			if bmp != nil {
				p.Image(bmp, cover, ui.Cover)
			}
			p.Border(cover, black.Alpha(0.25), 0.75, 0)
		})
		shell.Children(func() {
			// 曲目信息沿标签书写线绘制。
			ui.Text(tr.Name).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(w*0.103), mygostyle.Left(w*0.1), mygostyle.Right(w*0.1), mygostyle.FontSize(w*0.044), mygostyle.FontWeight(600), mygostyle.Italic(true), mygostyle.TextColor(pen), mygostyle.SingleLine(true)).PassThrough(true)
			ui.Text(artistNames(tr.Artists)).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(w*0.172), mygostyle.Left(w*0.1), mygostyle.Right(w*0.1), mygostyle.FontSize(w*0.03), mygostyle.FontWeight(500), mygostyle.Italic(true), mygostyle.TextColor(pen.Alpha(0.8)), mygostyle.SingleLine(true)).PassThrough(true)
			ui.Text("A").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(w*0.262), mygostyle.Left(w*0.835), mygostyle.FontSize(w*0.075), mygostyle.FontWeight(800), mygostyle.TextColor(mygostyle.Hex("#2a2420"))).PassThrough(true)
		})
	})
}
