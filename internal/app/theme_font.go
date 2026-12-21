package app

import (
	"runtime"
	"sort"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

const uiFallbackFont = "MiSans, HarmonyOS Sans SC, PingFang SC, Noto Sans SC, Source Han Sans CN, Segoe UI Variable Text, Segoe UI, Microsoft YaHei UI, Noto Sans CJK SC, sans-serif"

func validInterfaceFont(name string) bool {
	name = strings.TrimSpace(name)
	if len(name) > 64 {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == '"' || r == '\'' || r == ',' || r == ';' {
			return false
		}
	}
	return true
}

func interfaceFontStack(raw string) string {
	return interfaceFontStackFor(runtime.GOOS, raw)
}

func interfaceFontStackFor(goos, raw string) string {
	custom := strings.TrimSpace(raw)
	if custom == "" {
		// Windows matches lite-wsl's MiSans-first stack; other platforms keep
		// MyGo's platform default so Linux tests and native shells keep their
		// existing text metrics.
		if goos == "windows" {
			return uiFallbackFont
		}
		return ""
	}
	if !validInterfaceFont(custom) {
		return ""
	}
	return custom + ", " + uiFallbackFont
}

func (a *app) interfaceFontChoices() []string {
	if a.fontChoicesLoaded {
		return a.fontChoices
	}
	seen := map[string]bool{}
	choices := make([]string, 0)
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || !validInterfaceFont(name) {
			return
		}
		key := strings.ToLower(name)
		if seen[key] {
			return
		}
		seen[key] = true
		choices = append(choices, name)
	}
	add(a.settings.InterfaceFont)
	for _, family := range ui.FontFamilies() {
		add(family.Name)
	}
	sort.SliceStable(choices, func(i, j int) bool {
		return strings.ToLower(choices[i]) < strings.ToLower(choices[j])
	})
	a.fontChoices = choices
	a.fontChoicesLoaded = true
	return choices
}
