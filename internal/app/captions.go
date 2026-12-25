package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/11ximi/lite-music/internal/lyrics"
	"github.com/11ximi/lite-music/internal/music"
	"github.com/11ximi/lite-music/internal/speech"
)

// 节目播放时在本机从当前位置向前转写，并将结果存盘复用；跳到未转写位置时从新位置开始，旧空缺稍后回补。

// 模型定位、下载和运行入口可由测试替换。
var (
	captionsAvailable = speech.Available
	modelInstalled    = speech.Installed
	downloadModel     = speech.Download
	removeModel       = speech.Remove
	newTranscriber    = func(dir string) (transcriber, error) { return speech.NewRecognizer(dir) }
)

type transcriber interface {
	Transcribe(ctx context.Context, src speech.Source, from, until time.Duration, said func(speech.Segment), heard func(time.Duration)) error
	Close()
}

// 转写期间保留模型，并用锁保证同一时刻只有一个转写；新任务等待旧任务停止。
var recognizer struct {
	sync.Mutex
	t transcriber
}

// captionLead 是允许等待现有转写追上的最大领先距离，超过则从跳转位置重启。
const captionLead = 30 * time.Second

// captionState 保存模型状态和当前节目转写结果。
type captionState struct {
	model modelState

	program string      // 字幕所属节目，无节目时为空
	tr      *transcript // 加载期间为 nil
	lines   []lyrics.Line
	work    *captionWork  // 正在运行的转写任务，或 nil
	failed  string        // 转写失败的节目
	saved   time.Duration // 磁盘上的转写进度
}

type modelState struct {
	checked, installed bool
	downloading        bool
	done, total        int64
	err                string
	cancel             context.CancelFunc
}

// transcript 保存字幕及已完整转写的区间。
type transcript struct {
	Model    string           `json:"model"`
	Segments []speech.Segment `json:"segments"`
	Spans    []span           `json:"spans"`
}

// span 表示节目时间区间。
type span [2]time.Duration

// captionWork 从 from 转写到 until（0 表示结尾），at 为当前进度。
type captionWork struct {
	program     string
	from, until time.Duration
	at          time.Duration
	cancel      context.CancelFunc
}

func modelDir() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "models"), nil
}

func transcriptPath(program string) (string, error) {
	dir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "transcripts", fmt.Sprintf("%x.json", sha256.Sum256([]byte(program)))), nil
}

// captionKey 用音源和节目 ID 标识字幕，非节目或无曲目时为空；不同音源的 ID 不可混用。
func captionKey(tr *music.Track) string {
	if tr == nil || tr.ShowID == "" {
		return ""
	}
	return tr.Source + "\x00" + tr.ID
}

// captionsShown 检查平台是否支持字幕，使用前仍可能需要下载模型。
func (a *app) captionsShown() bool { return captionsAvailable() }

// modelReady 只检查一次模型是否已安装。
func (a *app) modelReady() bool {
	m := &a.captions.model
	if !m.checked {
		m.checked = true
		if dir, err := modelDir(); err == nil {
			m.installed = modelInstalled(dir)
		}
	}
	return m.installed
}

func (a *app) captionsOn() bool {
	return a.settings.Captions && a.captionsShown() && a.modelReady()
}

func (a *app) startModelDownload() {
	m := &a.captions.model
	if m.downloading || m.installed {
		return
	}
	dir, err := modelDir()
	if err != nil {
		m.err = T("Couldn't save the model")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.downloading, m.err, m.cancel = true, "", cancel
	m.done, m.total = 0, speech.ModelSize()
	go func() {
		// 按 MB 更新下载进度，避免每个小数据块都刷新。
		var shown int64
		err := downloadModel(ctx, dir, func(done, total int64) {
			if done-shown < 1<<20 && done < total {
				return
			}
			shown = done
			a.post(func() {
				m.done, m.total = done, total
			})
		})
		a.post(func() {
			m.downloading, m.cancel = false, nil
			switch {
			case err == nil:
				m.installed, m.checked = true, true
				a.settings.Captions = true
				a.saveSettings()
				a.syncCaptions()
				a.notifyNotice(appNotice{
					ID: "captions-model", Kind: noticeCaptions,
					Title: T("Speech Recognition Model"), Body: T("Ready for captions."),
					Action: func() { a.openSettingsAt("podcasts") },
				})
			case ctx.Err() != nil:
			default:
				m.err = T("The download failed. Check your network and try again.")
				a.notifyNotice(appNotice{
					ID: "captions-model", Kind: noticeCaptions, Err: true,
					Title: T("Speech Recognition Model"), Body: m.err,
					Action: func() { a.openSettingsAt("podcasts") },
				})
			}
		})
	}()
}

// 取消下载时保留已有数据供续传。
func (a *app) cancelModelDownload() {
	if m := &a.captions.model; m.cancel != nil {
		m.cancel()
	}
}

// 删除模型前停止转写并释放模型。
func (a *app) deleteModel() {
	m := &a.captions.model
	if !m.installed {
		return
	}
	a.stopCaptions()
	m.installed = false
	dir, err := modelDir()
	if err != nil {
		return
	}
	go func() {
		recognizer.Lock()
		if recognizer.t != nil {
			recognizer.t.Close()
			recognizer.t = nil
		}
		removeModel(dir)
		recognizer.Unlock()
	}()
}

// syncCaptions 随播放状态变化加载字幕，从当前位置的首个未转写区间开始；现有任务即将追上时继续等待。
func (a *app) syncCaptions() {
	cs := &a.captions
	program := captionKey(a.pl.Current())
	if program != cs.program {
		a.pauseCaptions()
		a.saveTranscript()
		cs.program, cs.tr, cs.lines = program, nil, nil
		if program != "" && a.captionsShown() {
			a.loadTranscript(program)
		}
	}
	if program == "" || !a.captionsOn() || cs.failed == program {
		a.stopCaptions()
		return
	}
	if cs.tr == nil || !a.pl.Ready() {
		// 保留模型，等待节目或已有字幕加载完成。
		a.pauseCaptions()
		return
	}
	from, until, ok := captionStart(cs.tr.Spans, a.pl.Position(), a.pl.Duration())
	if w := cs.work; w != nil {
		if ok && w.from <= from && from <= w.at+captionLead {
			return
		}
		w.cancel()
		cs.work = nil
	}
	if !ok {
		releaseRecognizer()
		return
	}
	a.transcribe(program, from, until)
}

// stopCaptions 停止转写，等待完成后释放模型。
func (a *app) stopCaptions() {
	a.pauseCaptions()
	releaseRecognizer()
}

// pauseCaptions 停止转写但保留模型。
func (a *app) pauseCaptions() {
	if w := a.captions.work; w != nil {
		w.cancel()
		a.captions.work = nil
	}
}

// releaseRecognizer 等所有转写释放后再释放模型。
func releaseRecognizer() {
	go func() {
		recognizer.Lock()
		defer recognizer.Unlock()
		if recognizer.t != nil {
			recognizer.t.Close()
			recognizer.t = nil
		}
	}()
}

// transcribe 在协程中转写指定节目区间。
func (a *app) transcribe(program string, from, until time.Duration) {
	src, err := a.pl.OpenAudio()
	if err != nil {
		return
	}
	if err := src.SetPosition(int64(from.Seconds() * float64(src.SampleRate()))); err != nil {
		src.Close()
		return
	}
	dir, err := modelDir()
	if err != nil {
		src.Close()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &captionWork{program: program, from: from, until: until, at: from, cancel: cancel}
	a.captions.work = w
	go func() {
		defer src.Close()
		recognizer.Lock()
		defer recognizer.Unlock()
		if ctx.Err() != nil {
			return
		}
		var err error
		if recognizer.t == nil {
			recognizer.t, err = newTranscriber(dir)
		}
		if err == nil {
			err = recognizer.t.Transcribe(ctx, src, from, until,
				func(s speech.Segment) { a.post(func() { a.captionSaid(w, s) }) },
				func(at time.Duration) { a.post(func() { a.captionHeard(w, at) }) })
		}
		a.post(func() { a.captionDone(w, err, ctx.Err() != nil) })
	}()
}

// captionSaid 按节目接收转写片段并去重，避免重启转写时重复保留最后一段。
func (a *app) captionSaid(w *captionWork, s speech.Segment) {
	cs := &a.captions
	if w.program != cs.program || cs.tr == nil {
		return
	}
	cs.tr.Segments = addSegment(cs.tr.Segments, s)
	cs.lines = speech.Lines(cs.tr.Segments)
}

// captionHeard 标记从任务起点到 at 的已转写区间。
func (a *app) captionHeard(w *captionWork, at time.Duration) {
	cs := &a.captions
	if w.program != cs.program || cs.tr == nil {
		return
	}
	w.at = max(w.at, at)
	cs.tr.Spans = addSpan(cs.tr.Spans, span{w.from, at})
	// 每分钟保存一次，防止异常退出丢失过多进度。
	if at > cs.saved+time.Minute || at < cs.saved {
		cs.saved = at
		a.saveTranscript()
	}
}

// captionDone 结束任务，除非取消或失败，否则标记区间完成，再处理下一个空缺。
func (a *app) captionDone(w *captionWork, err error, stopped bool) {
	cs := &a.captions
	if cs.work == w {
		cs.work = nil
	}
	if w.program != cs.program || cs.tr == nil || stopped {
		return
	}
	if err != nil {
		if cs.failed != w.program {
			cs.failed = w.program
			a.showToast(T("Couldn't make captions"), true)
			a.notifyNotice(appNotice{
				ID: "captions:" + w.program, Kind: noticeCaptions, Err: true,
				Title: T("Couldn't make captions"), Body: a.captionNoticeBody(),
			})
		}
		a.saveTranscript()
		a.modelChanged()
		return
	}
	if cs.failed == w.program {
		cs.failed = ""
	}
	to := w.until
	if to == 0 {
		to = max(w.at, a.pl.Duration())
	}
	cs.tr.Spans = addSpan(cs.tr.Spans, span{w.from, to})
	a.saveTranscript()
	a.syncCaptions()
	if a.captionsWritten() {
		a.notifyNotice(appNotice{
			ID: "captions:" + w.program, Kind: noticeCaptions,
			Title: T("Captions ready"), Body: a.captionNoticeBody(),
		})
	}
}

// captionNoticeBody 使用当前节目名说明哪一期字幕已经生成或失败。
func (a *app) captionNoticeBody() string {
	if tr := a.pl.Current(); tr != nil {
		return tr.Name
	}
	return ""
}

func (a *app) captionsWritten() bool {
	cs := &a.captions
	if cs.tr == nil {
		return false
	}
	_, _, ok := captionStart(cs.tr.Spans, 0, a.pl.Duration())
	return !ok
}

// captionsWriting 判断 pos 是否正在转写且尚无结果。
func (a *app) captionsWriting(pos time.Duration) bool {
	cs := &a.captions
	if cs.tr == nil {
		return a.captionsOn() && cs.program != ""
	}
	if _, ok := covered(cs.tr.Spans, pos); ok {
		return false
	}
	return cs.work != nil
}

// loadTranscript 在协程中读取字幕，无记录时创建空字幕。
func (a *app) loadTranscript(program string) {
	path, err := transcriptPath(program)
	if err != nil {
		a.captions.tr = &transcript{Model: speech.ModelName}
		return
	}
	go func() {
		tr := &transcript{}
		if b, err := os.ReadFile(path); err != nil || json.Unmarshal(b, tr) != nil || tr.Model != speech.ModelName {
			tr = &transcript{Model: speech.ModelName}
		}
		a.post(func() {
			cs := &a.captions
			if cs.program == program && cs.tr == nil {
				cs.tr = tr
				cs.lines = speech.Lines(tr.Segments)
				a.syncCaptions()
			}
		})
	}()
}

// saveTranscript 在协程中保存字幕。
func (a *app) saveTranscript() {
	if write := a.transcriptWrite(); write != nil {
		go write()
	}
}

// transcriptWrite 返回当前字幕快照的写入任务，无内容则返回 nil。
func (a *app) transcriptWrite() func() {
	cs := &a.captions
	if cs.program == "" || cs.tr == nil || len(cs.tr.Spans) == 0 {
		return nil
	}
	path, err := transcriptPath(cs.program)
	if err != nil {
		return nil
	}
	b, err := json.Marshal(cs.tr)
	if err != nil {
		return nil
	}
	return func() {
		if os.MkdirAll(filepath.Dir(path), 0o755) == nil {
			tmp := path + ".tmp"
			if os.WriteFile(tmp, b, 0o644) == nil {
				os.Rename(tmp, path)
			}
		}
	}
}

// captionStart 从 pos 或所在已完成区间末尾开始，截止下一已完成区间（0 表示结尾）；
// 后方全部完成时回补前方首个空缺，全部完成则返回 false。
func captionStart(spans []span, pos, length time.Duration) (from, until time.Duration, ok bool) {
	if from, until, ok = captionAfter(spans, pos, length); ok || pos == 0 {
		return from, until, ok
	}
	return captionAfter(spans, 0, length)
}

// captionAfter 仅查找 pos 之后的待转写区间。
func captionAfter(spans []span, pos, length time.Duration) (from, until time.Duration, ok bool) {
	from = pos
	if end, in := covered(spans, pos); in {
		from = end
	}
	if length > 0 && from >= length-time.Second {
		return 0, 0, false
	}
	for _, s := range spans {
		if s[0] > from {
			return from, s[0], true
		}
	}
	return from, 0, true
}

// covered 返回包含 t 的区间终点。
func covered(spans []span, t time.Duration) (time.Duration, bool) {
	for _, s := range spans {
		if s[0] <= t && t < s[1] {
			return s[1], true
		}
	}
	return 0, false
}

// addSpan 按顺序插入并合并相接区间。
func addSpan(spans []span, s span) []span {
	if s[1] <= s[0] {
		return spans
	}
	out := make([]span, 0, len(spans)+1)
	for _, o := range spans {
		if o[1] < s[0] || o[0] > s[1] {
			out = append(out, o)
			continue
		}
		s = span{min(s[0], o[0]), max(s[1], o[1])}
	}
	out = append(out, s)
	slices.SortFunc(out, func(x, y span) int { return int(x[0] - y[0]) })
	return out
}

// addSegment 按顺序插入片段，跳过与已有片段大幅重叠的内容。
func addSegment(segs []speech.Segment, s speech.Segment) []speech.Segment {
	i, _ := slices.BinarySearchFunc(segs, s.Start, func(x speech.Segment, t time.Duration) int { return int(x.Start - t) })
	for _, o := range segs[max(i-1, 0):min(i+1, len(segs))] {
		if overlap := min(o.End, s.End) - max(o.Start, s.Start); overlap > (s.End-s.Start)/2 {
			return segs
		}
	}
	return slices.Insert(segs, i, s)
}
