// Command icon 生成正式版与开发版图标：Icon Composer 图层，以及旧版 macOS 和 Windows 使用的 PNG。
//
// 在安装 Xcode 26 或更高版本的 Mac 上，从仓库根目录执行：
//
//	go run ./icon
//
// 底板与竖线的配色在 icons 中编辑。设计规则与站点的工作页图标一致：
// 1024 画布、线条 76 宽、圆头，只有颜色随版本变化。
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const ictool = "/Applications/Xcode.app/Contents/Applications/Icon Composer.app/Contents/Executables/ictool"

// 图标文档、PNG 输出，以及底板与竖线的配色。
var icons = []struct {
	document, output string
	plate, bars      string
}{
	{"icon/AppIcon.icon", "resources/icon.png", "#211E1C", "#E0563A"},
	{"icon/AppIcon-dev.icon", "resources/icon-dev.png", "#F4ECE0", "#C2371F"},
}

// 画布 1024 上的固定几何：底板铺满画布，由系统裁圆角；三条竖线底边对齐。
const (
	canvasSize = 1024
	squircleN  = 4.2
	barWidth   = 120
	barBottom  = 700
)

var bars = []struct{ x, top float64 }{{300, 470}, {512, 330}, {724, 410}}

func main() {
	for _, ic := range icons {
		layers := map[string]string{
			"plate.svg": plateSVG(ic.plate),
			"bars.svg":  barsSVG(ic.bars),
		}
		for name, s := range layers {
			if err := os.WriteFile(filepath.Join(ic.document, "Assets", name), []byte(s), 0o644); err != nil {
				log.Fatal(err)
			}
		}
		if err := render(ic.document, ic.output); err != nil {
			log.Fatal(err)
		}
	}
}

// plateSVG 是一块铺满画布的超椭圆底板，顶部压一道极淡的光。
func plateSVG(fill string) string {
	d := squirclePath(canvasSize, 0)
	return svg(fmt.Sprintf(`<defs>
<linearGradient id="sheen" x1="0" y1="0" x2="0" y2="1">
<stop offset="0" stop-color="#FFFFFF" stop-opacity="0.07"/>
<stop offset="0.55" stop-color="#FFFFFF" stop-opacity="0"/>
</linearGradient>
</defs>
<path d="%s" fill="%s"/>
<path d="%s" fill="url(#sheen)"/>`, d, fill, d))
}

// barsSVG 是三条圆头竖线，中间最高，两侧按 1 : 1.4 递减。
func barsSVG(fill string) string {
	var b strings.Builder
	for _, s := range bars {
		fmt.Fprintf(&b, `<path d="M%s,%sV%s"/>`+"\n", n(s.x), n(barBottom), n(s.top))
	}
	return svg(fmt.Sprintf(`<g fill="none" stroke="%s" stroke-width="%d" stroke-linecap="round" stroke-linejoin="round">
%s</g>`, fill, barWidth, strings.TrimSuffix(b.String(), "\n")))
}

// squirclePath 画超椭圆；指数 4.2 比普通圆角方更柔和，缩到 16px 也不发尖。
func squirclePath(size, margin float64) string {
	a := (size - 2*margin) / 2
	c := size / 2
	var b strings.Builder
	const steps = 240
	for i := range steps {
		t := 2 * math.Pi * float64(i) / steps
		x := c + a*math.Copysign(math.Pow(math.Abs(math.Cos(t)), 2/squircleN), math.Cos(t))
		y := c + a*math.Copysign(math.Pow(math.Abs(math.Sin(t)), 2/squircleN), math.Sin(t))
		if i == 0 {
			fmt.Fprintf(&b, "M%s,%s", n(x), n(y))
			continue
		}
		fmt.Fprintf(&b, "L%s,%s", n(x), n(y))
	}
	b.WriteString("Z")
	return b.String()
}

func svg(body string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024">` + "\n" + body + "\n</svg>\n"
}

func n(v float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

// render 通过 ictool 渲染，在 1024 像素画布中居中放置 824 像素主体及柔和阴影。
func render(document, output string) error {
	const canvas, body = 1024, 824
	dir, err := os.MkdirTemp("", "icon")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	drawn := filepath.Join(dir, "icon.png")
	size := fmt.Sprint(body)
	if out, err := exec.Command(ictool, document, "--export-image", "--output-file", drawn,
		"--platform", "macOS", "--rendition", "Default", "--width", size, "--height", size, "--scale", "1").CombinedOutput(); err != nil {
		return fmt.Errorf("ictool (it comes with Xcode 26 or later): %v\n%s", err, out)
	}
	// 输出 PNG 不带色彩描述，须从 Display P3 转为 sRGB，避免红色变暗。
	if out, err := exec.Command("sips", "--matchTo", "/System/Library/ColorSync/Profiles/sRGB Profile.icc", drawn).CombinedOutput(); err != nil {
		return fmt.Errorf("sips: %v\n%s", err, out)
	}
	f, err := os.Open(drawn)
	if err != nil {
		return err
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		return err
	}

	at := image.Pt((canvas-body)/2, (canvas-body)/2)
	dst := image.NewNRGBA(image.Rect(0, 0, canvas, canvas))
	shadow := image.NewAlpha(dst.Bounds())
	draw.Draw(shadow, src.Bounds().Add(at).Add(image.Pt(0, 12)), src, src.Bounds().Min, draw.Src)
	blur(shadow, 10)
	draw.DrawMask(dst, dst.Bounds(), image.NewUniform(color.NRGBA{A: 72}), image.Point{}, shadow, image.Point{}, draw.Over)
	draw.Draw(dst, src.Bounds().Add(at), src, src.Bounds().Min, draw.Over)

	out, err := os.Create(output)
	if err != nil {
		return err
	}
	if err := png.Encode(out, dst); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// blur 在两个方向各做三次盒式模糊，近似高斯模糊。
func blur(m *image.Alpha, radius int) {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	buf := make([]uint8, len(m.Pix))
	pass := func(src, dst []uint8, count, length, stride, step int) {
		for line := range count {
			base := line * stride
			sum := 0
			for i := -radius; i <= radius; i++ {
				sum += int(src[base+min(max(i, 0), length-1)*step])
			}
			for i := range length {
				dst[base+i*step] = uint8(sum / (2*radius + 1))
				sum += int(src[base+min(i+radius+1, length-1)*step]) - int(src[base+max(i-radius, 0)*step])
			}
		}
	}
	for range 3 {
		pass(m.Pix, buf, h, w, m.Stride, 1)
		pass(buf, m.Pix, w, h, 1, m.Stride)
	}
}
