// Package i18n 以英文原文为键提供翻译，调用处使用字面量，便于检查译文是否齐全。
package i18n

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

const (
	// System 表示跟随系统语言。
	System  = "system"
	English = "en"
	Chinese = "zh-CN"
)

// Languages 使用各语言自己的名称。
var Languages = []struct{ Code, Name string }{
	{English, "English"},
	{Chinese, "简体中文"},
}

// Resolve 优先使用指定语言，否则按系统偏好选择；中文变体统一使用简体，其他语言回退英文。
func Resolve(setting string, preferred []string) string {
	if setting == English || setting == Chinese {
		return setting
	}
	for _, tag := range preferred {
		base, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(tag, "_", "-")), "-")
		switch base {
		case "zh":
			return Chinese
		case "en":
			return English
		}
	}
	return English
}

var language atomic.Pointer[string]

// SetLanguage 切换后续翻译使用的语言，不支持的语言回退英文。
func SetLanguage(code string) {
	if code != Chinese {
		code = English
	}
	language.Store(&code)
}

// Language 返回当前界面语言。
func Language() string {
	if l := language.Load(); l != nil {
		return *l
	}
	return English
}

// T 返回当前语言的译文。
func T(text string) string {
	if Language() == Chinese {
		if zh, ok := zhCN[text]; ok {
			return zh
		}
	}
	return text
}

// TC 按上下文区分同一原文的译法，词条键为 "text|context"。
func TC(text, context string) string {
	if Language() == Chinese {
		if zh, ok := zhCN[text+"|"+context]; ok {
			return zh
		}
	}
	return text
}

// Tf 翻译后填入格式参数；译文改变参数顺序时须使用 %[2]d 等索引。
func Tf(format string, args ...any) string {
	return fmt.Sprintf(T(format), args...)
}

// N 标记延迟翻译的文本，原样返回，展示时再调用 T。
func N(text string) string { return text }

// Ago 返回距今时间。
func Ago(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return T("just now")
	case d < 2*time.Minute:
		return T("a minute ago")
	case d < time.Hour:
		return Tf("%d minutes ago", int(d/time.Minute))
	case d < 2*time.Hour:
		return T("an hour ago")
	case d < 24*time.Hour:
		return Tf("%d hours ago", int(d/time.Hour))
	case d < 48*time.Hour:
		return T("yesterday")
	case d < 30*24*time.Hour:
		return Tf("%d days ago", int(d/(24*time.Hour)))
	}
	if t.Year() == now.Year() {
		return Date(t)
	}
	return t.Format("2006-01-02")
}

// Date 返回月日及星期。
func Date(t time.Time) string {
	if Language() == Chinese {
		return fmt.Sprintf("%d月%d日", t.Month(), t.Day())
	}
	return fmt.Sprintf("%s %d", t.Month(), t.Day())
}

// Today 返回用于页面标题的日期。
func Today(t time.Time) string {
	if Language() == Chinese {
		return Date(t) + " " + [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[t.Weekday()]
	}
	return t.Weekday().String() + ", " + Date(t)
}

// Songs 返回歌曲数量文案。
func Songs(n int) string {
	if n == 1 {
		return T("1 song")
	}
	return Tf("%d songs", n)
}

// Count 按当前语言缩写较大的数字。
func Count(n int) string {
	if Language() == Chinese {
		switch {
		case n >= 1e8:
			return fmt.Sprintf("%.1f亿", float64(n)/1e8)
		case n >= 1e4:
			return fmt.Sprintf("%.1f万", float64(n)/1e4)
		}
		return fmt.Sprint(n)
	}
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1fB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1e4:
		return fmt.Sprintf("%.1fK", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}
