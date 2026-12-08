package player

import (
	"encoding/binary"
	"errors"
	"io"
	"sync"

	"github.com/egoist/mygo/audio/aac"
	aacpcm "github.com/tphakala/go-aac/pcm"
)

// adtsStream 解码 .aac（ADTS 帧组成的 AAC）：每帧头记录帧长，边播放边定位帧。
// 完整文件一次找全以确定时长；边下边播时按音源给出的时长，帧到达后再定位。
// MyGo 的解码器在打开时找全所有帧，因此必须等整个流下载完。
type adtsStream struct {
	dl     *download
	fd     *aacpcm.FrameDecoder
	rate   int
	offs   []int64
	sizes  []int
	more   func() bool // 查找下一帧；全部找到后为 nil
	frames int64       // 总帧数；未知时为 -1
	next   int         // 下一个要解码的包
	pos    int64       // Read 下一个返回的帧
	skip   int64       // 此前要丢弃的帧数
	packet []byte
	pcm    []byte
	pend   []float32
	spec   *spectrum
	drop   func() // 关闭流时释放下载
	once   sync.Once
}

var adtsRates = [...]int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}

// adtsHeader 读取 ADTS 帧头，返回帧的字节长度与采样率。
func adtsHeader(h []byte) (length, rate int, ok bool) {
	if len(h) < 7 || h[0] != 0xff || h[1]&0xf6 != 0xf0 {
		return 0, 0, false
	}
	i := int(h[2] >> 2 & 15)
	length = int(h[3]&3)<<11 | int(h[4])<<3 | int(h[5]>>5)
	if i >= len(adtsRates) || length < 7 {
		return 0, 0, false
	}
	return length, adtsRates[i], true
}

func openADTSStream(dl *download, start, durationMs int64) (*adtsStream, error) {
	dl.waitFor(start + 7)
	_, rate, ok := adtsHeader(dl.peek(start, 7))
	if !ok {
		return nil, errors.New("aac: not an ADTS stream")
	}
	s := &adtsStream{dl: dl, fd: aacpcm.NewADTSDecoder(), rate: rate, frames: -1, drop: dl.Close}
	w := window{dl: dl}
	off := start
	s.more = func() bool {
		if dl.waitFor(off+7) < off+7 {
			return false
		}
		length, _, ok := adtsHeader(w.at(off, 7))
		if !ok {
			return false
		}
		s.offs = append(s.offs, off)
		s.sizes = append(s.sizes, length)
		off += int64(length)
		return true
	}
	dl.mu.Lock()
	whole := dl.done || dl.onDisk
	dl.mu.Unlock()
	if whole {
		for s.findMore() {
		}
	} else if durationMs > 0 {
		s.frames = durationMs * int64(rate) / 1000
	}
	s.spec = newSpectrum(rate)
	return s, nil
}

func (s *adtsStream) SampleRate() int { return s.rate }
func (s *adtsStream) Channels() int   { return 2 }
func (s *adtsStream) Len() int64      { return s.frames }

// findMore 查找下一帧（若还有）。全部找到后即可确定总帧数。
func (s *adtsStream) findMore() bool {
	if s.more == nil {
		return false
	}
	if s.more() {
		return true
	}
	s.more = nil
	s.frames = int64(len(s.offs)) * aac.FrameLength
	return false
}

func (s *adtsStream) Read(dst []float32) (int, error) {
	for len(s.pend) == 0 {
		for s.next >= len(s.offs) {
			if !s.findMore() {
				return 0, io.EOF
			}
		}
		var err error
		s.packet, err = readPacket(s.dl, s.offs[s.next], s.sizes[s.next], s.packet)
		if err != nil {
			if err == io.ErrUnexpectedEOF {
				err = io.EOF
			}
			return 0, err
		}
		s.next++
		pcm, n, err := s.fd.DecodeFrame(s.pcm[:0], s.packet)
		if err != nil {
			continue // 坏帧：跳到下一帧
		}
		s.pcm = pcm
		ch := s.fd.Channels()
		right := 0
		if ch > 1 {
			right = 2
		}
		out := s.pend[:0]
		for i := range n {
			f := pcm[i*ch*2:]
			out = append(out,
				float32(int16(binary.LittleEndian.Uint16(f)))/(1<<15),
				float32(int16(binary.LittleEndian.Uint16(f[right:])))/(1<<15))
		}
		drop := min(s.skip, int64(len(out)/2))
		s.skip -= drop
		s.pend = out[drop*2:]
	}
	n := copy(dst[:len(dst)/2*2], s.pend)
	s.pend = s.pend[n:]
	s.spec.feed(s.pos, dst[:n])
	s.pos += int64(n / 2)
	return n, nil
}

// SetPosition 跳到包含目标帧的帧：从前一帧开始解码（其声音与目标帧重叠），
// 并丢弃目标帧之前的数据。
func (s *adtsStream) SetPosition(frame int64) error {
	frame = max(frame, 0)
	if s.frames >= 0 {
		frame = min(frame, s.frames)
	}
	i := int(frame / aac.FrameLength)
	for i >= len(s.offs) && s.findMore() {
	}
	start := max(0, i-1)
	s.fd.Reset()
	s.next, s.pos = start, frame
	s.skip = frame - int64(start)*aac.FrameLength
	s.pend = nil
	return nil
}

func (s *adtsStream) Close() error {
	s.once.Do(s.drop)
	return nil
}

func (s *adtsStream) source() (*download, *spectrum) { return s.dl, s.spec }

// readPacket 把包读入 buf，未到齐时等待。
func readPacket(dl *download, off int64, size int, buf []byte) ([]byte, error) {
	if cap(buf) < size {
		buf = make([]byte, size)
	}
	buf = buf[:size]
	if _, err := (&downloadFile{dl: dl}).ReadAt(buf, off); err != nil {
		return nil, err
	}
	return buf, nil
}
