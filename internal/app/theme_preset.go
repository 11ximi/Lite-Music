package app

import (
	kittheme "github.com/11ximi/lite-kit/theme"
	"github.com/egoist/mygo/style"
)

// legacyThemeAppearance 保留历史经典主题的深浅外观映射，用于一次性迁移旧配置；
// 完整经典主题表已移除，不再维护冗余配色数据。
var legacyThemeAppearance = map[string]string{
	"catppuccin-latte":   "light",
	"github-light":       "light",
	"solarized-light":    "light",
	"rose-pine-dawn":     "light",
	"opaque-glass-light": "light",
	"everforest-dark":    "dark",
	"kanagawa-wave":      "dark",
	"rose-pine":          "dark",
	"ayu-mirage":         "dark",
	"opaque-glass":       "dark",
	"one-dark-pro":       "dark",
	"catppuccin-mocha":   "dark",
	"nord":               "dark",
	"gruvbox-dark":       "dark",
	"tokyo-night":        "dark",
	"dracula":            "dark",
}

// migrateThemePreset 把旧版经典主题选择映射到保留的浅色/深色外观，并清除预设 ID。
// 已移除的预设不再覆盖外壳、玻璃或语义色，避免旧配置继续掩盖透明玻璃。
func migrateThemePreset(s *settings) {
	if s.ThemePreset == "" {
		return
	}
	if s.ThemePreset != "arc" && (s.Appearance == "" || s.Appearance == "system") {
		if appearance, ok := legacyThemeAppearance[s.ThemePreset]; ok {
			s.Appearance = appearance
		}
	}
	s.ThemePreset = ""
}

func normalizeAccentHex(raw string) (string, bool) {
	norm := kittheme.NormalizeAccent(raw)
	return norm, norm != ""
}

// applyAccentPalette 只覆盖强调色及其焦点/选中点缀，保留语义状态色和中性玻璃表面。
func applyAccentPalette(p palette, accent style.Color) palette {
	p.accent = accent
	p.focus = accent
	if contrastRatio(style.Hex("#ffffff"), accent) >= 4.5 {
		p.onAccent = style.Hex("#ffffff")
	} else {
		p.onAccent = style.Hex("#1b1e1e")
	}
	p.selected = accent.Alpha(0.12).Over(p.surface)
	return p
}

func accentPalette(p palette, raw string) palette {
	hex, ok := normalizeAccentHex(raw)
	if !ok {
		return p
	}
	return applyAccentPalette(p, style.Hex(hex))
}

func contrastRatio(a, b style.Color) float64 {
	return kittheme.ContrastRatio(a.R, a.G, a.B, b.R, b.G, b.B)
}
