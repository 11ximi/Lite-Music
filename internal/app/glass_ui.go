package app

import (
	"runtime"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// glassFallback 报告平台是否用着色器玻璃代替系统材质。Windows 11 22H2 之前
// 的窗口没有系统材质，铺不透明面板会让侧栏和窗口背景连成一片。
var glassFallback = runtime.GOOS == "windows"

// glassPanes 报告是否给侧栏铺自绘玻璃。窗口没有系统材质时只能自绘；有系统材质
// 时系统模糊的是窗口后面的桌面，而壁纸是画在窗口里的内容，交给系统只会得到
// 一层染色，所以有壁纸时仍自绘，两个平台上的壁纸都一样磨砂着透出来。
func glassPanes(wallpaper bool) bool {
	return glassPanesOf(ui.Current(), wallpaper)
}

func glassPanesOf(c *ui.Context, wallpaper bool) bool {
	return glassFallback && (!c.Vibrancy().Get() || wallpaper)
}

// sidebarGlass 是侧栏的玻璃面板：壁纸在它后面时被模糊着透出来；没有壁纸时
// 用侧栏底色轻染，避免浅色主题里玻璃把侧栏染成和内容一样的白。
// 在透明玻璃材质下，将材质不透明度映射为着色器玻璃的清晰度与底色着色，让
// Windows 10 和壁纸模式同样响应同一滑杆，同时保留足够的模糊和对比度。
func sidebarGlass(p palette, wallpaper bool, s settings) ui.Material {
	if s.materialMode() != "glass" {
		if wallpaper {
			return glass.Glass{}
		}
		return glass.Glass{Tint: p.sidebar.Alpha(0.85)}
	}
	t := s.materialStrength()
	if wallpaper {
		const defaultT = float32((materialDefaultOpacity - materialMinOpacity) / (materialMaxOpacity - materialMinOpacity))
		if t < defaultT {
			// 共享外壳比独立侧栏面积更大，上限取 0.2，低不透明度下也保持足够的壁纸压暗与模糊。
			clarity := (1 - t/defaultT) * 0.2
			return glass.Glass{Clarity: clarity}
		}
		extra := (t - defaultT) / (1 - defaultT)
		if extra <= 0 {
			return glass.Glass{}
		}
		return glass.Glass{Tint: p.sidebar.Alpha(0.60 * extra)}
	}
	return glass.Glass{
		Tint:    p.sidebar.Alpha(0.18 + 0.32*t),
		Clarity: 0.55 * (1 - t),
	}
}

// wallpaperShellMaterial 是壁纸模式下主窗外壳的材质：保留清晰壁纸，只叠一层
// 半透明主题染色。官方玻璃的固定明度映射和整窗染色会把照片色相压成接近纯色，
// 自定义插画壁纸也会丢失线稿细节，改由可见度控制染色强度，既让壁纸真正可见，
// 也让正文文字保持足够对比度。
type wallpaperShellMaterial struct {
	wash style.Color
}

func (m wallpaperShellMaterial) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	// 自定义壁纸保留清晰画面与线稿细节，只叠一层半透明主题染色。
	p.FillRadii(box, radii, m.wash)
}

// wallpaperVisibilityValue 把设置中的可见度夹到 0..1。
func (s settings) wallpaperVisibilityValue() float32 {
	return float32(min(max(s.WallpaperOpacity, 0), wallpaperMaxOpacity))
}

// wallpaperWashAlpha 按可见度返回主题染色不透明度：可见度越高，染色越淡，
// 壁纸色相与细节越清楚；最低可见度仍保留足够压暗或提亮以维持文字对比度。
// 亮色壁纸配浅色玻璃时本身已有足够亮度承载深色文字，使用更薄的染色。
func wallpaperWashAlpha(visibility float32, lightTone bool) float32 {
	v := min(max(visibility, 0), 1)
	if lightTone {
		return 0.50 - 0.28*v
	}
	return 0.84 - 0.22*v
}

// frostedPanelMaterial 给悬浮在壁纸上的控件面板加一层背景模糊与主题染色。
type frostedPanelMaterial struct {
	blur float32
	tint style.Color
}

func (m frostedPanelMaterial) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	glass.Blur{Radius: m.blur}.PaintMaterial(p, box, radii)
	p.FillRadii(box, radii, m.tint)
}

// wallpaperShell 按当前可见度计算整窗壁纸的半透明主题染色。材质不透明度
// 只轻微影响染色，避免壁纸在低不透明度时失去可读性。
func wallpaperShell(p palette, s settings, visibility float64, lightTone bool) ui.Material {
	t := s.materialStrength()
	wash := wallpaperWashAlpha(float32(visibility), lightTone) * (0.95 + 0.10*t)
	return wallpaperShellMaterial{
		wash: p.wallpaperWash().Alpha(min(wash, 0.9)),
	}
}

// nowPlayingPaper 返回播放页的整窗底色：沿用库页外壳染色叠加半透明内容
// 纸面，让自定义壁纸以与内容页相同的可见度透出；减少透明度或高对比时
// 内容纸面已是实色，直接返回不透明主题纸面。
func (a *app) nowPlayingPaper(p palette) style.Color {
	out := p.wallpaperWash()
	paper := p.contentPaper()
	if paper.A >= 255 {
		return out
	}
	wash := min(wallpaperWashAlpha(float32(a.settings.wallpaperVisibilityValue()), a.wallpaperLightTone())*(0.95+0.10*a.settings.materialStrength()), 0.9)
	alpha := 1 - (1-wash)*(1-float32(paper.A)/255)
	out.A = uint8(min(1, max(0, alpha))*255 + 0.5)
	return out
}

// wallpaperPanelTint 返回壁纸模式下悬浮/模态面板的主题托底色不透明度。
func wallpaperPanelTint(dark bool) float32 {
	if dark {
		return 0.84
	}
	return 0.86
}

// wallpaperPanelMaterial 为壁纸模式下的悬浮播放栏提供背景模糊和留白托底。
func (a *app) wallpaperPanelMaterial(c *ui.Context, p palette) ui.Material {
	if a.wallpaper.bmp == nil {
		return nil
	}
	prefs := c.Preferences()
	if prefs.ReduceTransparency || prefs.HighContrast {
		return nil
	}
	return frostedPanelMaterial{blur: 16, tint: p.raised.Alpha(wallpaperPanelTint(p.dark))}
}

// wallpaperSettingsGlass 报告设置模态在壁纸模式下是否透出壁纸。
func (a *app) wallpaperSettingsGlass(c *ui.Context) bool {
	if a.wallpaper.bmp == nil {
		return false
	}
	prefs := c.Preferences()
	return !prefs.ReduceTransparency && !prefs.HighContrast
}

// settingsModalScrim 在壁纸模式下减轻压暗，让选图后立即看到整窗壁纸变化。
func (a *app) settingsModalScrim(p palette) style.Color {
	if a.wallpaper.bmp != nil {
		if p.dark {
			return style.RGBA(0, 0, 0, 0.36)
		}
		return style.RGBA(0, 0, 0, 0.24)
	}
	return dialogScrim(p)
}

// panelTintAlpha 返回模态与浮层承托色的不透明度：浅色稍实、深色稍透，
// 让背景只留下环境色而不会和面板文字混在一起。
func panelTintAlpha(dark bool) float32 {
	if dark {
		return glassPanelTintDark
	}
	return glassPanelTintLight
}

// glassPanelMaterial 返回模态与浮层选项面板的玻璃材质。玻璃关闭、透明
// 降低或高对比时返回 nil，由面板自己的不透明主题面兜底。
func (a *app) glassPanelMaterial(c *ui.Context, p palette) ui.Material {
	if !windowMaterialAvailable || !a.settings.materialAdjustable() {
		return nil
	}
	prefs := c.Preferences()
	if prefs.ReduceTransparency || prefs.HighContrast {
		return nil
	}
	return glass.Glass{Tint: p.raised.Alpha(panelTintAlpha(p.dark))}
}

// floatingGlassMaterial 让已打开的浮层选项面板跟随主题与偏好更新材质。
func (a *app) floatingGlassMaterial(c *ui.Context, pal func() palette) func() ui.Material {
	return func() ui.Material {
		a.watchModel()
		return a.glassPanelMaterial(c, pal())
	}
}

// settingsModalGlass 报告设置模态是否启用玻璃：只有玻璃/透明材质且未开启
// 透明降低或高对比时生效。
func (a *app) settingsModalGlass(c *ui.Context) bool {
	if a.wallpaperSettingsGlass(c) {
		return true
	}
	if !windowMaterialAvailable || !a.settings.materialAdjustable() {
		return false
	}
	prefs := c.Preferences()
	return !prefs.ReduceTransparency && !prefs.HighContrast
}

// settingsSurfaceAlpha 返回壁纸模式下设置模态内容面板的薄染色不透明度。
func settingsSurfaceAlpha(dark bool) float32 {
	if dark {
		return 0.74
	}
	return 0.72
}
