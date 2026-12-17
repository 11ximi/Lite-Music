package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/speech"
)

// captionsPane 以歌词形式显示本机转写的节目字幕，未安装模型时提供下载入口。
func (a *app) captionsPane(tr *music.Track, _ float32) {
	c := ui.Current()
	pl := a.pl
	cs := &a.captions

	type captionsViewKey struct {
		model uint64
		play  uint64
		h     float32
	}
	ui.DynamicOn(func() captionsViewKey {
		return captionsViewKey{
			model: a.watchModel(),
			play:  a.watchPlay(),
			h:     c.Size().Get().Height,
		}
	}, func(k captionsViewKey) {
		if !a.modelReady() {
			a.modelCard()
			return
		}
		if !a.settings.Captions {
			a.captionsNote(T("Captions are off"), T("Turn On Captions"), func() {
				a.settings.Captions = true
				a.settings.save()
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
				a.captionsNote(T("Couldn't make captions"), "", nil)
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
		if pl.Playing() {
			if i := lyrics.Index(lines, pos); i+1 < len(lines) {
				cancel := c.After(lines[i+1].At-pos+20*time.Millisecond, func() {
					a.playChanged()
					a.modelChanged()
				})
				ui.OnCleanup(cancel)
			}
		}
		if a.lyricTrack != tr.ID {
			a.lyricTrack, a.lyricAt = tr.ID, -2
			a.lyricScroll, a.lyricGlide = ui.NewScrollState(), lyricGlide{}
		}
		lyricScroll := ensureScroll(&a.lyricScroll)
		lag := a.lyricGlide.step(lyricScroll)
		scroll := ui.ScrollView().Key("captions").Style(style.Grow(1), style.Padding(0, 8, k.h*0.5, 0)).TrackScroll(lyricScroll)
		a.timedLines(scroll, lines, pos, cur, lag, linesStyle{size: 24, weight: 700, lineHeight: 1.4}, func() {
			if cs.work != nil {
				ui.Text(T("Recognizing…")).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(white.Alpha(0.35)), style.Padding(16, 12))
			}
		})
	})
}

// captionsNote 在面板中央显示状态，并按需提供操作按钮。
func (a *app) captionsNote(text, button string, act func()) {
	ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(18)).Children(func() {
		ui.Text(text).Style(style.FontSize(22), style.FontWeight(700), style.TextColor(white.Alpha(0.4)))
		if button != "" {
			pillButton(nil, button, white.Alpha(0.14), white).OnClick(func() {
				if act != nil {
					act()
				}
			})
		}
	})
}

// modelCard 提供模型下载并显示进度。
func (a *app) modelCard() {
	m := &a.captions.model
	ui.Column().Style(style.Grow(1), style.Justify(style.Center), style.Gap(14), style.Padding(0, 12, 48, 12), style.MaxWidth(440)).Children(func() {
		ui.Text(T("Captions for Podcasts")).Style(style.FontSize(24), style.FontWeight(800), style.LetterSpacing(-0.3))
		ui.Text(Tf("Download the speech recognition model, about %s, and episodes are written down on this device as they play, scrolling like lyrics. Click a line to go there. The audio is never uploaded.", megabytes(speech.ModelSize()))).
			Style(style.FontSize(14), style.LineHeight(1.6), style.TextColor(white.Alpha(0.6)))
		if m.downloading {
			share := float32(0)
			if m.total > 0 {
				share = float32(m.done) / float32(m.total)
			}
			ui.Box().Style(style.Height(6), style.Radius(3), style.Background(white.Alpha(0.14)), style.Margin(6, 0, 0, 0)).Children(func() {
				ui.Box().Style(style.Height(6), style.Radius(3), style.Width(style.Percent(share*100)), style.Background(white.Alpha(0.85)))
			})
			ui.Row().Style(style.Align(style.Center)).Children(func() {
				ui.Text(Tf("Downloading %s / %s", megabytes(m.done), megabytes(m.total))).Style(style.FontSize(12.5), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)))
				ui.Spacer()
				pillButton(nil, T("Cancel"), white.Alpha(0.14), white).OnClick(func() {
					a.cancelModelDownload()
					a.modelChanged()
				})
			})
			return
		}
		if m.err != "" {
			ui.Text(m.err).Style(style.FontSize(13), style.TextColor(style.Hex("#ff8a80")))
		}
		label := T("Download Model")
		if m.err != "" {
			label = T("Retry")
		}
		ui.Row().Style(style.Margin(6, 0, 0, 0)).Children(func() {
			pillButton(nil, label, white, style.Hex("#141416")).OnClick(func() {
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

func (a *app) captionSettings(row func(label, desc string, control func())) {
	m := &a.captions.model
	s := &a.settings
	row(T("Podcast Captions"), T("Writes down episodes on this device as they play, into captions that scroll. Uses a little more power."), func() {
		on := ui.NewSignal(s.Captions)
		ui.Watch(func() bool {
			a.watchModel()
			return s.Captions
		}, func(next, _ bool) {
			if on.Peek() != next {
				on.Set(next)
			}
		})
		ui.Switch(on, "").Key("captions").Label(T("Podcast Captions")).Disabled(func() bool {
			a.watchModel()
			return !a.modelReady()
		}).OnChange(func() {
			s.Captions = on.Peek()
			a.changed()
			a.syncCaptions()
			a.modelChanged()
		})
	})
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
			ui.Button(T("Cancel")).Key("model").OnClick(func() {
				a.cancelModelDownload()
				a.modelChanged()
			})
		case a.modelReady():
			ui.Button(T("Delete")).Key("model").OnClick(func() {
				a.deleteModel()
				a.modelChanged()
			})
		default:
			ui.Button(T("Download")).Key("model").OnClick(func() {
				a.startModelDownload()
				a.modelChanged()
			})
		}
	})
}
