package player

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"math/cmplx"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
	gomp3 "github.com/hajimehoshi/go-mp3"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// download 边播放边获取歌曲：读取者等待所需字节，因此首批数据到达即可播放。
// 歌曲写入缓存文件，全部到达后由缓存保留并从该文件读取：近期读取的内容由系统
// 缓存，避免应用内存再占用一份歌曲大小。缓存不保留的歌曲则下载到内存。
type download struct {
	mu     sync.Mutex
	cond   sync.Cond
	file   *os.File // 歌曲所在文件；nil 时数据在 data
	data   []byte
	n      int64 // 已到达的字节数
	size   int64 // 预期大小；未知时为 0
	done   bool
	err    error
	cancel context.CancelFunc
	// part 是缓存保留前的文件路径；歌曲全部到达后 keep 保留它，
	// 此处变为其最终路径。
	part string
	keep func(part string, n int64) (string, bool)
	// users 统计歌曲的读取者/写入者：解码它的流（直到关闭）和获取它的 goroutine。
	// 最后一个释放者关闭文件；若缓存未保留则删除。
	users  int
	closed bool
	// onDisk 表示歌曲是完整文件，可任意遍历。
	onDisk bool
}

// startDownload 获取 url（已知大小则按 size 字节，并带上 headers），写入 part；
// 全部到达后由 keep 保留。没有 part 时写入内存。
func startDownload(url string, size int64, headers map[string]string, part *os.File, keep func(string, int64) (string, bool)) *download {
	ctx, cancel := context.WithCancel(context.Background())
	d := &download{size: size, cancel: cancel, users: 2}
	d.cond.L = &d.mu
	switch {
	case part != nil:
		d.file, d.part, d.keep = part, part.Name(), keep
	case size > 0:
		d.data = make([]byte, 0, prealloc(size))
	}
	go d.run(ctx, url, headers)
	return d
}

// maxPrealloc 是字节到达前为歌曲预留的最大内存：API 声明的大小未必准确，
// 歌曲实际可能更大。
const maxPrealloc = 32 << 20

func prealloc(size int64) int64 { return min(size, maxPrealloc) }

// opened 返回已包含文件 f 全部内容的下载（size 字节），用于缓存或磁盘歌曲。
func opened(f *os.File, size int64) *download {
	d := &download{file: f, n: size, size: size, done: true, cancel: func() {}, users: 1, onDisk: true}
	d.cond.L = &d.mu
	return d
}

func (d *download) run(ctx context.Context, url string, headers map[string]string) {
	defer d.release()
	finish := func(err error) {
		d.mu.Lock()
		d.done, d.err = true, err
		d.cond.Broadcast()
		d.mu.Unlock()
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		finish(err)
		return
	}
	req.Header.Set("User-Agent", music.Agent)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := music.HeadersStay(http.DefaultClient, req.URL.Hostname(), headers).Do(req)
	if err != nil {
		finish(err)
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		finish(errors.New(res.Status))
		return
	}
	buf := make([]byte, 64<<10)
	for {
		n, err := res.Body.Read(buf)
		if n > 0 {
			d.write(buf[:n])
		}
		if err == io.EOF {
			// 长度与声明一致才算完整：可交由缓存保留。
			if d.part != "" && (d.size <= 0 || d.n == d.size) {
				d.hand()
			}
			finish(nil)
			return
		}
		if err != nil {
			finish(err)
			return
		}
	}
}

// write 追加 b。只有 run 会写入，因此无需加锁读取文件和已到达数据；
// 锁只用于防止读者并发访问。
func (d *download) write(b []byte) {
	if d.file != nil {
		if _, err := d.file.Write(b); err != nil {
			d.toMemory()
		}
	}
	d.mu.Lock()
	if d.file == nil {
		d.data = append(d.data, b...)
	}
	d.n += int64(len(b))
	d.cond.Broadcast()
	d.mu.Unlock()
}

// toMemory 在文件无法继续写入（如磁盘已满）时把歌曲转入内存：
// 仍可播放，但不保留。
func (d *download) toMemory() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.data = make([]byte, d.n, max(prealloc(d.size), d.n))
	got, _ := d.file.ReadAt(d.data, 0)
	d.data = d.data[:got]
	d.n = int64(got)
	d.file.Close()
	os.Remove(d.part)
	d.file, d.part = nil, ""
}

// hand 在歌曲全部到达后交给缓存，并从保留位置读取。Windows 无法移动已打开的
// 文件：先关闭文件，在无人读取时于新位置重新打开。
func (d *download) hand() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.file.Close()
	path, ok := d.keep(d.part, d.n)
	f, err := os.Open(path)
	if err != nil {
		d.file, d.n, d.done, d.err = nil, 0, true, err
		return
	}
	d.file = f
	if ok {
		d.part = ""
	}
}

// Close 停止下载并唤醒读取者：流释放歌曲。
func (d *download) Close() {
	d.cancel()
	d.mu.Lock()
	if !d.done {
		d.done, d.err = true, context.Canceled
	}
	d.cond.Broadcast()
	closed := d.closed
	d.closed = true
	d.mu.Unlock()
	if !closed {
		d.release()
	}
}

// share 为歌曲增加一个使用者（如第二个解码流）；歌曲已释放时返回 false。
func (d *download) share() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.users <= 0 {
		return false
	}
	d.users++
	return true
}

// release 释放一个使用者。若无剩余使用者，则无人再读取：
// 关闭文件；缓存未保留时删除。
func (d *download) release() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.users--; d.users > 0 {
		return
	}
	if d.file != nil {
		d.file.Close()
	}
	if d.part != "" {
		os.Remove(d.part)
	}
	d.file, d.data, d.n, d.part = nil, nil, 0, ""
}

// Progress 返回歌曲已下载比例。
func (d *download) Progress() float64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.done && d.err == nil {
		return 1
	}
	if d.size <= 0 {
		return 0
	}
	return float64(d.n) / float64(d.size)
}

// waitFor 等待直到 n 字节到达或下载结束，返回已到达字节数。
func (d *download) waitFor(n int64) int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	for d.n < n && !d.done {
		d.cond.Wait()
	}
	return d.n
}

// readAt 从 off 读取已到达数据到 b，尽可能填满。调用方需持有锁。
func (d *download) readAt(b []byte, off int64) (int, error) {
	n := min(int64(len(b)), d.n-off)
	if n <= 0 {
		return 0, nil
	}
	if d.file == nil {
		return copy(b, d.data[off:d.n]), nil
	}
	return d.file.ReadAt(b[:n], off)
}

// peek 返回从 off 起最多 n 个已到达字节。
func (d *download) peek(off int64, n int) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	b := make([]byte, n)
	got, _ := d.readAt(b, off)
	return b[:got]
}

// window 分片读取下载，便于逐字节扫描而不必每次都读文件。
type window struct {
	dl  *download
	off int64
	b   []byte
}

// at 返回从 off 起最多 n 个已到达字节。
func (w *window) at(off int64, n int) []byte {
	if off < w.off || off+int64(n) > w.off+int64(len(w.b)) {
		w.off, w.b = off, w.dl.peek(off, max(n, 32<<10))
	}
	return w.b[off-w.off : min(int64(len(w.b)), off-w.off+int64(n))]
}

// downloadReader 从指定偏移读取下载内容，未到达的字节会等待。它不实现
// io.Seeker，避免 go-mp3 为定位帧而预先读取整个文件。
type downloadReader struct {
	d   *download
	pos int64
}

func (r *downloadReader) Read(p []byte) (int, error) {
	d := r.d
	d.mu.Lock()
	defer d.mu.Unlock()
	for d.n <= r.pos && !d.done {
		d.cond.Wait()
	}
	if d.n <= r.pos {
		if d.err != nil {
			return 0, d.err
		}
		return 0, io.EOF
	}
	n, err := d.readAt(p, r.pos)
	if n == 0 {
		return 0, cmp.Or(err, io.ErrUnexpectedEOF)
	}
	r.pos += int64(n)
	return n, nil
}

// stream 为 audio 包解码下载，并测量解码音频的频谱供可视化器使用
// （如 MP3 或 FLAC）。
type stream interface {
	audio.Decoder
	Close() error
	// source 返回解码的下载及其频谱。
	source() (*download, *spectrum)
}

// openStream 根据开头字节打开 dl 获取的歌曲：MP3、FLAC、Ogg Vorbis、WAV、AAC，
// 或 MP4 中的 ALAC/AAC。MP3 及仍在下载的 AAC 不提供时长，由 durationMs 指定。
func openStream(dl *download, durationMs int64) (stream, error) {
	dl.waitFor(12)
	if head := dl.peek(0, 12); len(head) == 12 {
		switch {
		case string(head[4:8]) == "ftyp":
			return openMP4Stream(dl)
		case (string(head[:4]) == "RIFF" || string(head[:4]) == "RF64") && string(head[8:12]) == "WAVE":
			return openWAVStream(dl)
		}
	}
	off := id3Size(dl)
	if dl.waitFor(off+7) >= off+4 {
		head := dl.peek(off, 7)
		switch string(head[:4]) {
		case "fLaC":
			return openFLACStream(dl)
		case "OggS":
			return openOggStream(dl, durationMs)
		}
		if _, _, ok := adtsHeader(head); ok {
			return openADTSStream(dl, off, durationMs)
		}
	}
	return openMP3Stream(dl, durationMs)
}

// openShared 为 dl 打开第二个解码流，独立于播放：它不测量频谱；
// 关闭时只释放自己，下载仍归播放流所有。
func openShared(dl *download, durationMs int64) (stream, error) {
	if !dl.share() {
		return nil, errors.New("player: the song is gone")
	}
	s, err := openStream(dl, durationMs)
	if err != nil {
		dl.release()
		return nil, err
	}
	switch s := s.(type) {
	case *mp3Stream:
		s.spec, s.drop = nil, dl.release
	case *oggStream:
		s.spec, s.drop = nil, dl.release
	case *wavStream:
		s.spec, s.drop = nil, dl.release
	case *decodedStream:
		s.spec, s.drop = nil, dl.release
	case *adtsStream:
		s.spec, s.drop = nil, dl.release
	}
	return s, nil
}

// mp3Stream 为 audio 包解码下载。边下边播时按字节比例跳转，适用于恒定比特率；
// 完整文件会遍历一次记录各帧起始位置，使可变比特率也能准确跳转。
// 它还测量解码音频的频谱供可视化器使用。
type mp3Stream struct {
	dl      *download
	dec     *gomp3.Decoder
	rate    int
	frames  int64 // 歌曲总帧数（由时长得出）
	start   int64 // 第一个音频帧的字节位置（ID3 标签之后）
	pos     int64 // 下一个要解码的帧
	skip    int   // 跳转后要丢弃的解码字节数
	buf     []byte
	spec    *spectrum
	drop    func() // 关闭流时释放下载
	closeMu sync.Once
	// starts 是磁盘文件各 MP3 帧的起始位置（首次跳转时建立）；
	// perFrame 是每帧包含的声音帧数。
	starts   []int64
	perFrame int64
}

func openMP3Stream(dl *download, durationMs int64) (*mp3Stream, error) {
	s := &mp3Stream{dl: dl, drop: dl.Close}
	dec, err := gomp3.NewDecoder(&downloadReader{d: dl})
	if err != nil {
		return nil, err
	}
	s.dec, s.rate = dec, dec.SampleRate()
	s.frames = durationMs * int64(s.rate) / 1000
	s.start = id3Size(dl)
	if s.frames <= 0 {
		// 音源未声明时长。
		s.frames = s.estimateFrames()
	}
	s.spec = newSpectrum(s.rate)
	return s, nil
}

// estimateSize 估算未知大小歌曲的长度，以便在全部下载前跳转：按第一帧的
// 比特率推算，因为边获取边转换的音源通常以固定比特率写出。全部到达或
// 无法识别帧时，返回实际大小。
func (s *mp3Stream) estimateSize() int64 {
	s.dl.waitFor(s.start + 4)
	s.dl.mu.Lock()
	done := s.dl.done
	s.dl.mu.Unlock()
	if kbps := frameBitRate(s.dl.peek(s.start, 4)); !done && kbps > 0 {
		return s.start + s.frames*int64(kbps)*1000/8/int64(s.rate)
	}
	return s.dl.waitFor(math.MaxInt64)
}

// id3Size 返回文件开头 ID3v2 标签的长度。
func id3Size(dl *download) int64 {
	dl.waitFor(10)
	b := dl.peek(0, 10)
	if len(b) < 10 || string(b[:3]) != "ID3" {
		return 0
	}
	size := int64(b[6]&0x7f)<<21 | int64(b[7]&0x7f)<<14 | int64(b[8]&0x7f)<<7 | int64(b[9]&0x7f)
	return 10 + size
}

func (s *mp3Stream) SampleRate() int { return s.rate }
func (s *mp3Stream) Channels() int   { return 2 }
func (s *mp3Stream) Len() int64      { return s.frames }

func (s *mp3Stream) Read(dst []float32) (int, error) {
	n := len(dst) / 2 * 4
	if cap(s.buf) < n {
		s.buf = make([]byte, n)
	}
	b := s.buf[:n]
	for s.skip > 0 {
		got, err := io.ReadFull(s.dec, b[:min(n, s.skip)])
		s.skip -= got
		if err != nil {
			s.skip = 0
		}
	}
	got, err := io.ReadFull(s.dec, b)
	got -= got % 4
	samples := got / 2
	for i := range samples {
		dst[i] = float32(int16(binary.LittleEndian.Uint16(b[2*i:]))) / (1 << 15)
	}
	frames := int64(samples / 2)
	s.spec.feed(s.pos, dst[:samples])
	s.pos += frames
	if samples > 0 {
		return samples, nil
	}
	if err == io.ErrUnexpectedEOF || err == nil {
		err = io.EOF
	}
	return 0, err
}

// preroll 是跳转时目标帧之前预解码并丢弃的声音帧数。MP3 帧会借用前至多
// 511 字节的数据（128 kbps 下约两帧），声音也与其重叠：从文件中间直接解码的
// 前几帧会是噪声，响度可达最大。
const preroll = 4 * 1152

func (s *mp3Stream) SetPosition(frame int64) error {
	var off int64
	if s.dl.onDisk {
		return s.seekFile(frame)
	}
	if from := frame - preroll; from > 0 && s.frames > 0 {
		size := s.dl.size
		if size <= 0 {
			size = s.estimateSize()
		}
		off = s.start + int64(float64(size-s.start)*float64(from)/float64(s.frames))
		off = findFrame(s.dl, off)
	}
	dec, err := gomp3.NewDecoder(&downloadReader{d: s.dl, pos: off})
	if err != nil {
		return err
	}
	s.dec, s.pos = dec, frame
	// 丢弃目标帧之前的数据：预解码部分；靠近开头时全部丢弃。
	s.skip = int(min(frame, preroll)) * 4
	return nil
}

// seekFile 按各帧起始位置跳到磁盘文件的指定帧。
func (s *mp3Stream) seekFile(frame int64) error {
	if s.starts == nil {
		s.indexFrames()
	}
	var off, at int64
	if from := frame - preroll; from > 0 && len(s.starts) > 0 {
		i := min(from/s.perFrame, int64(len(s.starts)-1))
		off, at = s.starts[i], i*s.perFrame
	}
	dec, err := gomp3.NewDecoder(&downloadReader{d: s.dl, pos: off})
	if err != nil {
		return err
	}
	s.dec, s.pos = dec, frame
	s.skip = int(frame-at) * 4
	return nil
}

// indexFrames 遍历文件各帧，同时确定总帧数。
func (s *mp3Stream) indexFrames() {
	w := window{dl: s.dl}
	s.starts, s.perFrame = []int64{}, 1152
	off := findFrame(s.dl, s.start)
	for {
		b := w.at(off, 4)
		size := frameSize(b)
		if size == 0 {
			break
		}
		if len(s.starts) == 0 && b[1]>>3&3 != 3 {
			s.perFrame = 576 // MPEG 2 和 2.5
		}
		s.starts = append(s.starts, off)
		off += int64(size)
	}
	if n := int64(len(s.starts)) * s.perFrame; n > 0 {
		s.frames = n
	}
}

// estimateFrames 根据文件大小和第一帧比特率估算总帧数；无法估算时返回 0。
func (s *mp3Stream) estimateFrames() int64 {
	size := s.dl.size
	if size <= 0 {
		return 0
	}
	s.dl.waitFor(s.start + 4)
	b := s.dl.peek(s.start, 4)
	n := frameSize(b)
	if n == 0 {
		return 0
	}
	// n 字节的一帧包含固定数量的声音帧。
	perFrame := int64(1152)
	if b[1]>>3&3 != 3 {
		perFrame = 576
	}
	return (size - s.start) / int64(n) * perFrame
}

func (s *mp3Stream) source() (*download, *spectrum) { return s.dl, s.spec }

func (s *mp3Stream) Close() error {
	s.closeMu.Do(s.drop)
	return nil
}

// findFrame 返回 off 处或之后第一个帧头能被下一帧确认的 MP3 帧起始位置，
// 避免把音频中偶然相似的字节当作帧。
func findFrame(dl *download, off int64) int64 {
	w := window{dl: dl}
	for tries := 0; tries < 64<<10; tries++ {
		have := dl.waitFor(off + 4)
		if have < off+4 {
			return off
		}
		size := frameSize(w.at(off, 4))
		if size > 0 {
			dl.waitFor(off + int64(size) + 4)
			next := w.at(off+int64(size), 4)
			if len(next) < 4 || frameSize(next) > 0 {
				return off
			}
		}
		off++
	}
	return off
}

var (
	bitratesV1 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	bitratesV2 = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
	rates      = [4]int{44100, 48000, 32000, 0}
)

// frameBitRate 返回 b 开头的 MPEG Layer III 帧的比特率（kbps）；
// b 不是帧头时返回 0。
func frameBitRate(b []byte) int {
	if frameSize(b) == 0 {
		return 0
	}
	if (b[1]>>3)&3 == 3 {
		return bitratesV1[b[2]>>4]
	}
	return bitratesV2[b[2]>>4]
}

// frameSize 返回 b 开头的 MPEG Layer III 帧长度；b 不是帧头时返回 0。
func frameSize(b []byte) int {
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe0 != 0xe0 {
		return 0
	}
	version := (b[1] >> 3) & 3 // 3：MPEG 1，2：MPEG 2，0：MPEG 2.5
	layer := (b[1] >> 1) & 3   // 1：Layer III
	if version == 1 || layer != 1 {
		return 0
	}
	bi, ri := b[2]>>4, (b[2]>>2)&3
	if bi == 0 || bi == 15 || ri == 3 {
		return 0
	}
	pad := int(b[2]>>1) & 1
	rate := rates[ri]
	switch version {
	case 3:
		return 144*bitratesV1[bi]*1000/rate + pad
	case 2:
		return 72*bitratesV2[bi]*1000/(rate/2) + pad
	default:
		return 72*bitratesV2[bi]*1000/(rate/4) + pad
	}
}

// 歌曲频谱：解码时按 fftSize 帧一块测量，比播放位置提前约一秒；
// 可视化器查询当前播放的块。只以环形缓冲保留最近 spectrumKeep 时间内解码的块，
// 使数小时的有声书占用不超过一首歌；跳转后从落点重新解码并测量。

const (
	fftSize      = 1024
	Bands        = 24
	spectrumKeep = 10 * time.Second
)

type spectrum struct {
	mu     sync.RWMutex
	ring   []measured // 块 c 位于 ring[c%len(ring)]（若仍在）
	window [fftSize]float32
	acc    []float32 // 正在填充的块的单声道采样
	accAt  int64     // 其第一帧
	edges  [Bands + 1]int
	fft    []complex128
}

// measured 是某块的各频段值及块号；-1 表示尚未测量。
type measured struct {
	chunk int64
	bands [Bands]float32
}

func newSpectrum(rate int) *spectrum {
	n := max(16, int(int64(rate)*int64(spectrumKeep/time.Second)/fftSize)+1)
	s := &spectrum{ring: make([]measured, n), accAt: -1}
	for i := range s.ring {
		s.ring[i].chunk = -1
	}
	for i := range s.window {
		s.window[i] = float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(fftSize-1)))
	}
	// 频段在音高上均匀分布，范围 40 Hz 到 14 kHz。
	lo, hi := math.Log(40), math.Log(14000)
	for i := range s.edges {
		f := math.Exp(lo + (hi-lo)*float64(i)/Bands)
		s.edges[i] = max(1, min(fftSize/2-1, int(f*fftSize/float64(rate))))
	}
	for i := 1; i < len(s.edges); i++ {
		s.edges[i] = max(s.edges[i], s.edges[i-1]+1)
	}
	s.fft = make([]complex128, fftSize)
	return s
}

// feed 接收从帧 at 开始解码的立体声采样；流不测量频谱时忽略。
func (s *spectrum) feed(at int64, stereo []float32) {
	if s == nil {
		return
	}
	if s.accAt < 0 || at != s.accAt+int64(len(s.acc)) {
		// 开始处或跳转后：从块边界开始新块。
		s.acc = s.acc[:0]
		skip := (fftSize - at%fftSize) % fftSize
		if int(skip)*2 >= len(stereo) {
			s.accAt = -1
			return
		}
		stereo = stereo[skip*2:]
		at += skip
		s.accAt = at
	}
	for i := 0; i+1 < len(stereo); i += 2 {
		s.acc = append(s.acc, (stereo[i]+stereo[i+1])/2)
		if len(s.acc) == fftSize {
			s.analyze(s.accAt / fftSize)
			s.accAt += fftSize
			s.acc = s.acc[:0]
		}
	}
}

func (s *spectrum) analyze(chunk int64) {
	if chunk < 0 {
		return
	}
	for i, v := range s.acc {
		s.fft[i] = complex(float64(v*s.window[i]), 0)
	}
	fft(s.fft)
	var bands [Bands]float32
	for b := range Bands {
		var sum float64
		for k := s.edges[b]; k < s.edges[b+1]; k++ {
			sum += cmplx.Abs(s.fft[k])
		}
		mag := sum / float64(s.edges[b+1]-s.edges[b]) / (fftSize / 4)
		// 高频段能量较低：按人耳感知提升。
		mag *= 1 + float64(b)/6
		db := 20 * math.Log10(mag+1e-9)
		bands[b] = float32(math.Max(0, math.Min(1, (db+60)/52)))
	}
	s.mu.Lock()
	s.ring[chunk%int64(len(s.ring))] = measured{chunk, bands}
	s.mu.Unlock()
}

// at 返回 frame 所在块的频段值；未测量时返回 false。
func (s *spectrum) at(frame int64) ([Bands]float32, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := frame / fftSize
	if c < 0 {
		return [Bands]float32{}, false
	}
	m := s.ring[c%int64(len(s.ring))]
	if m.chunk != c {
		return [Bands]float32{}, false
	}
	return m.bands, true
}

// fft 原地变换 x；len(x) 为 2 的幂。
func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			wk := complex(1, 0)
			for k := range size / 2 {
				a, b := x[start+k], x[start+k+size/2]*wk
				x[start+k], x[start+k+size/2] = a+b, a-b
				wk *= w
			}
		}
	}
}
