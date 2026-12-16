package player

import (
	"errors"
	"io"
	"math"
	"sync"

	_ "github.com/YisuCoder/Lite-Music/internal/aac" // MP4 中的 AAC（Linux 保持纯 Go）
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/audio/flac"
	"github.com/egoist/mygo/audio/mp4"
)

// downloadFile 让 MyGo 的解码器像文件一样读取下载：未到达的字节会等待。
// 大小未知的下载会报告尽可能大的长度，以免为了得知大小而等待全部下载完。
type downloadFile struct {
	dl  *download
	pos int64
}

func (f *downloadFile) ReadAt(b []byte, off int64) (int, error) {
	f.dl.waitFor(off + int64(len(b)))
	f.dl.mu.Lock()
	defer f.dl.mu.Unlock()
	n, err := f.dl.readAt(b, off)
	if n < len(b) && err == nil {
		err = f.dl.err
		if err == nil {
			err = io.ErrUnexpectedEOF // 被截断
		}
	}
	return n, err
}

func (f *downloadFile) Read(b []byte) (int, error) {
	r := downloadReader{d: f.dl, pos: f.pos}
	n, err := r.Read(b)
	f.pos = r.pos
	return n, err
}

func (f *downloadFile) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		off += f.pos
	case io.SeekEnd:
		f.dl.mu.Lock()
		size := f.dl.size
		if f.dl.done || f.dl.onDisk {
			size = f.dl.n
		}
		f.dl.mu.Unlock()
		if size <= 0 {
			size = math.MaxInt64
		}
		off += size
	}
	if off < 0 {
		return 0, errors.New("player: seek before the start")
	}
	f.pos = off
	return off, nil
}

// decodedStream 用 MyGo 的解码器解码下载，并为可视化器测量解码音频的频谱。
type decodedStream struct {
	audio.Decoder
	dl   *download
	pos  int64 // Read 下一个返回的帧
	spec *spectrum
	drop func() // 关闭流时释放下载
	once sync.Once
}

// openDecoded 用 MyGo 的解码器 open 打开 dl；这些解码器只输出立体声。
func openDecoded(dl *download, open func(io.ReadSeeker) (audio.Decoder, error)) (*decodedStream, error) {
	d, err := open(&downloadFile{dl: dl})
	if err != nil {
		return nil, err
	}
	if d.Channels() != 2 {
		return nil, errors.New("player: not stereo")
	}
	return &decodedStream{Decoder: d, dl: dl, spec: newSpectrum(d.SampleRate()), drop: dl.Close}, nil
}

// openMP4Stream 打开 .m4a（ALAC、FLAC 或 AAC）。分片文件（如 DASH 流）
// 随分片到达播放，时长取自索引。
func openMP4Stream(dl *download) (*decodedStream, error) { return openDecoded(dl, mp4.NewDecoder) }

// openFLACStream 打开 FLAC 文件（无损与 Hi-Res 流）；跳转可精确到采样点。
func openFLACStream(dl *download) (*decodedStream, error) { return openDecoded(dl, flac.NewDecoder) }

func (s *decodedStream) Read(dst []float32) (int, error) {
	n, err := s.Decoder.Read(dst)
	s.spec.feed(s.pos, dst[:n])
	s.pos += int64(n / 2)
	return n, err
}

func (s *decodedStream) SetPosition(frame int64) error {
	s.pos = max(frame, 0)
	if n := s.Len(); n >= 0 {
		s.pos = min(s.pos, n)
	}
	return s.Decoder.SetPosition(frame)
}

func (s *decodedStream) Close() error {
	s.once.Do(s.drop)
	return nil
}

func (s *decodedStream) source() (*download, *spectrum) { return s.dl, s.spec }
