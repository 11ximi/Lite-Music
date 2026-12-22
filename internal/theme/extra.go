package theme

import "strings"

// Extra 提供经典主题之外的可选配色；与 Themes 分开维护，避免改动生成文件。
var Extra = []Theme{
	{ID: "catppuccin-latte", Name: "Catppuccin Latte", Appearance: "light", Page: "#eff1f5", Sidebar: "#e6e9ef", Surface: "#ffffff", Raise: "#dce0e8", Border: "#ccd0da", Text: "#4c4f69", Muted: "#6c6f85", Accent: "#8839ef", Success: "#40a02b", Warning: "#df8e1d", Danger: "#d20f39", Selection: "#ccd0da"},
	{ID: "github-light", Name: "GitHub Light", Appearance: "light", Page: "#ffffff", Sidebar: "#f6f8fa", Surface: "#ffffff", Raise: "#f3f4f6", Border: "#d0d7de", Text: "#1f2328", Muted: "#59636e", Accent: "#0969da", Success: "#1a7f37", Warning: "#9a6700", Danger: "#d1242f", Selection: "#ddf4ff"},
	{ID: "solarized-light", Name: "Solarized Light", Appearance: "light", Page: "#fdf6e3", Sidebar: "#eee8d5", Surface: "#fffbf0", Raise: "#eee8d5", Border: "#d3cbb7", Text: "#073642", Muted: "#586e75", Accent: "#268bd2", Success: "#2aa198", Warning: "#b58900", Danger: "#dc322f", Selection: "#eee8d5"},
	{ID: "rose-pine-dawn", Name: "Rosé Pine Dawn", Appearance: "light", Page: "#faf4ed", Sidebar: "#fffaf3", Surface: "#fffaf3", Raise: "#f2e9e1", Border: "#dfdad9", Text: "#575279", Muted: "#797593", Accent: "#907aa9", Success: "#56949f", Warning: "#ea9d34", Danger: "#b4637a", Selection: "#f2e9e1"},
	{ID: "everforest-dark", Name: "Everforest Dark", Appearance: "dark", Page: "#2d353b", Sidebar: "#232a2e", Surface: "#343f44", Raise: "#3d484d", Border: "#475258", Text: "#d3c6aa", Muted: "#9da9a0", Accent: "#a7c080", Success: "#a7c080", Warning: "#dbbc7f", Danger: "#e67e80", Selection: "#3d484d"},
	{ID: "kanagawa-wave", Name: "Kanagawa Wave", Appearance: "dark", Page: "#1f1f28", Sidebar: "#16161d", Surface: "#2a2a37", Raise: "#363646", Border: "#54546d", Text: "#dcd7ba", Muted: "#9a9ba5", Accent: "#7e9cd8", Success: "#98bb6c", Warning: "#e6c384", Danger: "#e82424", Selection: "#363646"},
	{ID: "rose-pine", Name: "Rosé Pine", Appearance: "dark", Page: "#191724", Sidebar: "#1f1d2e", Surface: "#26233a", Raise: "#403d52", Border: "#524f67", Text: "#e0def4", Muted: "#908caa", Accent: "#c4a7e7", Success: "#9ccfd8", Warning: "#f6c177", Danger: "#eb6f92", Selection: "#403d52"},
	{ID: "ayu-mirage", Name: "Ayu Mirage", Appearance: "dark", Page: "#1f2430", Sidebar: "#171a21", Surface: "#242936", Raise: "#2d3441", Border: "#3a4252", Text: "#cccac2", Muted: "#8a9199", Accent: "#73d0ff", Success: "#bae67e", Warning: "#ffd173", Danger: "#f28779", Selection: "#2d3441"},
	{ID: "opaque-glass", Name: "Opaque Glass", Appearance: "dark", Opaque: true, Page: "#1d232b", Sidebar: "#181d24", Surface: "#252d38", Raise: "#303a48", Border: "#3a4656", Text: "#e7edf4", Muted: "#93a1b3", Accent: "#6fb3ff", Success: "#68d391", Warning: "#f6c177", Danger: "#ff7b86", Selection: "#33465c"},
	{ID: "opaque-glass-light", Name: "Opaque Glass Light", Appearance: "light", Opaque: true, Page: "#eef3f7", Sidebar: "#e1e8ef", Surface: "#f9fcff", Raise: "#e8eff5", Border: "#c9d5e2", Text: "#17212b", Muted: "#526274", Accent: "#2563eb", Success: "#18794e", Warning: "#a35a00", Danger: "#c92a2a", Selection: "#dbeafe"},
}

var AccentPresets = []string{"#5E8BFF", "#8B7CFF", "#2DB7A3", "#F59E0B", "#FF6B81", "#38B26F", "#E05D5D", "#C084FC"}

func ValidAccent(s string) bool {
	if s == "" {
		return true
	}
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, ch := range s[1:] {
		if !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f' || ch >= 'A' && ch <= 'F') {
			return false
		}
	}
	return true
}

func NormalizeAccent(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || !ValidAccent(s) {
		return ""
	}
	return strings.ToUpper(s)
}
