// Command tray 生成 macOS 菜单栏模板图标：透明底黑色「钛金刃播放 L」剪影，供系统着色。
// 使用有向距离与 16×16 超采样，输出 18 点菜单栏尺寸的两倍像素（36×36）。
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

// 在 1024 基准坐标系下定义 M2（钛金刃播放 L）的三个凸多边形部件：
// 左竖刃 + 左下斜刃拼成锐利 L，右上光刃留出略微加宽的间隙，确保 18pt 菜单栏清晰可辨。
var (
	vertBlade = []pt{
		{168, 92},
		{336, 189},
		{336, 704},
		{168, 932},
	}
	footBlade = []pt{
		{176, 934},
		{898, 518},
		{792, 434},
		{336, 698},
	}
	topBlade = []pt{
		{426, 174},
		{898, 446},
		{814, 502},
		{406, 266},
	}

	// 按较长边缩放，居中放入 18 点正方形。
	fit = 15.2
)

// pointInConvex 判断点 p 是否位于凸多边形 poly（顺时针或逆时针均可）内部。
func pointInConvex(p pt, poly []pt) bool {
	var pos, neg bool
	n := len(poly)
	for i := range n {
		a, b := poly[i], poly[(i+1)%n]
		cross := (b.x-a.x)*(p.y-a.y) - (b.y-a.y)*(p.x-a.x)
		if cross > 0 {
			pos = true
		} else if cross < 0 {
			neg = true
		}
		if pos && neg {
			return false
		}
	}
	return true
}

func inside(p pt) bool {
	return pointInConvex(p, vertBlade) || pointInConvex(p, footBlade) || pointInConvex(p, topBlade)
}

// frame 保存将图形边界适配到 18 点正方形的缩放与偏移。
func frame() (scale float64, off pt) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, poly := range [][]pt{vertBlade, footBlade, topBlade} {
		for _, v := range poly {
			x0, y0 = math.Min(x0, v.x), math.Min(y0, v.y)
			x1, y1 = math.Max(x1, v.x), math.Max(y1, v.y)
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
