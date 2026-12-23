package app

import (
	"math"
	"strings"

	"github.com/egoist/mygo/style"

	"github.com/YisuCoder/Lite-Music/internal/theme"
)

// migrateThemePreset 把旧版经典主题选择映射到保留的浅色/深色外观，并清除预设 ID。
// 已移除的预设不再覆盖外壳、玻璃或语义色，避免旧配置继续掩盖透明玻璃。
func migrateThemePreset(s *settings) {
	if s.ThemePreset == "" {
		return
	}
	if s.ThemePreset != "arc" {
		if t, ok := theme.Lookup(s.ThemePreset); ok && (s.Appearance == "" || s.Appearance == "system") {
			switch t.Appearance {
			case "light":
				s.Appearance = "light"
			case "dark":
				s.Appearance = "dark"
			}
		}
	}
	s.ThemePreset = ""
}

func normalizeAccentHex(raw string) (string, bool) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if len(raw) != 7 || raw[0] != '#' {
		return "", false
	}
	for _, r := range raw[1:] {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return "", false
		}
	}
	return raw, true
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
	lum := func(c style.Color) float64 {
		channel := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
	}
	x, y := lum(a), lum(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}
