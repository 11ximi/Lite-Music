// Command icon 生成正式版与开发版图标：macOS Icon Composer 图层、
// Windows/Linux 三端统一超椭圆底板 PNG，以及通知区域使用的彩色托盘 PNG。
//
// 从仓库根目录执行（需安装 rsvg-convert）：
//
//	go run ./icon
package main

import (
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type iconPalette struct {
	plateTop, plateMid, plateBot string
	plateRimTop, plateRimMid     string
	plateRimBot                  string
	plateOuterStroke             string
	plateOuterOpacity            string
	ambientTopColor              string
	ambientTopOpacity            string
	ambientAccentColor           string
	ambientAccentOpacity         string
	plateShadowColor             string
	plateShadowOpacity           string

	vertTop, vertMid, vertBot string
	footLow, footMid, footHi  string
	beamTop, beamMid, beamBot string

	vertHiOpacity   string
	beamHiOpacity   string
	footShadowColor string
	vertShadowColor string
	beamGlowColor   string
	markShadowAlpha string
}

type iconSpec struct {
	document   string
	output     string
	trayOutput string
	palette    iconPalette
}

var (
	// 正式版（方案 C · 柔折 L 播放）：Arc Neutral 深青墨超椭圆底板 + 暖白柔润折带 L + 暖珊瑚播放臂。
	prodPalette = iconPalette{
		plateTop:             "#293A40",
		plateMid:             "#1B262B",
		plateBot:             "#12181B",
		plateRimTop:          "#F2FFFE",
		plateRimMid:          "#FFFFFF",
		plateRimBot:          "#FFFFFF",
		plateOuterStroke:     "#000000",
		plateOuterOpacity:    "0",
		ambientTopColor:      "#98DDD7",
		ambientTopOpacity:    "0.14",
		ambientAccentColor:   "#F26652",
		ambientAccentOpacity: "0.24",
		plateShadowColor:     "#070B0D",
		plateShadowOpacity:   "0.36",

		vertTop: "#FFFFFF",
		vertMid: "#F1EEE8",
		vertBot: "#D4D1CB",

		footLow: "#B9C0C2",
		footMid: "#DFE3E2",
		footHi:  "#F8F6F2",

		beamTop: "#FF8C6E",
		beamMid: "#F05142",
		beamBot: "#C82D2B",

		vertHiOpacity:   "0.72",
		beamHiOpacity:   "0.46",
		footShadowColor: "#05090B",
		vertShadowColor: "#091114",
		beamGlowColor:   "#8C1D1B",
		markShadowAlpha: "0.46",
	}

	// 开发版：Arc 暖纸陶瓷超椭圆底板 + 深青炭折带 L + 琥珀橙播放臂，在任务栏与 Dock 一眼区分正式版。
	devPalette = iconPalette{
		plateTop:             "#FAF7F1",
		plateMid:             "#EFE9DF",
		plateBot:             "#E2D9CC",
		plateRimTop:          "#FFFFFF",
		plateRimMid:          "#D9CFC1",
		plateRimBot:          "#C4B6A4",
		plateOuterStroke:     "#000000",
		plateOuterOpacity:    "0.08",
		ambientTopColor:      "#FFFFFF",
		ambientTopOpacity:    "0.72",
		ambientAccentColor:   "#F59E0B",
		ambientAccentOpacity: "0.14",
		plateShadowColor:     "#1A1512",
		plateShadowOpacity:   "0.22",

		vertTop: "#3A4752",
		vertMid: "#242D36",
		vertBot: "#151B22",

		footLow: "#1D252E",
		footMid: "#364350",
		footHi:  "#516070",

		beamTop: "#FBBF24",
		beamMid: "#F97316",
		beamBot: "#DC4C0E",

		vertHiOpacity:   "0.24",
		beamHiOpacity:   "0.46",
		footShadowColor: "#141A20",
		vertShadowColor: "#0B1015",
		beamGlowColor:   "#B45309",
		markShadowAlpha: "0.22",
	}
)

var icons = []iconSpec{
	{
		document:   "icon/AppIcon.icon",
		output:     "resources/icon.png",
		trayOutput: "internal/app/tray/tray.png",
		palette:    prodPalette,
	},
	{
		document: "icon/AppIcon-dev.icon",
		output:   "resources/icon-dev.png",
		palette:  devPalette,
	},
}

const (
	canvasSize = 1024
	squircleN  = 4.6
)

func main() {
	for _, ic := range icons {
		assetsDir := filepath.Join(ic.document, "Assets")
		if err := os.MkdirAll(assetsDir, 0o755); err != nil {
			log.Fatal(err)
		}
		// 清理历史版本遗留的无用图层文件。
		_ = os.Remove(filepath.Join(assetsDir, "bars.svg"))

		// macOS Icon Composer 分层：全画布底板（无投影，由系统裁切）+ 玻璃前景标记层。
		layers := map[string]string{
			"plate.svg": plateSVG(ic.palette),
			"mark.svg":  macMarkSVG(ic.palette),
		}
		for name, s := range layers {
			if err := os.WriteFile(filepath.Join(assetsDir, name), []byte(s), 0o644); err != nil {
				log.Fatal(err)
			}
		}

		// Windows / Linux 主图标：1024×1024 三端统一超椭圆底板，留出 68px 柔和投影安全区。
		if err := renderSVGToPNG(desktopIconSVG(ic.palette, 68, 1.0, true), ic.output, 1024); err != nil {
			log.Fatal(err)
		}

		// Windows / Linux 通知区域托盘图标：64×64 紧凑超椭圆徽章（去掉外投影、微放大主体），
		// 在深浅任务栏 16px/24px 均保持清晰边界与高辨识度。
		if ic.trayOutput != "" {
			if err := renderSVGToPNG(desktopIconSVG(ic.palette, 20, 1.12, false), ic.trayOutput, 64); err != nil {
				log.Fatal(err)
			}
		}
	}
}

// desktopIconSVG 生成完整桌面应用图标（超椭圆底板 + 柔折 L 播放前景）。
func desktopIconSVG(p iconPalette, margin, markScale float64, withPlateShadow bool) string {
	plate := squirclePath(canvasSize, margin)
	plateInner := squirclePath(canvasSize, margin+3)

	plateFilterAttr := ""
	plateFilterDef := ""
	if withPlateShadow {
		plateFilterAttr = ` filter="url(#plateShadow)"`
		plateFilterDef = fmt.Sprintf(`
  <filter id="plateShadow" filterUnits="userSpaceOnUse" x="0" y="0" width="1024" height="1024">
    <feDropShadow dx="0" dy="22" stdDeviation="24" flood-color="%s" flood-opacity="%s"/>
    <feDropShadow dx="0" dy="5" stdDeviation="7" flood-color="%s" flood-opacity="0.16"/>
  </filter>`, p.plateShadowColor, p.plateShadowOpacity, p.plateShadowColor)
	}

	outerStroke := ""
	if p.plateOuterOpacity != "0" {
		outerStroke = fmt.Sprintf("\n<path d=\"%s\" fill=\"none\" stroke=\"%s\" stroke-opacity=\"%s\" stroke-width=\"2\"/>",
			plate, p.plateOuterStroke, p.plateOuterOpacity)
	}

	markDefs, markBody := foldedMarkParts(p, markScale, 0, true)

	body := fmt.Sprintf(`<defs>
  <linearGradient id="plate" x1="160" y1="%s" x2="864" y2="%s" gradientUnits="userSpaceOnUse">
    <stop offset="0%%" stop-color="%s"/>
    <stop offset="48%%" stop-color="%s"/>
    <stop offset="100%%" stop-color="%s"/>
  </linearGradient>
  <radialGradient id="topGlow" cx="270" cy="200" r="540" gradientUnits="userSpaceOnUse">
    <stop offset="0%%" stop-color="%s" stop-opacity="%s"/>
    <stop offset="100%%" stop-color="%s" stop-opacity="0"/>
  </radialGradient>
  <radialGradient id="accentGlow" cx="650" cy="465" r="350" gradientUnits="userSpaceOnUse">
    <stop offset="0%%" stop-color="%s" stop-opacity="%s"/>
    <stop offset="56%%" stop-color="%s" stop-opacity="0.06"/>
    <stop offset="100%%" stop-color="%s" stop-opacity="0"/>
  </radialGradient>
  <linearGradient id="plateRim" x1="160" y1="%s" x2="864" y2="%s" gradientUnits="userSpaceOnUse">
    <stop offset="0%%" stop-color="%s" stop-opacity="0.28"/>
    <stop offset="40%%" stop-color="%s" stop-opacity="0.10"/>
    <stop offset="100%%" stop-color="%s" stop-opacity="0.06"/>
  </linearGradient>
  <clipPath id="plateClip"><path d="%s"/></clipPath>%s
%s
</defs>

<g%s>
  <path d="%s" fill="url(#plate)"/>
</g>
<g clip-path="url(#plateClip)">
  <rect x="0" y="0" width="1024" height="1024" fill="url(#topGlow)"/>
  <rect x="0" y="0" width="1024" height="1024" fill="url(#accentGlow)"/>
  <path d="%s" fill="none" stroke="url(#plateRim)" stroke-width="4"/>
</g>%s

%s`,
		n(margin), n(canvasSize-margin),
		p.plateTop, p.plateMid, p.plateBot,
		p.ambientTopColor, p.ambientTopOpacity, p.ambientTopColor,
		p.ambientAccentColor, p.ambientAccentOpacity, p.ambientAccentColor, p.ambientAccentColor,
		n(margin), n(canvasSize-margin),
		p.plateRimTop, p.plateRimMid, p.plateRimBot,
		plate, plateFilterDef,
		markDefs,
		plateFilterAttr, plate,
		plateInner,
		outerStroke,
		markBody,
	)
	return svg(body)
}

// plateSVG 是铺满 1024 画布的超椭圆底板，供 macOS Icon Composer 使用。
func plateSVG(p iconPalette) string {
	plate := squirclePath(canvasSize, 0)
	body := fmt.Sprintf(`<defs>
  <linearGradient id="plate" x1="160" y1="0" x2="864" y2="1024" gradientUnits="userSpaceOnUse">
    <stop offset="0%%" stop-color="%s"/>
    <stop offset="48%%" stop-color="%s"/>
    <stop offset="100%%" stop-color="%s"/>
  </linearGradient>
  <radialGradient id="topGlow" cx="270" cy="200" r="560" gradientUnits="userSpaceOnUse">
    <stop offset="0%%" stop-color="%s" stop-opacity="%s"/>
    <stop offset="100%%" stop-color="%s" stop-opacity="0"/>
  </radialGradient>
  <radialGradient id="accentGlow" cx="650" cy="465" r="370" gradientUnits="userSpaceOnUse">
    <stop offset="0%%" stop-color="%s" stop-opacity="%s"/>
    <stop offset="56%%" stop-color="%s" stop-opacity="0.06"/>
    <stop offset="100%%" stop-color="%s" stop-opacity="0"/>
  </radialGradient>
  <clipPath id="plateClip"><path d="%s"/></clipPath>
</defs>
<g clip-path="url(#plateClip)">
  <path d="%s" fill="url(#plate)"/>
  <rect x="0" y="0" width="1024" height="1024" fill="url(#topGlow)"/>
  <rect x="0" y="0" width="1024" height="1024" fill="url(#accentGlow)"/>
</g>`,
		p.plateTop, p.plateMid, p.plateBot,
		p.ambientTopColor, p.ambientTopOpacity, p.ambientTopColor,
		p.ambientAccentColor, p.ambientAccentOpacity, p.ambientAccentColor, p.ambientAccentColor,
		plate, plate,
	)
	return svg(body)
}

// macMarkSVG 生成 macOS Icon Composer 前景图形层（不含底板，由系统叠加玻璃折射与层级阴影）。
func macMarkSVG(p iconPalette) string {
	markDefs, markBody := foldedMarkParts(p, 0.94, 0, false)
	return svg(fmt.Sprintf("<defs>\n%s\n</defs>\n%s", markDefs, markBody))
}

// foldedMarkParts 构建「柔折 L 播放」的三段闭合圆胶囊路径（闭合路径保证 CoreSVG 与 librsvg 渲染一致）：
//   - 左竖胶囊 (330,280)→(330,744) 与左下斜胶囊 (330,744)→(734,512) 拼成柔润折带 L；
//   - 右上悬浮珊瑚胶囊 (484,368)→(734,512) 沿 30° 上斜边共线延伸，与右尖平顺收口补全等边播放三角。
func foldedMarkParts(p iconPalette, scale, dx float64, withShadows bool) (defs, body string) {
	const r = 58.0
	footPath := capsulePath(330, 744, 734, 512, r)
	vertPath := capsulePath(330, 280, 330, 744, r)
	beamPath := capsulePath(484, 368, 734, 512, r)

	cx, cy := 512.0, 512.0
	tx := cx*(1-scale) + dx
	ty := cy * (1 - scale)
	transform := ""
	if scale != 1.0 || dx != 0 {
		transform = fmt.Sprintf(` transform="translate(%s,%s) scale(%s)"`, n(tx), n(ty), n(scale))
	}

	footFilterAttr, vertFilterAttr, beamFilterAttr := "", "", ""
	shadowDefs := ""
	if withShadows {
		footFilterAttr = ` filter="url(#footShadow)"`
		vertFilterAttr = ` filter="url(#vertShadow)"`
		beamFilterAttr = ` filter="url(#beamShadow)"`
		shadowDefs = fmt.Sprintf(`
  <filter id="footShadow" filterUnits="userSpaceOnUse" x="0" y="0" width="1024" height="1024">
    <feDropShadow dx="0" dy="18" stdDeviation="18" flood-color="%s" flood-opacity="%s"/>
  </filter>
  <filter id="vertShadow" filterUnits="userSpaceOnUse" x="0" y="0" width="1024" height="1024">
    <feDropShadow dx="14" dy="8" stdDeviation="14" flood-color="%s" flood-opacity="0.30"/>
  </filter>
  <filter id="beamShadow" filterUnits="userSpaceOnUse" x="0" y="0" width="1024" height="1024">
    <feDropShadow dx="0" dy="16" stdDeviation="16" flood-color="%s" flood-opacity="0.34"/>
    <feDropShadow dx="0" dy="6" stdDeviation="8" flood-color="#060A0C" flood-opacity="0.20"/>
  </filter>`, p.footShadowColor, p.markShadowAlpha, p.vertShadowColor, p.beamGlowColor)
	}

	defs = fmt.Sprintf(`  <linearGradient id="foot" x1="300" y1="760" x2="760" y2="495" gradientUnits="userSpaceOnUse">
    <stop offset="0%%" stop-color="%s"/>
    <stop offset="45%%" stop-color="%s"/>
    <stop offset="100%%" stop-color="%s"/>
  </linearGradient>
  <linearGradient id="vert" x1="270" y1="220" x2="390" y2="800" gradientUnits="userSpaceOnUse">
    <stop offset="0%%" stop-color="%s"/>
    <stop offset="55%%" stop-color="%s"/>
    <stop offset="100%%" stop-color="%s"/>
  </linearGradient>
  <linearGradient id="beam" x1="450" y1="330" x2="770" y2="545" gradientUnits="userSpaceOnUse">
    <stop offset="0%%" stop-color="%s"/>
    <stop offset="50%%" stop-color="%s"/>
    <stop offset="100%%" stop-color="%s"/>
  </linearGradient>
  <linearGradient id="vertHi" x1="302" y1="255" x2="302" y2="730" gradientUnits="userSpaceOnUse">
    <stop offset="0%%" stop-color="#FFFFFF" stop-opacity="%s"/>
    <stop offset="100%%" stop-color="#FFFFFF" stop-opacity="0"/>
  </linearGradient>
  <linearGradient id="beamHi" x1="485" y1="348" x2="732" y2="490" gradientUnits="userSpaceOnUse">
    <stop offset="0%%" stop-color="#FFFFFF" stop-opacity="%s"/>
    <stop offset="100%%" stop-color="#FFFFFF" stop-opacity="0.04"/>
  </linearGradient>%s`,
		p.footLow, p.footMid, p.footHi,
		p.vertTop, p.vertMid, p.vertBot,
		p.beamTop, p.beamMid, p.beamBot,
		p.vertHiOpacity, p.beamHiOpacity,
		shadowDefs,
	)

	body = fmt.Sprintf(`<g%s>
  <!-- 1) Lower ascending arm of the folded L -->
  <g%s>
    <path d="%s" fill="url(#foot)"/>
  </g>

  <!-- 2) Vertical L-pillar casting soft dimensional fold shadow -->
  <g%s>
    <path d="%s" fill="url(#vert)"/>
  </g>
  <line x1="304" y1="274" x2="304" y2="720" stroke="url(#vertHi)" stroke-width="10" stroke-linecap="round"/>

  <!-- 3) Floating coral/amber Play arm completing the equilateral Play mark -->
  <g%s>
    <path d="%s" fill="url(#beam)"/>
  </g>
  <line x1="490" y1="344" x2="726" y2="480" stroke="url(#beamHi)" stroke-width="10" stroke-linecap="round"/>
</g>`,
		transform,
		footFilterAttr, footPath,
		vertFilterAttr, vertPath,
		beamFilterAttr, beamPath,
	)
	return defs, body
}

// capsulePath 生成以 (x1,y1) 到 (x2,y2) 为中轴、半径 r 的闭合圆胶囊路径。
func capsulePath(x1, y1, x2, y2, r float64) string {
	dx, dy := x2-x1, y2-y1
	length := math.Hypot(dx, dy)
	// 在 SVG y 轴向下的坐标系里，顺时针法向量 (dy/L, -dx/L) 对应 sweep=1 的外圆帽。
	nx, ny := dy/length, -dx/length
	s1x, s1y := x1+r*nx, y1+r*ny
	e1x, e1y := x2+r*nx, y2+r*ny
	e2x, e2y := x2-r*nx, y2-r*ny
	s2x, s2y := x1-r*nx, y1-r*ny
	return fmt.Sprintf("M %s %s L %s %s A %s %s 0 0 1 %s %s L %s %s A %s %s 0 0 1 %s %s Z",
		n(s1x), n(s1y),
		n(e1x), n(e1y),
		n(r), n(r), n(e2x), n(e2y),
		n(s2x), n(s2y),
		n(r), n(r), n(s1x), n(s1y),
	)
}

// squirclePath 画超椭圆；指数 4.6 贴合现代 macOS/Windows 圆润曲率，缩到 16px 也不发尖。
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
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="1024" height="1024">` + "\n" + body + "\n</svg>\n"
}

func n(v float64) string {
	s := strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
	if s == "-0" {
		return "0"
	}
	return s
}

func renderSVGToPNG(svgContent, output string, size int) error {
	dir, err := os.MkdirTemp("", "lite-icon")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	svgPath := filepath.Join(dir, "icon.svg")
	if err := os.WriteFile(svgPath, []byte(svgContent), 0o644); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return err
	}
	dim := fmt.Sprint(size)
	out, err := exec.Command("rsvg-convert", "-w", dim, "-h", dim, svgPath, "-o", output).CombinedOutput()
	if err != nil {
		return fmt.Errorf("rsvg-convert %s: %v\n%s", output, err, out)
	}
	return nil
}
