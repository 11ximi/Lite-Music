package app

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"github.com/YisuCoder/Lite-Music/internal/player"
)

// 正在播放背景以封面主色渐变叠加模糊封面，按窗口宽度八分之一缓存，每首歌只绘制一次。
// 实验雾效在 GPU 上以半宽画布每秒绘制 30 次，随低音增强；CPU 只绘制静态画面，暂停后渐停并复用画布。
// 切歌时保留旧背景画布，新背景在其上淡入。

// fogSource 用五层噪声及噪声扭曲生成向上翻涌的雾，中部偏上最浓，顶部和底部控件附近变淡。
const fogSource = `package main

var Time float
var Bass float
var Deep vec4
var Fog vec4

func hash(p vec2) float {
	return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453)
}

func noise(p vec2) float {
	i := floor(p)
	f := fract(p)
	u := f * f * (3.0 - 2.0*f)
	a := hash(i)
	b := hash(i + vec2(1, 0))
	c := hash(i + vec2(0, 1))
	d := hash(i + vec2(1, 1))
	return mix(mix(a, b, u.x), mix(c, d, u.x), u.y)
}

func fbm(p vec2) float {
	v := 0.0
	amp := 0.5
	for i := 0; i < 5; i++ {
		v += amp * noise(p)
		p = p*2.03 + vec2(1.7, 9.2)
		amp *= 0.5
	}
	return v
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	p := pos / size.y * 2.4
	t := Time
	rise := vec2(0, t*0.1)
	q := vec2(fbm(p+rise+vec2(0, t*0.04)), fbm(p+rise+vec2(5.2, 1.3)-vec2(t*0.05, 0)))
	f := fbm(p + rise + 0.9*q)
	bank := fbm(p*0.45 + rise*0.6 + vec2(3.7, 0))
	cloud := smoothstep(0.3-0.06*Bass, 0.78, f) * (0.45 + 0.75*smoothstep(0.3, 0.65, bank))
	m := smoothstep(-0.1, 0.4, uv.y) * (1.0 - 0.5*smoothstep(0.65, 1.0, uv.y))
	c := mix(Deep.rgb, Fog.rgb, min(cloud*m*(0.85+0.35*Bass), 1.0))
	g := length((uv - vec2(0.5, 0.42)) * vec2(1.0, 1.25))
	c *= 1.08 - 0.45*smoothstep(0.2, 0.85, g)
	cell := size.y / 22
	sp := (pos + vec2(0, t*cell*0.9)) / cell
	id := floor(sp)
	h := hash(id + vec2(3.1, 7.7))
	if h > 0.93 {
		at := vec2(hash(id+vec2(1.3, 2.9)), hash(id+vec2(8.1, 4.3)))*0.8 + 0.1
		d := length((fract(sp)-at)*cell) / max(cell*0.05, 0.7)
		glint := 0.5 + 0.5*sin(t*(1.5+2.0*h)+h*40.0)
		c += vec3(0.75, 0.82, 1.0) * exp(-d*d) * glint * (0.25 + 0.3*m)
	}
	return vec4(c, 1)
}
`

var (
	fogShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(fogSource) })
	fogTimeU  shader.Uniform
	fogBassU  shader.Uniform
	fogDeepU  shader.Uniform
	fogColorU shader.Uniform
	fogOnce   sync.Once
)

func fogUniforms() (*shader.Shader, *shader.Values) {
	sh := fogShader()
	fogOnce.Do(func() {
		fogTimeU = sh.Uniform("Time")
		fogBassU = sh.Uniform("Bass")
		fogDeepU = sh.Uniform("Deep")
		fogColorU = sh.Uniform("Fog")
	})
	return sh, sh.NewValues()
}

const backdropFrame = time.Second / 30

const backdropFade = 700 * time.Millisecond

// backdropCache 缓存背景画布及雾效漂移和脉冲状态。
type backdropCache struct {
	canvas *ui.Canvas
	before *ui.Canvas // 上一首的背景，正在其上淡出
	fadeAt time.Time  // 开始淡出的时间
	art    *artwork
	tint   style.Color
	fog    bool
	at     time.Time // 绘制时间
	drift  float64   // 云的计时（秒），暂停时停止
	speed  float64   // 漂移速度：播放为 1，暂停为 0
	level  barState
	last   time.Time
	vals   *shader.Values
}

func (a *app) backdrop(art *artwork, tint style.Color) {
	c := ui.Current()
	pl := a.pl
	active := c.WindowActive()
	var box ui.Element
	box = ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
		fog := a.settings.Fog
		still := c.Preferences().ReduceMotion
		isActive := active.Peek()
		// 无 GPU 时用更低分辨率且每首只绘制一次，雾效保持静止。
		gpu := p.Accelerated()
		div := float32(8)
		if fog && gpu {
			div = 2
		}
		cw, ch := int(r.W/div)+1, int(r.H/div)+1
		bd := &a.backdropCache
		if bd.canvas != nil {
			if w, h := bd.canvas.Size(); w != cw || h != ch {
				bd.canvas, bd.before = nil, nil
			}
		}
		now := p.Now()
		if bd.canvas != nil && (bd.art != art || bd.tint != tint) {
			// 切歌时保留旧背景，供淡出使用。
			bd.canvas, bd.before, bd.fadeAt = bd.before, bd.canvas, now
		}
		moving := fog && gpu && !still
		moved := false
		if isActive {
			lv, live := pl.Levels()
			moved = bd.step(now, pl.Playing() && moving, lv, live && moving)
		} else {
			// 失焦后复用静态画布；恢复时从原漂移位置继续，不补算后台经过的时间。
			bd.last = now
		}
		due := now.Sub(bd.at) >= backdropFrame-2*time.Millisecond
		if bd.canvas == nil || bd.art != art || bd.tint != tint || bd.fog != fog || moved && due {
			if bd.canvas == nil {
				bd.canvas = ui.NewCanvas(cw, ch)
			}
			bd.art, bd.tint, bd.fog, bd.at = art, tint, fog, now
			bass := bd.level.group(0, 6)
			bd.canvas.Draw(p, func(cp *ui.Painter) {
				box := ui.Rect{W: float32(cw), H: float32(ch)}
				if fog {
					drawFog(cp, box, tint, float32(bd.drift), bass, bd)
				} else {
					drawBackdrop(cp, box, art, tint)
				}
			})
		}
		p.Image(bd.canvas.Bitmap(), r, ui.FillBox)
		if bd.before != nil {
			if k := float32(now.Sub(bd.fadeAt)) / float32(backdropFade); isActive && k < 1 {
				// 淡出时同时缓慢减速。
				k = 1 - (1-k)*(1-k)*(1-k)
				p.ImageRegion(bd.before.Bitmap(), ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(1 - k)})
				p.AnimationFrame()
			} else {
				bd.before = nil
			}
		}
		if moved {
			p.RepaintAfter(backdropFrame)
		}
	})
	ui.Effect(func() {
		active.Get()
		if a.sigUI.ready {
			a.sigUI.playRev.Get()
			a.sigUI.settingsRev.Get()
		}
		box.Repaint()
	})
}

// step 推进漂移和脉冲，返回是否仍需动画。
func (bd *backdropCache) step(now time.Time, playing bool, lv [player.Bands]float32, live bool) bool {
	dt := now.Sub(bd.last).Seconds()
	if bd.last.IsZero() || dt > 0.2 {
		dt = 1.0 / 30
	}
	bd.last = now
	to := 0.0
	if playing {
		to = 1
	}
	// 播放时漂移渐入，暂停时缓慢停止。
	bd.speed += (to - bd.speed) * min(1, 2.5*dt)
	if math.Abs(to-bd.speed) < 0.005 {
		bd.speed = to
	}
	bd.drift += bd.speed * dt
	bd.level.step(now, lv, live)
	return bd.speed > 0 || bd.level.group(0, 6) > 0.004
}

func drawBackdrop(p *ui.Painter, r ui.Rect, art *artwork, tint style.Color) {
	top, foot := backdropColors(tint)
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Oklab: true, Stops: []ui.GradientStop{
		{Color: top, At: 0}, {Color: foot, At: 1},
	}}, 0)
	if art != nil && art.backdrop != nil {
		p.ImageRegion(art.backdrop, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.1)})
	}
	// 底部控件区域加深。
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: style.RGBA(0, 0, 0, 0), At: 0.55}, {Color: style.RGBA(0, 0, 0, 0.18), At: 1},
	}}, 0)
}

// coverRect 返回居中铺满 r 的图像矩形。
func coverRect(r ui.Rect, w, h float32) ui.Rect {
	s := max(r.W/w, r.H/h)
	return ui.Rect{X: r.X + (r.W-w*s)/2, Y: r.Y + (r.H-h*s)/2, W: w * s, H: h * s}
}

// backdropColors 按封面色相生成固定明度的渐变，保证白字可读；灰色封面保持灰色。
func backdropColors(tint style.Color) (top, foot style.Color) {
	h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	if s > 0.12 {
		s = min(max(s*1.3, 0.45), 0.66)
	}
	return hsvColor(h, s, 0.35), hsvColor(h, min(s*1.05, 0.7), 0.24)
}

func drawFog(p *ui.Painter, r ui.Rect, tint style.Color, drift, bass float32, bd *backdropCache) {
	deep, fog := fogColors(tint)
	sh, vals := fogUniforms()
	if bd != nil {
		if bd.vals == nil {
			bd.vals = vals
		} else {
			vals = bd.vals
		}
	}
	vals.Float(fogTimeU, drift).Float(fogBassU, min(bass, 1)).Color(fogDeepU, deep).Color(fogColorU, fog)
	sh.Draw(p, r, shader.Options{Values: vals})
}

// fogColors 生成固定明度的深底色和雾色，保证白字可读；灰色封面保持灰色。
func fogColors(tint style.Color) (deep, fog style.Color) {
	h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	if s > 0.12 {
		s = min(max(s*1.3, 0.6), 0.85)
	}
	return hsvColor(h, s, 0.3), hsvColor(h, s*0.6, 0.72)
}

func hsvColor(h, s, v float64) style.Color {
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	var r, g, b float64
	switch {
	case h < 60:
		r, g = c, x
	case h < 120:
		r, g = x, c
	case h < 180:
		g, b = c, x
	case h < 240:
		g, b = x, c
	case h < 300:
		r, b = x, c
	default:
		r, b = c, x
	}
	m := v - c
	return style.RGB(uint8((r+m)*255+0.5), uint8((g+m)*255+0.5), uint8((b+m)*255+0.5))
}

// backdropOver 在 band 内按高度由透明到不透明重绘同一背景，使移动内容无缝融入周围背景。
func (a *app) backdropOver(p *ui.Painter, win, band ui.Rect, alpha func(t float32) float32) {
	bd := &a.backdropCache
	if bd.canvas == nil || win.W <= 0 || win.H <= 0 || band.H <= 0 {
		return
	}
	cw, ch := bd.canvas.Size()
	sx, sy := float32(cw)/win.W, float32(ch)/win.H
	// 切歌时与主背景保持相同的淡入进度。
	before := float32(0)
	if bd.before != nil {
		if k := float32(p.Now().Sub(bd.fadeAt)) / float32(backdropFade); k < 1 {
			before = (1 - k) * (1 - k) * (1 - k)
		}
	}
	const strip = 2
	for y := float32(0); y < band.H; y += strip {
		o := alpha((y + strip/2) / band.H)
		if o <= 0.004 {
			continue
		}
		dst := ui.Rect{X: band.X, Y: band.Y + y, W: band.W, H: min(strip, band.H-y)}
		src := ui.Rect{X: (dst.X - win.X) * sx, Y: (dst.Y - win.Y) * sy, W: dst.W * sx, H: dst.H * sy}
		p.ImageRegion(bd.canvas.Bitmap(), src, dst, ui.ImageOptions{Tint: white.Alpha(o)})
		if before > 0 {
			p.ImageRegion(bd.before.Bitmap(), src, dst, ui.ImageOptions{Tint: white.Alpha(o * before)})
		}
	}
}
