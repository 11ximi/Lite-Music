package player

import (
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/lyrics"
	"github.com/11ximi/lite-music/internal/music"
)

type RepeatMode int

const (
	RepeatOff RepeatMode = iota
	RepeatAll
	RepeatOne
)

// Player 播放队列中的曲目，每首可来自不同音源。其方法在主线程运行；
// 加载在 goroutine 中进行，结果通过 post 送回主线程。
type Player struct {
	post func(func())
	// Source 按 ID 查找音源；不存在时为 nil。
	Source func(id string) music.Source
	// Failed 若设置，会在音源要求听众先完成操作
	// （ErrSignIn 或 ErrSetup）时收到通知。
	Failed func(source string, err error)
	// Quality 按设置返回向音源请求的音质。
	Quality func() string
	// Normalize 按设置报告是否统一曲目响度。
	Normalize func() bool
	// Cache 若设置，用于保存播放过的歌曲。
	Cache *Cache
	// Changed 若设置，在播放内容、位置或播放状态变化时收到通知。
	Changed func()

	queue    []music.Track
	order    []int // 播放顺序中的队列下标（是否随机均可）
	queueGen int   // 队列结构变更计数，用于确认延迟操作仍针对原队列
	at       int   // 当前曲目在 order 中的位置，-1 表示无
	shuffle  bool
	repeat   RepeatMode
	volume   float64

	// 电台在队列接近末尾时继续追加 feed 给出的曲目，直到播放其他内容。
	radio    string
	feed     func(got func([]music.Track))
	radioGen int  // 电台计数，用于丢弃旧电台的结果
	feeding  bool // 已向 feed 发出请求
	awaiting bool // 已在队列末尾等待 feed

	track   *music.Track
	out     *audio.Player
	stream  stream
	watch   *watched      // out 播放时包装的流
	info    *music.Stream // 当前曲目的流信息
	fade    fader
	gain    float64 // 当前曲目的归一化增益
	loading bool
	playing bool // 听众意图：暂停时为 false
	err     string
	gen     int // 加载计数，用于丢弃过期结果

	lyrics       []lyrics.Line
	lyricsLoaded bool

	// pending 保存曲目加载期间请求的跳转位置。
	pending time.Duration
	// 播放中跳转会先淡出、再定位、后淡入；此期间位置显示为目标位置。
	seeking bool
	seekTo  time.Duration
	seekGen int

	// after 在另一个 goroutine 上于 d 后运行 fn；测试会替换它。
	after func(d time.Duration, fn func())
	now   func() time.Time

	recorded string // 最近一次告知音源已播放的曲目

	ahead *ahead // 提前请求的下一曲音频
}

func New(post func(func())) *Player {
	p := &Player{post: post, at: -1, volume: 0.8, gain: 1}
	p.after = func(d time.Duration, fn func()) { time.AfterFunc(d, fn) }
	p.now = time.Now
	// 音乐会提前混合，以便 macOS 让应用等待时（如外观切换）仍能继续播放。
	audio.SetLatency(audio.LatencyPlayback)
	// 媒体键和控制中心的控制。
	mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, pos time.Duration) {
		switch cmd {
		case mygo.MediaPlay, mygo.MediaPause:
			if (cmd == mygo.MediaPlay) != p.playing {
				p.TogglePlay()
			}
		case mygo.MediaNext:
			p.Next()
		case mygo.MediaPrevious:
			p.Prev()
		case mygo.MediaSeek:
			p.Seek(pos)
		}
		p.post(func() {})
	})
	return p
}

// sync 把播放位置同步到系统和 Changed。
func (p *Player) sync() {
	if p.Changed != nil {
		defer p.Changed()
	}
	if p.track == nil {
		mygo.NowPlaying.Clear()
		return
	}
	state := mygo.PlaybackPaused
	if p.playing {
		state = mygo.PlaybackPlaying
	}
	mygo.NowPlaying.SetPlayback(state, p.Position())
}

// announce 把曲目及其封面（加载后）同步到系统。
func (p *Player) announce(t *music.Track, artwork []byte) {
	state := mygo.PlaybackPaused
	if p.playing {
		state = mygo.PlaybackPlaying
	}
	mygo.NowPlaying.Set(mygo.NowPlayingInfo{
		Title:    t.Name,
		Artist:   t.ArtistNames(),
		Album:    t.Album.Name,
		Artwork:  artwork,
		Duration: t.Length(),
		Position: p.Position(),
		State:    state,
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek,
	})
}

func (p *Player) ended() {
	if p.repeat == RepeatOne {
		p.out.Seek(0)
		p.out.Play()
		return
	}
	if p.at+1 >= len(p.order) && p.feed != nil {
		p.awaitFeed()
		return
	}
	if p.at+1 >= len(p.order) && p.repeat == RepeatOff {
		p.playing = false
		p.sync()
		return
	}
	p.Next()
}

// PlayQueue 用 tracks 替换队列，播放 start 处的曲目；
// 若不能播放则继续播放其后的第一首可播放曲目。
func (p *Player) PlayQueue(tracks []music.Track, start int) {
	p.playQueue(tracks, start, forward)
}

// PlayTrack 用 tracks 替换队列并播放听众点选的第 i 首；不能播放时停留在该曲
// 并说明原因，而不是改播其他曲目。
func (p *Player) PlayTrack(tracks []music.Track, i int) {
	p.playQueue(tracks, i, stay)
}

// PlayQueuedTrack 保留队列及播放顺序，播放听众点选的曲目；已有曲目直接定位，
// 新曲追加到队列并排在当前曲目之后。点击当前曲目时继续播放，不重新加载。
// 手动选歌结束电台补充；不能播放时停留在该曲并说明原因。
func (p *Player) PlayQueuedTrack(t music.Track) {
	p.endRadio()
	for at, i := range p.order {
		queued := p.queue[i]
		if queued.Source != t.Source || queued.ID != t.ID {
			continue
		}
		if at == p.at && p.track != nil {
			if !p.playing {
				if p.out == nil {
					p.TogglePlay()
				} else {
					// 点选当前曲目只恢复播放，即使临近结尾也不回到开头。
					p.playing = true
					p.record()
					if !p.seeking && !p.out.Playing() {
						p.out.Play()
					}
					p.fade.fade(1, fadeIn, nil)
					p.sync()
				}
			}
			return
		}
		p.loadSkipping(at, 0, stay, true, 0)
		return
	}

	i := len(p.queue)
	p.queue = append(p.queue, t)
	at := min(max(p.at+1, 0), len(p.order))
	p.order = append(p.order, 0)
	copy(p.order[at+1:], p.order[at:])
	p.order[at] = i
	p.queueGen++
	p.loadSkipping(at, 0, stay, true, 0)
}

// PlayShuffled 以随机顺序替换队列（任意一首可排第一），并开启随机播放。
func (p *Player) PlayShuffled(tracks []music.Track) {
	p.shuffle = true
	p.playQueue(tracks, -1, forward)
}

// playQueue 从 start 开始播放 tracks；随机模式下 start 小于 0 表示任意曲目可排第一。
func (p *Player) playQueue(tracks []music.Track, start, dir int) {
	if len(tracks) == 0 {
		return
	}
	p.endRadio()
	start = min(start, len(tracks)-1)
	p.queue = append([]music.Track(nil), tracks...)
	p.order = make([]int, len(p.queue))
	for i := range p.order {
		p.order[i] = i
	}
	p.queueGen++
	if p.shuffle {
		p.shuffleOrder(start)
		start = 0
	}
	p.loadSkipping(max(start, 0), 0, dir, true, 0)
}

// PlayRadio 按顺序播放 tracks，并在队列接近末尾时继续追加 feed 给出的曲目，
// 直到播放其他内容。name 标识电台；feed 在主线程调用 got。
func (p *Player) PlayRadio(name string, tracks []music.Track, feed func(got func([]music.Track))) {
	if len(tracks) == 0 {
		return
	}
	shuffle := p.shuffle
	p.shuffle = false
	p.PlayQueue(tracks, 0)
	p.shuffle = shuffle
	p.AttachRadio(name, feed)
}

// AttachRadio 把队列设为电台 name 的队列，由 feed 继续追加；
// 用于恢复播放过电台的会话。
func (p *Player) AttachRadio(name string, feed func(got func([]music.Track))) {
	p.endRadio()
	p.radio, p.feed = name, feed
	p.refill()
}

// EndRadio 停止电台：当前歌曲继续播放，但电台在其后排入的歌曲会被移除，
// 且不再追加。
func (p *Player) EndRadio() {
	if p.radio == "" && p.feed == nil {
		return
	}
	awaiting := p.awaiting
	p.endRadio()
	if p.at >= 0 && p.at+1 < len(p.order) {
		kept := make([]music.Track, p.at+1)
		for i, k := range p.order[:p.at+1] {
			kept[i] = p.queue[k]
		}
		p.queue, p.order = kept, make([]int, len(kept))
		for i := range p.order {
			p.order[i] = i
		}
		p.queueGen++
	}
	if awaiting {
		// 已在末尾等待更多内容：不再继续播放。
		p.playing = false
		p.sync()
	}
}

func (p *Player) endRadio() {
	p.radioGen++
	p.radio, p.feed, p.feeding, p.awaiting = "", nil, false, false
}

// Radio 返回正在播放的电台名称，没有则为 ""。
func (p *Player) Radio() string { return p.radio }

// refill 在队列接近末尾时向电台请求更多曲目。
func (p *Player) refill() {
	if p.feed == nil || p.feeding || p.at < len(p.order)-2 {
		return
	}
	p.feeding = true
	gen := p.radioGen
	p.feed(func(more []music.Track) {
		if gen != p.radioGen {
			return
		}
		p.feeding = false
		p.appendTracks(more)
		switch {
		case !p.awaiting:
		case p.at+1 < len(p.order):
			p.awaiting = false
			p.load(p.at + 1)
		default:
			// 电台没有更多内容：在末尾停止。
			p.awaiting, p.playing = false, false
			p.err = i18n.T("The station has nothing more right now")
			p.sync()
		}
	})
}

// awaitFeed 在电台队列末尾等待 feed 返回内容。
func (p *Player) awaitFeed() {
	p.awaiting = true
	p.refill()
}

// appendTracks 把曲目追加到队尾，跳过已在队列中的曲目。
func (p *Player) appendTracks(tracks []music.Track) {
	type key struct{ source, id string }
	in := make(map[key]bool, len(p.queue))
	for _, t := range p.queue {
		in[key{t.Source, t.ID}] = true
	}
	for _, t := range tracks {
		if k := (key{t.Source, t.ID}); !in[k] {
			in[k] = true
			p.order = append(p.order, len(p.queue))
			p.queue = append(p.queue, t)
			p.queueGen++
		}
	}
}

// shuffleOrder 随机排列顺序并把 first 放到队首；first 小于 0 时任意曲目可在队首。
func (p *Player) shuffleOrder(first int) {
	rand.Shuffle(len(p.order), func(i, j int) { p.order[i], p.order[j] = p.order[j], p.order[i] })
	for i, v := range p.order {
		if v == first {
			p.order[0], p.order[i] = p.order[i], p.order[0]
		}
	}
}

func (p *Player) ToggleShuffle() {
	p.shuffle = !p.shuffle
	if len(p.order) == 0 {
		return
	}
	p.queueGen++
	cur := p.order[max(p.at, 0)]
	if p.shuffle {
		p.shuffleOrder(cur)
		p.at = 0
	} else {
		for i := range p.order {
			p.order[i] = i
		}
		p.at = cur
	}
}

func (p *Player) CycleRepeat() { p.repeat = (p.repeat + 1) % 3 }

// Current 返回正在播放或加载的曲目，没有则为 nil。
func (p *Player) Current() *music.Track { return p.track }

// Queue 按给定顺序返回队列中的曲目。
func (p *Player) Queue() []music.Track { return p.queue }

// Playing 报告听众意图：暂停时为 false。
func (p *Player) Playing() bool { return p.playing }

// Loading 报告当前曲目是否仍在加载：正在加载，或跳转到已下载位置之后
// 正在等待后续字节。
func (p *Player) Loading() bool {
	return p.loading || p.awaiting || p.watch != nil && p.watch.starved()
}

// Ready 报告当前曲目是否已加载可播放。
func (p *Player) Ready() bool { return p.out != nil }

// Err 返回当前曲目未能播放的原因，没有则为 ""。
func (p *Player) Err() string { return p.err }

// Stream 返回当前曲目的流信息（加载后），没有则为 nil。
func (p *Player) Stream() *music.Stream { return p.info }

func (p *Player) Shuffle() bool      { return p.shuffle }
func (p *Player) Repeat() RepeatMode { return p.repeat }

// Lyrics 返回当前曲目的歌词及是否已加载。
func (p *Player) Lyrics() ([]lyrics.Line, bool) { return p.lyrics, p.lyricsLoaded }

// Downloaded 返回当前曲目的下载进度；尚未开始下载时为 false。
func (p *Player) Downloaded() (float64, bool) {
	if p.stream == nil {
		return 0, false
	}
	dl, _ := p.stream.source()
	return dl.Progress(), true
}

// PlayOrder 返回按播放顺序排列的队列下标，以及当前曲目在其中的位置（无则为 -1）。
func (p *Player) PlayOrder() ([]int, int) { return p.order, p.at }

// QueueGeneration 返回队列结构变更计数；延迟执行的操作据此确认仍针对原队列。
func (p *Player) QueueGeneration() int { return p.queueGen }

func (p *Player) Next() {
	if len(p.order) == 0 {
		return
	}
	at := p.at + 1
	if at >= len(p.order) {
		if p.feed != nil {
			p.stop()
			p.awaitFeed()
			return
		}
		at = 0
	}
	p.load(at)
}

// Prev 播放上一首，无论当前曲目已播放多久：此前播放几秒后按上一首只会回到开头，
// 听众不得不按两次。
func (p *Player) Prev() {
	if len(p.order) == 0 {
		return
	}
	at := p.at - 1
	if at < 0 {
		at = len(p.order) - 1
	}
	// 向后查找时同样跳过不能播放的曲目，与向前一致。
	p.loadSkipping(at, 0, back, true, 0)
}

// Jump 播放队列中的第 i 首（听众点选）；不能播放时停留在该曲并说明原因。
func (p *Player) Jump(i int) {
	for k, v := range p.order {
		if v == i {
			p.loadSkipping(k, 0, stay, true, 0)
			return
		}
	}
}

// TogglePlay 暂停（淡出）或播放（淡入）。
func (p *Player) TogglePlay() {
	if p.out == nil {
		switch {
		case p.loading:
			// 加载完成后按当前状态播放或不播放。
			p.playing = !p.playing
			p.sync()
		case len(p.order) > 0:
			// 重试，例如曲目此前无法播放。
			p.loadSkipping(max(p.at, 0), 0, stay, true, p.pending)
		}
		return
	}
	out := p.out
	if p.playing {
		p.playing = false
		p.fade.fade(0, fadeOut, func() {
			p.post(func() {
				if p.out == out && !p.playing {
					out.Pause()
					p.sync()
				}
			})
		})
		p.sync()
		return
	}
	p.playing = true
	p.record()
	if !p.seeking && !out.Playing() {
		if out.Position() >= out.Duration()-time.Second {
			out.Seek(0)
		}
		out.Play()
	}
	p.fade.fade(1, fadeIn, nil)
	p.sync()
}

// seekGap 是跳转等待播放淡出的时长。audio 播放器暂停时约 5 毫秒完成淡出，
// 即随接下来的一两个缓冲区发出。
const seekGap = 30 * time.Millisecond

// Seek 跳到 t。播放中会在跳转前后暂停再播放，由 audio 播放器用几毫秒淡变衔接，
// 避免声音切换时产生爆音。
func (p *Player) Seek(t time.Duration) {
	if p.out == nil {
		p.pending = t
		return
	}
	out := p.out
	// 跳到已下载位置之后会等待数据：数据到达后再刷新一帧。
	p.after(seekGap+starvedAfter+20*time.Millisecond, func() { p.post(func() {}) })
	// 暂停状态下立即跳转；但若已有跳转正在进行（它只是为了跳转而暂停），
	// 本次会取代它并从中继续播放。
	if !out.Playing() && !p.seeking {
		out.Seek(t)
		p.sync()
		return
	}
	p.seekGen++
	gen := p.seekGen
	p.seeking, p.seekTo = true, t
	out.Pause()
	time.AfterFunc(seekGap, func() {
		p.post(func() {
			if gen != p.seekGen || p.out != out {
				return
			}
			p.seeking = false
			out.Seek(t)
			if p.playing || !p.fade.silent() {
				out.Play()
			}
			p.sync()
		})
	})
	p.sync()
}

func (p *Player) SetVolume(v float64) {
	p.volume = v
	p.applyGain()
}

// applyGain 设置播放音量：听众音量（人耳感知为幂次关系）与归一化时的曲目增益。
func (p *Player) applyGain() {
	g := p.volume * p.volume
	if p.Normalize != nil && p.Normalize() {
		g *= p.gain
	}
	p.fade.setGain(g)
}

// normPreamp 提升归一化曲目的音量：增益会将其压到 ReplayGain 的较低响度，
// 这里拉近到其他音乐的常见音量。
const normPreamp = 4

// normGain 返回让曲目响度与其他曲目一致的增益（按音源测量值），
// 且不会高到使峰值削波。没有峰值数据时不提升，免得把原声推到削波失真。
func normGain(st *music.Stream) float64 {
	if st == nil || st.Gain == 0 && st.Peak == 0 {
		return 1
	}
	g := math.Pow(10, (st.Gain+normPreamp)/20)
	if st.Peak > 0 {
		g = min(g, 1/st.Peak)
	} else {
		g = min(g, 1)
	}
	return g
}

func (p *Player) Position() time.Duration {
	switch {
	case p.out == nil:
		return p.pending
	case p.seeking:
		return p.seekTo
	}
	return p.out.Position()
}

func (p *Player) Duration() time.Duration {
	switch {
	case p.track == nil:
		return 0
	case p.track.Duration > 0 || p.out == nil:
		return p.track.Length()
	}
	return p.out.Duration() // 音源未声明时
}

// Levels 返回当前播放音频的频谱。
func (p *Player) Levels() ([Bands]float32, bool) {
	if p.stream == nil || p.out == nil || !p.playing {
		return [Bands]float32{}, false
	}
	_, spec := p.stream.source()
	frame := int64(p.Position().Seconds() * float64(p.stream.SampleRate()))
	return spec.at(frame)
}

func (p *Player) stop() {
	if out := p.out; out != nil {
		// 先暂停，让音频在几毫秒内淡出，避免停止时产生爆音。
		out.Pause()
		time.AfterFunc(100*time.Millisecond, out.Close)
	}
	p.out, p.stream, p.watch, p.info = nil, nil, nil, nil
	p.seeking = false
	p.fade.attach(nil, 1)
}

// 加载遇到无法播放的曲目时的方向：继续下一首、回到上一首，
// 或停在原处并说明原因。
const (
	forward = 1
	back    = -1
	stay    = 0
)

// load 播放 order[at] 处的曲目，跳过无法播放的曲目。
func (p *Player) load(at int) {
	p.loadSkipping(at, 0, forward, true, 0)
}

// sourceOf 返回曲目 t 的音源；不存在时为 nil。
func (p *Player) sourceOf(t *music.Track) music.Source {
	if p.Source == nil {
		return nil
	}
	return p.Source(t.Source)
}

// record 在当前曲目每次播放时通知其音源（若音源需要）；同一曲目只通知一次。
func (p *Player) record() {
	if p.track == nil || !p.playing {
		return
	}
	src, ok := p.sourceOf(p.track).(music.Recorder)
	key := p.track.Source + "\x00" + p.track.ID
	if !ok || key == p.recorded {
		return
	}
	p.recorded = key
	t := *p.track
	go src.Played(t)
}

// loadSkipping 加载 order[at] 处的曲目（from 为起始位置），按 dir 方向跳过
// 无法播放的曲目；skipped 是已跳过数量。
func (p *Player) loadSkipping(at, skipped, dir int, play bool, from time.Duration) {
	t := p.queue[p.order[at]]
	src := p.sourceOf(&t)
	p.stop()
	p.gen++
	gen := p.gen
	p.at = at
	p.track = &t
	p.loading, p.playing, p.err = true, play, ""
	p.awaiting = false
	p.lyrics, p.lyricsLoaded = nil, false
	p.pending = from
	p.recorded = ""
	p.announce(&t, nil)
	p.refill()

	p.loadCover(gen, &t)
	p.loadLyrics(gen, src, t)
	quality := music.Qualities[len(music.Qualities)/2]
	if p.Quality != nil {
		quality = p.Quality()
	}
	pre := p.takeAhead(t, quality)
	go func() {
		info, s, err := p.open(src, t, quality, pre)
		// 在工作线程准备默认音频会话，必须早于首个 Play，且不阻塞窗口。
		if err == nil && audio.OutputRate() == 0 {
			prepareMixerSession()
		}
		p.post(func() {
			if gen != p.gen {
				if s != nil {
					s.Close()
				}
				return
			}
			p.loading = false
			if err != nil {
				p.loadFailed(t.Source, err, at, skipped, dir)
				return
			}
			p.stream, p.info = s, info
			p.gain = normGain(info)
			p.watch = &watched{stream: s, now: p.now, ended: func() { p.post(func() {}) }}
			p.out = audio.NewPlayer(p.watch)
			// 从中间位置恢复（如续播会话）时淡入。
			level := 1.0
			if p.pending > 0 {
				level = 0
			}
			p.fade.attach(p.out, level)
			p.applyGain()
			p.out.OnEnd(func() {
				p.post(func() {
					if gen == p.gen {
						p.ended()
					}
				})
			})
			if p.pending > 0 {
				p.out.Seek(p.pending)
				p.pending = 0
			}
			if p.playing {
				p.out.Play()
				p.fade.fade(1, fadeIn, nil)
				p.record()
			}
			p.sync()
			p.getAhead(quality)
		})
	}()
}

// loadCover 在取得封面后同步到系统。
func (p *Player) loadCover(gen int, t *music.Track) {
	url := t.Album.ImageURL
	if url == "" {
		return
	}
	go func() {
		// 系统以小图显示，如“正在播放”所示；300 像素足够，也少下载一首歌的时间。
		cover, err := music.Fetch(music.SizedImage(url, 300))
		if err == nil {
			p.post(func() {
				if gen == p.gen {
					p.announce(t, cover)
				}
			})
		}
	}()
}

// loadLyrics 向 t 的音源请求歌词（若有）。
func (p *Player) loadLyrics(gen int, src music.Source, t music.Track) {
	go func() {
		var lines []lyrics.Line
		if src != nil && src.Can("lyrics") {
			if l, err := src.Lyrics(t.ID); err == nil && l != nil {
				lines = lyrics.FromSource(l)
			}
		}
		p.post(func() {
			if gen == p.gen {
				p.lyrics = lines
				p.lyricsLoaded = true
			}
		})
	}()
}

// loadFailed 说明 order[at] 无法播放的原因，并按 dir 方向跳过；但方向为停留、
// 队列中无曲可播，或听众需先完成操作（否则下一首也无法播放）时不跳过。
func (p *Player) loadFailed(source string, err error, at, skipped, dir int) {
	p.err = errorText(err)
	if errors.Is(err, music.ErrSignIn) || errors.Is(err, music.ErrSetup) {
		p.playing = false
		if p.Failed != nil {
			p.Failed(source, err)
		}
		p.sync()
		return
	}
	if dir != stay && skipped+1 < len(p.order) {
		next := (at + dir + len(p.order)) % len(p.order)
		p.loadSkipping(next, skipped+1, dir, p.playing, 0)
		return
	}
	p.playing = false
	p.sync()
}

// errorText 把曲目错误转换为面向听众的说明；音源错误属于已知类型时
// 使用本地化文案。
func errorText(err error) string {
	switch {
	case errors.Is(err, errNoSource):
		return i18n.T("The source of this song is unavailable")
	case errors.Is(err, music.ErrUnavailable):
		return i18n.T("This song isn't available")
	case errors.Is(err, music.ErrSignIn):
		return i18n.T("Sign in to play this song")
	case errors.Is(err, music.ErrSetup):
		if reason := music.Reason(err); reason != "" {
			return reason
		}
		return i18n.T("The source needs setting up")
	}
	return err.Error()
}

var errNoSource = errors.New("player: no such source")

// open 打开 t 在 quality 下的音频：优先使用提前请求成功的结果；否则用缓存、
// 磁盘文件，或流入缓存并在下载完成后保留。提前请求失败的会重新请求，
// 可能只是暂时失败。
func (p *Player) open(src music.Source, t music.Track, quality string, pre *ahead) (*music.Stream, stream, error) {
	if src == nil {
		if pre != nil {
			pre.close()
		}
		return nil, nil, errNoSource
	}
	var dl *download
	var info *music.Stream
	ok := false
	if pre != nil {
		<-pre.done
		if pre.err == nil {
			info, dl, ok = pre.info, pre.dl, true
			if dl == nil {
				path, _ := music.PathOf(info.URL)
				var err error
				if dl, err = openFile(path); err != nil {
					return nil, nil, err
				}
			}
		}
	}
	if !ok {
		dl, info, ok = p.Cache.lookup(t.Source, t.ID, quality)
	}
	if !ok {
		var err error
		info, err = src.Stream(t.ID, quality)
		if err != nil {
			return nil, nil, err
		}
		if info == nil {
			return nil, nil, music.ErrUnavailable
		}
		if path, isFile := music.PathOf(info.URL); isFile {
			dl, err = openFile(path)
			if err != nil {
				return nil, nil, err
			}
		} else {
			dl = p.Cache.download(t.Source, t.ID, quality, info)
		}
	}
	s, err := openStream(dl, t.Duration)
	if err != nil {
		dl.Close()
		return nil, nil, err
	}
	return info, s, nil
}

// openFile 把磁盘上的歌曲打开为已全部就绪的下载。
func openFile(path string) (*download, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return opened(f, info.Size()), nil
}

// Session 是上次离开时的播放状态，用于续播。
type Session struct {
	Queue    []music.Track `json:"queue"`
	Order    []int         `json:"order"`
	At       int           `json:"at"`
	Shuffle  bool          `json:"shuffle"`
	Repeat   RepeatMode    `json:"repeat"`
	Position int64         `json:"position"` // 毫秒
	Radio    string        `json:"radio,omitempty"`
}

// Session 返回当前播放状态；没有排队内容时返回 false。
func (p *Player) Session() (Session, bool) {
	if p.track == nil || p.at < 0 {
		return Session{}, false
	}
	return Session{
		Queue:    p.queue,
		Order:    p.order,
		At:       p.at,
		Shuffle:  p.shuffle,
		Repeat:   p.repeat,
		Position: p.Position().Milliseconds(),
		Radio:    p.radio,
	}, true
}

// Restore 恢复上次的播放会话（暂停状态），并加载其曲目，在请求时立即播放。
func (p *Player) Restore(s Session) {
	n := len(s.Queue)
	if n == 0 || len(s.Order) != n || s.At < 0 || s.At >= n {
		return
	}
	seen := make([]bool, n)
	for _, i := range s.Order {
		if i < 0 || i >= n || seen[i] {
			return
		}
		seen[i] = true
	}
	p.queue, p.order = s.Queue, s.Order
	p.shuffle, p.repeat = s.Shuffle, s.Repeat%3
	p.queueGen++
	p.loadSkipping(s.At, 0, stay, false, time.Duration(s.Position)*time.Millisecond)
}

// Audio 是当前曲目的音频，由 OpenAudio 独立于播放打开：
// 按原始采样率的交错立体声，边下载边读取。
type Audio interface {
	SampleRate() int
	Channels() int
	Read(dst []float32) (int, error)
	// SetPosition 跳到某一帧，每秒 SampleRate 帧。
	SetPosition(frame int64) error
	Close() error
}

// OpenAudio 再次打开当前曲目的音频，用于独立于播放进行解码，例如转写播客。
// 它读取同一个下载，未到达的数据会等待；曲目切换时会失败。
// 打开后可在任意 goroutine 使用，用毕关闭。
func (p *Player) OpenAudio() (Audio, error) {
	if p.stream == nil || p.track == nil {
		return nil, errors.New("player: nothing loaded")
	}
	dl, _ := p.stream.source()
	return openShared(dl, p.track.Duration)
}
