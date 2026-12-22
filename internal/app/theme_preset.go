package app

import (
	"math"
	"strings"

	"github.com/egoist/mygo/style"

	"github.com/YisuCoder/Lite-Music/internal/theme"
)

type themePreset struct {
	id, label string
	theme     theme.Theme
	swatches  []string
}

var arcThemePreset = themePreset{
	id:    "arc",
	label: "Arc Neutral",
	theme: theme.Theme{
		ID: "arc", Name: "Arc Neutral", Appearance: "dark",
		Page: "#1f2122", Sidebar: "#172f33", Surface: "#252829", Raise: "#2b2d2e", Border: "#394143",
		Text: "#f1f2f1", Muted: "#a9b2b0", Accent: "#f09a91", Selection: "#313b3d",
		Success: "#91c5a5", Warning: "#e7c27c", Danger: "#f09a91",
	},
	swatches: []string{"#f09a91", "#91c5a5", "#e7c27c", "#f09a91", "#f1f2f1", "#252829"},
}

// themePresets is rebuilt from the same Classic/Extra registry used by the
// theme resolver, while retaining Arc Neutral as Lite-Music's migration-safe default.
var themePresets = buildThemePresets()

func buildThemePresets() []themePreset {
	presets := []themePreset{arcThemePreset}
	appendTheme := func(t theme.Theme) {
		presets = append(presets, themePreset{
			id: t.ID, label: t.Name, theme: t,
			swatches: []string{t.Accent, t.Success, t.Warning, t.Danger, t.Text, t.Surface},
		})
	}
	for _, id := range theme.Classic {
		if t, ok := theme.Lookup(id); ok {
			appendTheme(t)
		}
	}
	for _, t := range theme.Extra {
		appendTheme(t)
	}
	return presets
}

func presetByID(id string) (themePreset, bool) {
	for _, p := range themePresets {
		if p.id == id {
			return p, true
		}
	}
	return themePreset{}, false
}

// opaqueTheme 报告当前主题是否要求忽略窗口透明材质。
func (a *app) opaqueTheme() bool {
	p, ok := presetByID(a.settings.ThemePreset)
	return ok && p.theme.Opaque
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

func applyAccentPalette(p palette, accent style.Color) palette {
	p.accent = accent
	p.danger = accent
	p.focus = accent
	if contrastRatio(style.Hex("#ffffff"), accent) >= 4.5 {
		p.onAccent = style.Hex("#ffffff")
	} else {
		p.onAccent = style.Hex("#1b1e1e")
	}
	p.selected = accent.Alpha(0.14).Over(p.surface)
	return p
}

func themePalette(p palette, id string) palette {
	if id == "" || id == "arc" {
		return p
	}
	preset, ok := presetByID(id)
	if !ok {
		return p
	}
	t := preset.theme
	p.dark = t.Appearance == "dark"
	p.opaque = t.Opaque
	p.bg = style.Hex(t.Page)
	p.sidebar = style.Hex(t.Sidebar)
	p.surface = style.Hex(t.Surface)
	p.raised = style.Hex(t.Raise)
	p.hairline = style.Hex(t.Border)
	p.controlBorder = style.Hex(t.Border)
	p.text = style.Hex(t.Text)
	p.muted = style.Hex(t.Muted)
	p.faint = p.muted
	p.accent = style.Hex(t.Accent)
	p.selected = style.Hex(t.Selection)
	p.success = style.Hex(t.Success)
	p.warning = style.Hex(t.Warning)
	p.danger = style.Hex(t.Danger)
	p.focus = p.accent
	if contrastRatio(style.Hex("#ffffff"), p.accent) >= 4.5 {
		p.onAccent = style.Hex("#ffffff")
	} else {
		p.onAccent = style.Hex("#1b1e1e")
	}
	if p.dark {
		p.hover = p.surface.Mix(style.Hex("#ffffff"), 0.08)
		p.press = p.surface.Mix(style.Hex("#ffffff"), 0.14)
		p.cardShade = style.RGBA(0, 0, 0, 0.42)
	} else {
		p.hover = p.surface.Mix(style.Hex("#000000"), 0.04)
		p.press = p.surface.Mix(style.Hex("#000000"), 0.08)
		p.cardShade = style.RGBA(20, 32, 34, 0.14)
	}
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
