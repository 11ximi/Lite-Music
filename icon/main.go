// Command icon 生成正式版与开发版图标：macOS Icon Composer 图层、Windows/Linux 透明底异形 PNG，
// 以及 Windows/Linux 通知区域使用的彩色托盘 PNG。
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

type bladePalette struct {
	vertTop, vertMid, vertBot string
	footLow, footMid, footHi  string
	beamTop, beamMid, beamBot string
	rimStroke                 string
	rimOpacity                string
	shadowColor               string
}

type iconSpec struct {
	document   string
	output     string
	trayOutput string
	plate      string
	mark       bladePalette
	macMark    bladePalette
}

var (
	// 正式版：拉丝钛银锐角 L + 朱红悬浮光刃，在深浅 Windows 任务栏均清晰锐利。
	prodPalette = bladePalette{
		vertTop:     "#F4F7FB",
		vertMid:     "#D2DAE6",
		vertBot:     "#94A3B8",
		footLow:     "#5D6C82",
		footMid:     "#94A3B8",
		footHi:      "#E2E8F0",
		beamTop:     "#FF6E4A",
		beamMid:     "#F03D2E",
		beamBot:     "#C81E2B",
		rimStroke:   "#334155",
		rimOpacity:  "0.22",
		shadowColor: "#090D16",
	}

	// 正式版 macOS 图标内层（落在深曜石底板上）：更明亮的纯白钛银。
	prodMacPalette = bladePalette{
		vertTop:     "#FFFFFF",
		vertMid:     "#DCE3EE",
		vertBot:     "#94A3B8",
		footLow:     "#64748B",
		footMid:     "#9AA8BC",
		footHi:      "#EDF2F7",
		beamTop:     "#FF734F",
		beamMid:     "#F23E2F",
		beamBot:     "#C81E2B",
		rimStroke:   "#FFFFFF",
		rimOpacity:  "0.16",
		shadowColor: "#000000",
	}

	// 开发版：深炭曜石 L + 琥珀橙光刃，与正式版在任务栏一眼区分。
	devPalette = bladePalette{
		vertTop:     "#475569",
		vertMid:     "#27303F",
		vertBot:     "#141923",
		footLow:     "#0F131B",
		footMid:     "#283244",
		footHi:      "#4B5A72",
		beamTop:     "#FBBF24",
		beamMid:     "#F97316",
		beamBot:     "#EA580C",
		rimStroke:   "#CBD5E1",
		rimOpacity:  "0.30",
		shadowColor: "#090D16",
	}
)

var icons = []iconSpec{
	{
		document:   "icon/AppIcon.icon",
		output:     "resources/icon.png",
		trayOutput: "internal/app/tray/tray.png",
		plate:      "#161A22",
		mark:       prodPalette,
		macMark:    prodMacPalette,
	},
	{
		document: "icon/AppIcon-dev.icon",
		output:   "resources/icon-dev.png",
		plate:    "#EAEFF5",
		mark:     devPalette,
		macMark:  devPalette,
	},
}

const (
	canvasSize = 1024
	squircleN  = 4.2
)

func main() {
	for _, ic := range icons {
		assetsDir := filepath.Join(ic.document, "Assets")
		if err := os.MkdirAll(assetsDir, 0o755); err != nil {
			log.Fatal(err)
		}
		// 清理旧版三竖线图层，避免 Icon Composer 包残留无用文件。
		_ = os.Remove(filepath.Join(assetsDir, "bars.svg"))

		layers := map[string]string{
			"plate.svg": plateSVG(ic.plate),
			"mark.svg":  bladeSVG(ic.macMark, 0.74, 22, false),
		}
		for name, s := range layers {
			if err := os.WriteFile(filepath.Join(assetsDir, name), []byte(s), 0o644); err != nil {
				log.Fatal(err)
			}
		}

		// Windows / Linux 主图标：无方框异形轮廓，约占画布 84% 高度，与系统原生应用体量一致。
		if err := renderSVGToPNG(bladeSVG(ic.mark, 1.0, 0, true), ic.output, 1024); err != nil {
			log.Fatal(err)
		}

		// Windows / Linux 通知区域托盘图标：64x64，去掉模糊阴影并微放大主体，确保 16px 依然锐利。
		if ic.trayOutput != "" {
			if err := renderSVGToPNG(bladeSVG(ic.mark, 1.09, 0, false), ic.trayOutput, 64); err != nil {
				log.Fatal(err)
			}
		}
	}
}

// bladeSVG 绘制 M2（钛金刃播放 L）：左竖与左下斜刃拼成锐利 L，右上悬浮朱红光刃补全播放三角。
// scale 控制主体在 1024 画布上的缩放比例；dx 做光学水平微调；withShadow 为主程序图标添加柔和投影。
func bladeSVG(p bladePalette, scale, dx float64, withShadow bool) string {
	// 严格共线的 30° 等边播放三角基准（A=(168,86), B=(168,938), C=(906,512)）：
	//   上外缘 y = 86  + (x - 168) * tan(30°)
	//   下外缘 y = 938 - (x - 168) * tan(30°)
	// 左竖刃（x=168..324）与下斜刃在底角 B(168,938)→(324,691) 做 60° 精准折缝；
	// 右上朱红光刃严格沿上外缘共线延伸（x=394..898），与左竖刃留出 70px 锐利间隙，
	// 并在右尖与下斜刃无缝收口，无凸点、无外溢阴影、无双描边。
	filterAttr := ""
	filterDef := ""
	if withShadow {
		filterAttr = ` filter="url(#drop)"`
		filterDef = fmt.Sprintf(`
<filter id="drop" x="-12%%" y="-12%%" width="124%%" height="124%%">
  <feDropShadow dx="0" dy="14" stdDeviation="16" flood-color="%s" flood-opacity="0.24"/>
</filter>`, p.shadowColor)
	}

	cx, cy := 512.0, 512.0
	tx := cx*(1-scale) + dx
	ty := cy * (1 - scale)
	transform := fmt.Sprintf(` transform="translate(%s,%s) scale(%s)"`, n(tx), n(ty), n(scale))

	// 下斜刃路径（复用为 clipPath，确保折缝阴影与右尖接触阴影严丝合缝不外溢）。
	footPath := `M 184 934 L 892 525 C 906 517, 906 497, 892 489 L 792 431 L 324 691 L 168 914 C 168 930, 175 939, 184 934 Z`
	// 左竖刃路径（顶缘严格沿 y = 86 + (x-168)*tan(30°) 斜切）。
	vertPath := `M 168 106 C 168 90, 184 80, 198 88 L 324 161 L 324 691 L 184 934 C 174 934, 168 924, 168 910 Z`
	// 完整外轮廓 L 路径（仅用于浅色背景下的极细外描边，不在内部折缝产生双线）。
	lOutlinePath := `M 168 106 C 168 90, 184 80, 198 88 L 324 161 L 324 691 L 792 431 L 892 489 C 906 497, 906 517, 892 525 L 184 934 C 174 934, 168 924, 168 910 Z`
	// 右上悬浮朱红光刃（上缘与左竖刃顶缘严格共线，左端干净斜切收口，右端与右尖平顺契合）。
	beamPath := `M 396 234 C 396 220, 411 211, 423 218 L 892 489 C 906 497, 906 517, 892 525 L 860 543 C 844 552, 825 552, 809 543 L 407 311 C 400 307, 396 299, 396 291 Z`

	body := fmt.Sprintf(`<defs>
<linearGradient id="vert" x1="168" y1="86" x2="340" y2="938" gradientUnits="userSpaceOnUse">
  <stop offset="0%%" stop-color="%s"/>
  <stop offset="55%%" stop-color="%s"/>
  <stop offset="100%%" stop-color="%s"/>
</linearGradient>
<linearGradient id="foot" x1="168" y1="938" x2="906" y2="512" gradientUnits="userSpaceOnUse">
  <stop offset="0%%" stop-color="%s"/>
  <stop offset="50%%" stop-color="%s"/>
  <stop offset="100%%" stop-color="%s"/>
</linearGradient>
<linearGradient id="beam" x1="396" y1="215" x2="906" y2="525" gradientUnits="userSpaceOnUse">
  <stop offset="0%%" stop-color="%s"/>
  <stop offset="58%%" stop-color="%s"/>
  <stop offset="100%%" stop-color="%s"/>
</linearGradient>
<linearGradient id="crease" x1="324" y1="736" x2="452" y2="736" gradientUnits="userSpaceOnUse">
  <stop offset="0%%" stop-color="#0B1120" stop-opacity="0.34"/>
  <stop offset="100%%" stop-color="#0B1120" stop-opacity="0"/>
</linearGradient>
<linearGradient id="apexShadow" x1="816" y1="538" x2="732" y2="594" gradientUnits="userSpaceOnUse">
  <stop offset="0%%" stop-color="#0B1120" stop-opacity="0.28"/>
  <stop offset="100%%" stop-color="#0B1120" stop-opacity="0"/>
</linearGradient>
<linearGradient id="beamHi" x1="416" y1="224" x2="884" y2="494" gradientUnits="userSpaceOnUse">
  <stop offset="0%%" stop-color="#FFFFFF" stop-opacity="0.32"/>
  <stop offset="100%%" stop-color="#FFFFFF" stop-opacity="0"/>
</linearGradient>
<clipPath id="footClip">
  <path d="%s"/>
</clipPath>%s
</defs>
<g%s%s>
  <!-- 1) Lower ascending L-blade + clipped fold/contact shadows -->
  <path d="%s" fill="url(#foot)"/>
  <g clip-path="url(#footClip)">
    <rect x="324" y="620" width="136" height="280" fill="url(#crease)"/>
    <polygon points="710,456 910,456 910,610 660,610" fill="url(#apexShadow)"/>
  </g>

  <!-- 2) Tall vertical L-blade -->
  <path d="%s" fill="url(#vert)"/>
  <path d="M 178 112 L 178 902" stroke="#FFFFFF" stroke-opacity="0.36" stroke-width="6" stroke-linecap="round"/>

  <!-- Single clean outer rim around the unified L (zero internal seam stroke) -->
  <path d="%s" fill="none" stroke="%s" stroke-opacity="%s" stroke-width="3.5" stroke-linejoin="round"/>

  <!-- 3) Floating vermilion-coral Play light-blade (collinear with top edge, flush apex) -->
  <path d="%s" fill="url(#beam)"/>
  <path d="M 424 226 L 882 490" stroke="url(#beamHi)" stroke-width="6" stroke-linecap="round"/>
</g>`,
		p.vertTop, p.vertMid, p.vertBot,
		p.footLow, p.footMid, p.footHi,
		p.beamTop, p.beamMid, p.beamBot,
		footPath,
		filterDef,
		filterAttr, transform,
		footPath,
		vertPath,
		lOutlinePath, p.rimStroke, p.rimOpacity,
		beamPath,
	)
	return svg(body)
}

// plateSVG 是一块铺满画布的超椭圆底板，供 macOS Icon Composer 使用。
func plateSVG(fill string) string {
	d := squirclePath(canvasSize, 0)
	return svg(fmt.Sprintf(`<defs>
<linearGradient id="sheen" x1="0" y1="0" x2="0" y2="1">
  <stop offset="0" stop-color="#FFFFFF" stop-opacity="0.09"/>
  <stop offset="0.55" stop-color="#FFFFFF" stop-opacity="0"/>
</linearGradient>
</defs>
<path d="%s" fill="%s"/>
<path d="%s" fill="url(#sheen)"/>`, d, fill, d))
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
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="1024" height="1024">` + "\n" + body + "\n</svg>\n"
}

func n(v float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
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
