// Command tray 生成 macOS 菜单栏模板图标：透明底黑色「柔折 L 播放」圆胶囊剪影，供系统着色。
// 使用精确线段胶囊有向距离与 16×16 超采样，输出 18 点菜单栏尺寸的两倍像素（36×36）。
//
// 从仓库根目录执行：
//
//	go run ./icon/tray
//
// -preview dir 额外生成浅色和深色菜单栏预览，便于检查。
package main

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
)

type pt struct{ x, y float64 }

type capsule struct {
	a, b pt
	r    float64
}

// 在 1024 基准坐标系下定义「柔折 L 播放」的三段圆胶囊：
// 左竖胶囊 + 左下斜胶囊拼成柔润 L，右上播放胶囊留出略微加宽的呼吸间隙，确保 18pt 菜单栏清晰可辨。
var (
	capsules = []capsule{
		{a: pt{292, 236}, b: pt{292, 772}, r: 68}, // 左竖 L 柱
		{a: pt{292, 772}, b: pt{758, 504}, r: 68}, // 左下斜臂
		{a: pt{492, 351}, b: pt{758, 504}, r: 68}, // 右上悬浮播放臂
	}

	// 按较长边缩放，居中放入 18 点正方形。
	fit = 15.0
)

// distToSegment 返回点 p 到线段 ab 的欧氏距离。
func distToSegment(p, a, b pt) float64 {
	vx, vy := b.x-a.x, b.y-a.y
	wx, wy := p.x-a.x, p.y-a.y
	lenSq := vx*vx + vy*vy
	t := 0.0
	if lenSq > 0 {
		t = (wx*vx + wy*vy) / lenSq
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
	}
	cx, cy := a.x+t*vx, a.y+t*vy
	return math.Hypot(p.x-cx, p.y-cy)
}

func inside(p pt) bool {
	for _, c := range capsules {
		if distToSegment(p, c.a, c.b) <= c.r {
			return true
		}
	}
	return false
}

// frame 保存将图形边界适配到 18 点正方形的缩放与偏移。
func frame() (scale float64, off pt) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, c := range capsules {
		for _, v := range []pt{c.a, c.b} {
			x0, y0 = math.Min(x0, v.x-c.r), math.Min(y0, v.y-c.r)
			x1, y1 = math.Max(x1, v.x+c.r), math.Max(y1, v.y+c.r)
		}
	}
	scale = fit / math.Max(x1-x0, y1-y0)
	return scale, pt{(x0+x1)/2 - 9/scale, (y0+y1)/2 - 9/scale}
}

// render 绘制 px 像素正方形图标，以 16×16 超采样计算透明度。
func render(px int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, px, px))
	s := float64(px) / 18
	k, off := frame()
	const n = 16
	for y := 0; y < px; y++ {
		for x := 0; x < px; x++ {
			hit := 0
			for j := 0; j < n; j++ {
				for i := 0; i < n; i++ {
					p := pt{(float64(x)+(float64(i)+0.5)/n)/s/k + off.x, (float64(y)+(float64(j)+0.5)/n)/s/k + off.y}
					if inside(p) {
						hit++
					}
				}
			}
			img.SetNRGBA(x, y, color.NRGBA{0, 0, 0, uint8(math.Round(float64(hit) * 255 / (n * n)))})
		}
	}
	return img
}

// preview 生成深浅菜单栏预览，模拟系统着色并以最近邻放大。
func preview(icon *image.NRGBA, zoom int) *image.NRGBA {
	w := icon.Bounds().Dx()
	pad := w / 3
	side := w + 2*pad
	out := image.NewNRGBA(image.Rect(0, 0, side*2*zoom, side*zoom))
	grounds := []color.NRGBA{{236, 236, 238, 255}, {40, 40, 44, 255}}
	inks := []float64{0, 255}
	for g := range grounds {
		for y := 0; y < side; y++ {
			for x := 0; x < side; x++ {
				c := grounds[g]
				if ix, iy := x-pad, y-pad; ix >= 0 && iy >= 0 && ix < w && iy < w {
					a := float64(icon.NRGBAAt(ix, iy).A) / 255
					mix := func(v uint8) uint8 { return uint8(float64(v)*(1-a) + inks[g]*a) }
					c = color.NRGBA{mix(c.R), mix(c.G), mix(c.B), 255}
				}
				for dy := 0; dy < zoom; dy++ {
					for dx := 0; dx < zoom; dx++ {
						out.SetNRGBA((g*side+x)*zoom+dx, y*zoom+dy, c)
					}
				}
			}
		}
	}
	return out
}

func save(name string, img image.Image) {
	f, err := os.Create(name)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}

func main() {
	out := flag.String("o", "internal/app/tray/tray-template.png", "where to write the icon")
	dir := flag.String("preview", "", "a directory for previews")
	flag.Parse()
	icon := render(36)
	save(*out, icon)
	if *dir != "" {
		if err := os.MkdirAll(*dir, 0o755); err != nil {
			log.Fatal(err)
		}
		save(filepath.Join(*dir, "preview-2x.png"), preview(icon, 8))
		save(filepath.Join(*dir, "preview-1x.png"), preview(render(18), 12))
		save(filepath.Join(*dir, "preview-large.png"), preview(render(360), 1))
	}
}
