package player

import (
	"errors"
	"io"
	"sync"

	"github.com/jfreymuth/oggvorbis"
)

// oggStream 为 audio 包解码 Ogg Vorbis 下载。确定时长需要文件末页，跳转需要
// 读取多处页面。因此边下边播时会立即开始，使用音源给出的时长；
// 只有请求跳转时才等待剩余文件。
type oggStream struct {
	dl       *download
	r        *oggvorbis.Reader
	seekable bool
	frames   int64 // 总帧数；未知时为 0
	channels int
	pos      int64
	buf      []float32
	spec     *spectrum
	drop     func() // 关闭流时释放下载
	once     sync.Once
}

func openOggStream(dl *download, durationMs int64) (*oggStream, error) {
	s := &oggStream{dl: dl, drop: dl.Close}
	dl.mu.Lock()
	whole := dl.done || dl.onDisk
	dl.mu.Unlock()
	var err error
	if whole {
		s.r, err = oggvorbis.NewReader(&downloadSeeker{downloadReader{d: dl}})
		s.seekable = true
	} else {
		// 用普通 reader，避免一开始就查找文件末尾。
		s.r, err = oggvorbis.NewReader(&downloadReader{d: dl})
	}
	if err != nil {
		return nil, err
	}
	s.channels = s.r.Channels()
	if s.channels < 1 {
		return nil, errors.New("ogg: no channels")
	}
	s.frames = s.r.Length()
	if s.frames <= 0 {
		s.frames = durationMs * int64(s.r.SampleRate()) / 1000
	}
	s.spec = newSpectrum(s.r.SampleRate())
	return s, nil
}

func (s *oggStream) SampleRate() int { return s.r.SampleRate() }
func (s *oggStream) Channels() int   { return 2 }

func (s *oggStream) Len() int64 {
	if s.frames <= 0 {
		return -1
	}
	return s.frames
}

// Read 始终输出立体声：单声道文件复制到双耳；多声道取前左和前右两个声道
// （Vorbis 仅在超过两声道时调整顺序；3 声道及以上时中置位于两者之间）。
func (s *oggStream) Read(dst []float32) (int, error) {
	frames := len(dst) / 2
	if frames == 0 {
		return 0, nil
	}
	want := frames * s.channels
	if cap(s.buf) < want {
		s.buf = make([]float32, want)
	}
	n, err := s.r.Read(s.buf[:want])
	got := n / s.channels
	right := 1
	switch {
	case s.channels == 1:
		right = 0
	case s.channels > 2:
		right = 2
	}
	for i := range got {
		frame := s.buf[i*s.channels : (i+1)*s.channels]
		dst[i*2], dst[i*2+1] = frame[0], frame[right]
	}
	if got > 0 {
		s.spec.feed(s.pos, dst[:got*2])
		s.pos += int64(got)
		return got * 2, nil
	}
	if err == io.ErrUnexpectedEOF {
		err = io.EOF
	}
	return 0, err
}

// SetPosition 跳到指定帧；若当前 reader 不能跳转，则换用可跳转的 reader
// 重新开始，这会等待剩余下载。
func (s *oggStream) SetPosition(frame int64) error {
	if !s.seekable {
		s.dl.waitFor(1 << 62)
		r, err := oggvorbis.NewReader(&downloadSeeker{downloadReader{d: s.dl}})
		if err != nil {
			return err
		}
		s.r, s.seekable = r, true
		if n := r.Length(); n > 0 {
			s.frames = n
		}
	}
	if err := s.r.SetPosition(frame); err != nil {
		return err
	}
	s.pos = frame
	return nil
}

func (s *oggStream) Close() error {
	s.once.Do(s.drop)
	return nil
}

func (s *oggStream) source() (*download, *spectrum) { return s.dl, s.spec }

// downloadSeeker 是可在歌曲中任意定位的 downloadReader。
// 大小未知时，定位到末尾会等待整个下载完成。
type downloadSeeker struct{ downloadReader }

func (r *downloadSeeker) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += r.pos
	case io.SeekEnd:
		size := r.d.waitFor(1 << 62)
		offset += size
	}
	if offset < 0 {
		return 0, errors.New("ogg: seek before the start")
	}
	r.pos = offset
	return offset, nil
}
