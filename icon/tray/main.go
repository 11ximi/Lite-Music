// Command tray 生成 macOS 菜单栏模板图标：透明底黑色竖线，供系统着色。
// 使用有向距离与超采样，输出 18 点菜单栏尺寸的两倍像素。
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

func sub(a, b pt) pt      { return pt{a.x - b.x, a.y - b.y} }
func dot(a, b pt) float64 { return a.x*b.x + a.y*b.y }
func length(a pt) float64 { return math.Hypot(a.x, a.y) }

// 三条圆头竖线，中间最高；与桌面图标同一套比例，去掉底板只留符号。
var (
	barWidth = 2.2
	bars     = []struct{ a, b pt }{
		{pt{5.2, 14.4}, pt{5.2, 7.4}},
		{pt{9.0, 14.4}, pt{9.0, 4.0}},
		{pt{12.8, 14.4}, pt{12.8, 6.4}},
	}

	// 按较长边缩放，居中放入 18 点正方形。
	fit = 15.6
)

// segDist 返回点 p 到线段 ab 的距离，线段两端因此自然成了圆头。
func segDist(p, a, b pt) float64 {
	pa, ba := sub(p, a), sub(b, a)
	h := math.Max(0, math.Min(1, dot(pa, ba)/dot(ba, ba)))
	return length(sub(pa, pt{ba.x * h, ba.y * h}))
}

func inside(p pt) bool {
	for _, b := range bars {
		if segDist(p, b.a, b.b) < barWidth/2 {
			return true
		}
	}
	return false
}

// frame 保存将图形边界适配到正方形的缩放与偏移。
func frame() (scale float64, off pt) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for y := -5.0; y < 25; y += 0.02 {
		for x := -5.0; x < 25; x += 0.02 {
			if inside(pt{x, y}) {
				x0, y0, x1, y1 = math.Min(x0, x), math.Min(y0, y), math.Max(x1, x), math.Max(y1, y)
			}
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
		save(filepath.Join(*dir, "preview-2x.png"), preview(icon, 8))
		save(filepath.Join(*dir, "preview-1x.png"), preview(render(18), 12))
		save(filepath.Join(*dir, "preview-large.png"), preview(render(360), 1))
	}
}
