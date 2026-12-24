// Package i18n 以英文原文为键提供翻译，底层复用 github.com/11ximi/lite-kit/i18n。
package i18n

import (
	"fmt"
	"time"

	kiti18n "github.com/11ximi/lite-kit/i18n"
)

const (
	// System 表示跟随系统语言。
	System  = kiti18n.System
	English = kiti18n.English
	Chinese = kiti18n.Chinese
)

// Languages 使用各语言自己的名称。
var Languages = kiti18n.Languages

var catalog = kiti18n.New(zhCN)

// Resolve 优先使用指定语言，否则按系统偏好选择；中文变体统一使用简体，其他语言回退英文。
func Resolve(setting string, preferred []string) string {
	return kiti18n.Resolve(setting, preferred)
}

// SetLanguage 切换后续翻译使用的语言，不支持的语言回退英文。
func SetLanguage(code string) { catalog.SetLanguage(code) }

// Language 返回当前界面语言。
func Language() string { return catalog.Language() }

// T 返回当前语言的译文。
func T(text string) string { return catalog.T(text) }

// Translate 返回指定语言代码对应的译文，不改变当前全局语言。
func Translate(lang, text string) string { return catalog.Translate(lang, text) }

// TC 按上下文区分同一原文的译法，词条键为 "text|context"。
func TC(text, context string) string { return catalog.TC(text, context) }

// Tf 翻译后填入格式参数；译文改变参数顺序时须使用 %[2]d 等索引。
func Tf(format string, args ...any) string { return catalog.Tf(format, args...) }

// N 标记延迟翻译的文本，原样返回，展示时再调用 T。
func N(text string) string { return catalog.N(text) }

// Ago 返回距今时间。
func Ago(t, now time.Time) string { return catalog.Ago(t, now) }

// Date 返回月日。
func Date(t time.Time) string { return catalog.Date(t) }

// Today 返回用于页面标题的日期。
func Today(t time.Time) string { return catalog.Today(t) }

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
