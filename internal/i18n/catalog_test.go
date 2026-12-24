package i18n

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/11ximi/lite-kit/i18n/i18ncheck"
)

// 所有待翻译文本必须有简体中文译文，且格式占位符保持一致。
func TestCatalogHasEveryKey(t *testing.T) {
	i18ncheck.CheckCatalog(t, i18ncheck.Options{
		Dirs:         []string{filepath.Join("..", "..", "internal")},
		Translations: zhCN,
		MinKeys:      100,
		ExtraKeys: []string{
			"just now", "a minute ago", "%d minutes ago",
			"an hour ago", "%d hours ago", "yesterday", "%d days ago",
		},
	})
}

// 界面文案通过词条翻译，歌词等数据允许包含中文。
func TestNoChineseInCode(t *testing.T) {
	i18ncheck.CheckNoChineseInCode(t, i18ncheck.Options{
		Dirs:            []string{filepath.Join("..", "..", "internal")},
		SkipChineseDirs: []string{"internal/i18n", "internal/lyrics"},
	})
}

// 不支持的语言回退英文，切换语言立即生效。
func TestSwitchingLanguage(t *testing.T) {
	defer SetLanguage(English)
	SetLanguage(Chinese)
	if got := T("1 song"); got != "1 首" {
		t.Errorf("Chinese: %q", got)
	}
	SetLanguage("fr")
	if got := T("1 song"); got != "1 song" || Language() != English {
		t.Errorf("another language: %q, %s", got, Language())
	}
	if got := T("no such text"); got != "no such text" {
		t.Errorf("a text without a translation: %q", got)
	}
}

// 上下文区分不同含义的同一原文，英文仍显示原文。
func TestTextInContext(t *testing.T) {
	defer SetLanguage(English)
	SetLanguage(Chinese)
	if got := T("Save"); got != "保存" {
		t.Errorf("Save: %q", got)
	}
	if got := TC("Save", "library"); got != "收藏" {
		t.Errorf("Save to the library: %q", got)
	}
	SetLanguage(English)
	if got := TC("Save", "library"); got != "Save" {
		t.Errorf("English: %q", got)
	}
}

// 相对时间与日期随当前语言切换。
func TestDatesAndAgo(t *testing.T) {
	defer SetLanguage(English)
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	SetLanguage(Chinese)
	if got := Ago(now.Add(-30*time.Second), now); got != "刚刚" {
		t.Errorf("just now: %q", got)
	}
	if got := Ago(now.Add(-5*time.Minute), now); got != "5 分钟前" {
		t.Errorf("minutes: %q", got)
	}
	if got := Date(now); got != "6月15日" {
		t.Errorf("date: %q", got)
	}
	if got := Today(now); got != "6月15日 星期一" {
		t.Errorf("today: %q", got)
	}
	SetLanguage(English)
	if got := Date(now); got != "June 15" {
		t.Errorf("en date: %q", got)
	}
	if got := Today(now); got != "Monday, June 15" {
		t.Errorf("en today: %q", got)
	}
}
