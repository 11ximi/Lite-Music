// Package theme 提供内置配色主题。颜色值参考本机 Tern 主题选择器提取的 omp 主题，
// 只使用颜色数据，不包含 Tern 的代码、字体、图标或 CSS。
package theme

// Theme 是一套界面配色。所有字段都是 #rrggbb 形式。
type Theme struct {
	ID, Name                              string
	Appearance                            string
	Page, Sidebar, Surface, Raise, Border string
	Text, Muted, Accent, Selection        string
	Success, Warning, Danger              string
	// Opaque 标记该主题即使窗口支持背景材质也保持完全不透明。
	Opaque bool
}

// Builtin 判断是否为三种内置模式；system 跟随系统，light/dark 使用中性主题。
func Builtin(id string) bool { return id == "system" || id == "light" || id == "dark" }

// Valid 判断主题字符串是否可保存。
func Valid(id string) bool {
	if Builtin(id) {
		return true
	}
	_, ok := Lookup(id)
	return ok
}

// Default 是首次启动使用的主题（默认采用 Tern Dark 中性深色与蓝色强调）。
const Default = "dark"

// Normalize 把空值或未知主题回退为默认主题。
func Normalize(id string) string {
	if Valid(id) {
		return id
	}
	return Default
}

// Lookup 按 ID 查找 6 套经典主题之一。
func Lookup(id string) (Theme, bool) {
	for _, t := range Themes {
		if t.ID == id {
			return t, true
		}
	}
	for _, t := range Extra {
		if t.ID == id {
			return t, true
		}
	}
	return Theme{}, false
}

// IsDark 报告主题的固定外观；system 由调用方按系统外观决定。
func IsDark(id string, systemDark bool) bool {
	switch id {
	case "light":
		return false
	case "dark":
		return true
	case "system", "":
		return systemDark
	}
	if t, ok := Lookup(id); ok {
		return t.Appearance == "dark"
	}
	return true
}

// Resolve 返回用于绘制的配色。未知主题与 system 一样按系统外观回退。
func Resolve(id string, systemDark bool) Theme {
	switch id {
	case "light":
		return Light
	case "dark":
		return Dark
	case "", "system":
		if systemDark {
			return Dark
		}
		return Light
	}
	if t, ok := Lookup(id); ok {
		return t
	}
	return Resolve(Default, systemDark)
}

// Classic 返回设置页展示的 6 套经典主题，顺序固定。
var Classic = []string{"one-dark-pro", "catppuccin-mocha", "nord", "gruvbox-dark", "tokyo-night", "dracula"}
