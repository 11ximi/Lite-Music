package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/lyrics"
	"github.com/11ximi/lite-music/internal/music"
	"github.com/11ximi/lite-music/internal/speech"
)

// captionsPane 以歌词形式显示本机转写的节目字幕，未安装模型时提供下载入口。
func (a *app) captionsPane(tr *music.Track, _ float32) {
	c := ui.Current()
	pl := a.pl
	cs := &a.captions

	type captionsViewKey struct {
		model  uint64
		play   uint64
		h      float32
		active bool
	}
	ui.DynamicOn(func() captionsViewKey {
		return captionsViewKey{
			model:  a.watchModel(),
			play:   a.watchPlay(),
			h:      c.Size().Get().Height,
			active: c.WindowActive().Get(),
		}
	}, func(k captionsViewKey) {
		if !a.modelReady() {
			a.modelCard()
			return
		}
		if !a.settings.Captions {
			a.captionsNote(T("Captions are off"), T("Turn On Captions"), func() {
				a.settings.Captions = true
				a.saveSettings()
				a.syncCaptions()
				a.modelChanged()
			})
			return
		}
		// 播放器尚未通知节目切换时，应用持有的仍是上一集状态，不能显示。
		var lines []lyrics.Line
		if cs.program == captionKey(tr) {
			lines = cs.lines
		}
		pos := pl.Position()
		if len(lines) == 0 {
			switch {
			case cs.program != captionKey(tr):
				a.captionsNote(T("Recognizing…"), "", nil)
			case cs.failed == cs.program:
				a.captionsNote(T("Couldn't make captions"), T("Retry"), func() {
					cs.failed = ""
					a.syncCaptions()
					a.modelChanged()
				}, true)
			case a.captionsWritten():
				a.captionsNote(T("No speech found in this episode"), "", nil)
			default:
				a.captionsNote(T("Recognizing…"), "", nil)
			}
			return
		}
		cur := lyrics.Index(lines, pos)
		// 暂停时保留当前行高亮，但跳转到尚未转写区域后不能沿用旧行。
		if cur >= 0 && pos >= lines[cur].End && a.captionsWriting(pos) {
			cur = -1
		}
		if pl.Playing() && k.active {
			if i := lyrics.Index(lines, pos); i+1 < len(lines) {
				cancel := c.After(lines[i+1].At-pos+20*time.Millisecond, func() {
					a.playChanged()
					a.modelChanged()
				})
				ui.OnCleanup(cancel)
			}
		}
		key := tr.Source + "\x00" + tr.ID
		if a.lyricTrack != key {
			a.lyricTrack, a.lyricAt = key, -2
			a.lyricScroll, a.lyricGlide = ui.NewScrollState(), lyricGlide{}
		}
		lyricScroll := ensureScroll(&a.lyricScroll)
		scroll := verticalScrollView().Key("captions").Style(style.Grow(1), style.Padding(0, 8, k.h*0.5, 0)).TrackScroll(lyricScroll)
		a.timedLines(scroll, lines, pos, cur, linesStyle{size: 24, weight: 700, lineHeight: 1.4}, func() {
			if cs.work != nil {
				ui.Text(T("Recognizing…")).Style(
					style.FontSize(libraryTextSize(14)), style.FontWeight(600), style.TextColor(a.pal.muted),
					style.Padding(16, 12),
				)
			}
		})
	})
}

// captionsNote 在面板中央显示状态，并按需提供操作按钮；错误态使用强调色与就地重试。
func (a *app) captionsNote(text, button string, act func(), errorState ...bool) {
	p := a.pal
	color := p.muted
	if len(errorState) > 0 && errorState[0] {
		color = p.accent
	}
	ui.Column().Key("captions-note").Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Padding(0, 16), style.Gap(16)).Children(func() {
		ui.Text(text).Style(
			style.FontSize(libraryTextSize(22)), style.FontWeight(600), style.TextColor(color),
			style.TextAlign(style.Center),
		)
		// 始终保留同一操作槽位，失败/重试/识别中文案不上下跳动。
		ui.Box().Style(style.Height(36), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if button != "" {
				a.npActionButton(nil, button, true, 14).OnClick(func() {
					if act != nil {
						act()
					}
				})
			}
		})
	})
}

// modelCard 提供模型下载并显示进度。
func (a *app) modelCard() {
	m := &a.captions.model
	p := a.pal
	verticalScrollView().Key("caption-model-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			a.modelCardBody(m, p)
		})
	})
}

func (a *app) modelCardBody(m *modelState, p palette) {
	ui.Column().Style(
		style.Gap(14), style.Padding(20, 12, 48, 12), style.MaxWidth(440),
	).Children(func() {
		ui.Text(T("Captions for Podcasts")).Style(
			style.FontSize(libraryTextSize(24)), style.FontWeight(700), style.TextColor(p.text),
		)
		ui.Text(Tf("Download the speech recognition model, about %s, and episodes are written down on this device as they play, scrolling like lyrics. Click a line to go there. The audio is never uploaded.", megabytes(speech.ModelSize()))).
			Style(style.FontSize(libraryTextSize(14)), style.LineHeight(1.6), style.TextColor(p.muted))
		if m.downloading {
			share := float32(0)
			if m.total > 0 {
				share = float32(m.done) / float32(m.total)
			}
			ui.Box().Style(style.Height(6), style.Radius(3), style.Background(p.hover), style.Margin(6, 0, 0, 0)).Children(func() {
				ui.Box().Style(style.Height(6), style.Radius(3), style.Width(style.Percent(share*100)), style.Background(p.accent))
			})
			ui.Row().Style(style.Align(style.Center)).Children(func() {
				ui.Text(Tf("Downloading %s / %s", megabytes(m.done), megabytes(m.total))).Style(
					style.FontSize(libraryTextSize(12.5)), style.FontFeatures("tnum"), style.TextColor(p.muted),
				)
				ui.Spacer()
				a.npActionButton(nil, T("Cancel"), false, 13).OnClick(func() {
					a.cancelModelDownload()
					a.modelChanged()
				})
			})
			return
		}
		if m.err != "" {
			ui.Text(m.err).Style(style.FontSize(libraryTextSize(13)), style.TextColor(p.accent))
		}
		label := T("Download Model")
		if m.err != "" {
			label = T("Retry")
		}
		ui.Row().Style(style.Margin(6, 0, 0, 0)).Children(func() {
			a.npActionButton(nil, label, true, 14).OnClick(func() {
				a.startModelDownload()
				a.modelChanged()
			})
		})
	})
}

// megabytes 按大小选择 MB 或 GB。
func megabytes(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%d MB", n>>20)
}

func (a *app) captionSettings(pal *ui.Signal[palette], row settingsRow) {
	m := &a.captions.model
	s := &a.settings
	row(T("Podcast Captions"), T("Writes down episodes on this device as they play, into captions that scroll. Uses a little more power."), func() {
		a.settingsSwitch(pal, "captions", T("Podcast Captions"), func() bool {
			return s.Captions
		}, func() bool {
			return !a.modelReady()
		}, func(on bool) {
			s.Captions = on
			a.changed()
			a.syncCaptions()
			a.modelChanged()
		})
	}, settingsRowToggleOption())
	var desc string
	switch {
	case m.downloading:
		desc = Tf("Downloading %s / %s", megabytes(m.done), megabytes(m.total))
	case a.modelReady():
		desc = Tf("Qwen3-ASR, downloaded, taking %s", megabytes(speech.ModelSize()))
	default:
		desc = Tf("Qwen3-ASR, about %s, which captions need", megabytes(speech.ModelSize()))
	}
	row(T("Speech Recognition Model"), desc, func() {
		switch {
		case m.downloading:
			a.settingsActionButton(pal, settingsButtonSecondary, "model", T("Cancel"), iconX, nil, func() {
				a.cancelModelDownload()
				a.modelChanged()
			})
		case a.modelReady():
			a.settingsActionButton(pal, settingsButtonGhost, "model", T("Delete"), iconTrash, nil, func() {
				a.deleteModel()
				a.modelChanged()
			})
		default:
			a.settingsActionButton(pal, settingsButtonPrimary, "model", T("Download"), iconDownload, nil, func() {
				a.startModelDownload()
				a.modelChanged()
			})
		}
	})
}
