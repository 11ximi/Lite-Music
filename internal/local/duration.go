package local

import (
	"encoding/binary"
	"io"

	"github.com/jfreymuth/oggvorbis"
)

// 直接从格式信息计算时长，避免扫描时解码整首歌曲：MP3、FLAC 读开头，Ogg 读末页。

// id3v2Size 返回文件开头 ID3v2 标签的字节数，不存在则返回 0。
func id3v2Size(r io.ReaderAt) int64 {
	var h [10]byte
	if _, err := r.ReadAt(h[:], 0); err != nil || string(h[:3]) != "ID3" {
		return 0
	}
	size := int64(h[6]&0x7f)<<21 | int64(h[7]&0x7f)<<14 | int64(h[8]&0x7f)<<7 | int64(h[9]&0x7f)
	size += 10
	if h[5]&0x10 != 0 { // 含页脚
		size += 10
	}
	return size
}

// flacDuration 从首个 STREAMINFO 块读取毫秒时长，无法确定时返回 0。
func flacDuration(r io.ReaderAt) int64 {
	var b [4 + 4 + 18]byte
	if _, err := r.ReadAt(b[:], id3v2Size(r)); err != nil || string(b[:4]) != "fLaC" || b[4]&0x7f != 0 {
		return 0
	}
	info := b[8:]
	rate := int64(info[10])<<12 | int64(info[11])<<4 | int64(info[12])>>4
	samples := int64(info[13]&0x0f)<<32 | int64(binary.BigEndian.Uint32(info[14:18]))
	if rate == 0 {
		return 0
	}
	return samples * 1000 / rate
}

// frameHeader 保存 MP3 帧头前四字节的信息。
type frameHeader struct {
	version int // 1、2，或用 25 表示 MPEG 2.5
	layer   int
	bitRate int // kbps
	rate    int // 每秒采样数
	mono    bool
	samples int // 每帧采样数
	length  int // 帧长，单位为字节
}

var mp3BitRates = [5][15]int{
	{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448}, // MPEG 1，层 I
	{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384},    // 层 II
	{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320},     // 层 III
	{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256},    // MPEG 2 和 2.5，层 I
	{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},         // 层 II 和 III
}

var mp3Rates = map[int][3]int{
	1:  {44100, 48000, 32000},
	2:  {22050, 24000, 16000},
	25: {11025, 12000, 8000},
}

// parseFrameHeader 解析 MP3 帧头；自由格式帧不提供比特率，因此不支持。
func parseFrameHeader(b []byte) (frameHeader, bool) {
	var h frameHeader
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe0 != 0xe0 {
		return h, false
	}
	switch b[1] >> 3 & 3 {
	case 0:
		h.version = 25
	case 2:
		h.version = 2
	case 3:
		h.version = 1
	default:
		return h, false
	}
	h.layer = 4 - int(b[1]>>1&3)
	bitIndex, rateIndex := int(b[2]>>4), int(b[2]>>2&3)
	if h.layer == 4 || bitIndex == 0 || bitIndex == 15 || rateIndex == 3 {
		return h, false
	}
	table := h.layer - 1
	if h.version != 1 {
		table = 3
		if h.layer != 1 {
			table = 4
		}
	}
	h.bitRate = mp3BitRates[table][bitIndex]
	h.rate = mp3Rates[h.version][rateIndex]
	h.mono = b[3]>>6 == 3
	pad := int(b[2] >> 1 & 1)
	switch {
	case h.layer == 1:
		h.samples = 384
		h.length = (12000*h.bitRate/h.rate + pad) * 4
	case h.layer == 3 && h.version != 1:
		h.samples = 576
		h.length = 72000*h.bitRate/h.rate + pad
	default:
		h.samples = 1152
		h.length = 144000*h.bitRate/h.rate + pad
	}
	return h, true
}

// mp3Search 限制标签之后的音频起点搜索范围，兼容标签工具留下的填充。
const mp3Search = 128 << 10

// mp3Duration 优先使用首帧中的 VBR 帧数，否则按文件大小和比特率估算毫秒时长。
// 未找到帧时返回 0。
func mp3Duration(r io.ReaderAt, size int64) int64 {
	start := id3v2Size(r)
	if start >= size {
		return 0
	}
	buf := make([]byte, min(mp3Search, size-start))
	n, err := r.ReadAt(buf, start)
	if err != nil && err != io.EOF {
		return 0
	}
	buf = buf[:n]
	for i := 0; i+4 <= len(buf); i++ {
		h, ok := parseFrameHeader(buf[i:])
		if !ok || !followed(buf, i, h) {
			continue
		}
		if frames := countedFrames(buf[i:], h); frames > 0 {
			return frames * int64(h.samples) * 1000 / int64(h.rate)
		}
		audio := size - start - int64(i)
		var last [3]byte
		if _, err := r.ReadAt(last[:], size-128); err == nil && string(last[:]) == "TAG" {
			audio -= 128
		}
		return audio * 8 / int64(h.bitRate)
	}
	return 0
}

// followed 检查下一帧是否匹配，避免将偶然的同步字节当作音频起点。
func followed(buf []byte, i int, h frameHeader) bool {
	next := i + h.length
	if next+4 > len(buf) {
		return true // 数据不足，无法进一步判断
	}
	n, ok := parseFrameHeader(buf[next:])
	return ok && n.version == h.version && n.layer == h.layer && n.rate == h.rate
}

// countedFrames 从首帧的 Xing、Info 或 VBRI 头读取帧数，没有则返回 0。
func countedFrames(frame []byte, h frameHeader) int64 {
	side := 32 // Xing 位于边信息之后
	switch {
	case h.version == 1 && h.mono:
		side = 17
	case h.version != 1 && h.mono:
		side = 9
	case h.version != 1:
		side = 17
	}
	if at := 4 + side; len(frame) >= at+12 {
		if tag := string(frame[at : at+4]); tag == "Xing" || tag == "Info" {
			const hasFrames = 1
			if binary.BigEndian.Uint32(frame[at+4:])&hasFrames != 0 {
				return int64(binary.BigEndian.Uint32(frame[at+8:]))
			}
		}
	}
	const vbri = 4 + 32 // VBRI 固定偏移
	if len(frame) >= vbri+18 && string(frame[vbri:vbri+4]) == "VBRI" {
		return int64(binary.BigEndian.Uint32(frame[vbri+14:]))
	}
	return 0
}

// oggDuration 从 Ogg Vorbis 末页读取毫秒时长，格式错误或解码器 panic 时返回 0。
func oggDuration(r io.ReaderAt, size int64) (ms int64) {
	defer func() {
		if recover() != nil {
			ms = 0
		}
	}()
	d, err := oggvorbis.NewReader(io.NewSectionReader(r, 0, size))
	if err != nil || d.SampleRate() == 0 {
		return 0
	}
	return d.Length() * 1000 / int64(d.SampleRate())
}
