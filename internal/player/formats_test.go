package player

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"testing"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// seekLands 检查跳到各帧后播放的内容与顺序解码在该处的内容误差不超过 tol。
// seekSimilar 检查音频跳到各帧后与顺序解码的信噪比不低于 20 dB。
// 原生 AAC 解码器在重置后可能有极小的采样差异，
// 因此有损格式以内容相似度判定，而无损格式仍使用逐采样容差。
func seekSimilar(t *testing.T, b []byte, ref []float32, frames ...int64) {
	t.Helper()
	s, err := openStream(downloaded(b), 0)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 4096)
	for _, frame := range frames {
		if err := s.SetPosition(frame); err != nil {
			t.Fatal(err)
		}
		n, err := s.Read(buf)
		if err != nil || n == 0 {
			t.Fatalf("seek to %d: read %d: %v", frame, n, err)
		}
		if db := snr(buf[:n], ref[frame*2:]); db < 20 {
			t.Errorf("seek to %d: %.1f dB from sequential decode", frame, db)
		}
	}
}

// seekLands 检查跳到各帧后播放的内容与顺序解码在该处的内容误差不超过 tol。
func seekLands(t *testing.T, b []byte, ref []float32, tol float64, frames ...int64) {
	t.Helper()
	s, err := openStream(downloaded(b), 0)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 4096)
	for _, frame := range frames {
		if err := s.SetPosition(frame); err != nil {
			t.Fatal(err)
		}
		n, err := s.Read(buf)
		if err != nil {
			t.Fatal(err)
		}
		if d := maxDiff(buf[:n], ref[frame*2:]); d > tol {
			t.Errorf("seek to %d: off by up to %.4f", frame, d)
		}
	}
}

// snr 返回 got 与 ref 的差异比 ref 低多少 dB。
func snr(got, ref []float32) float64 {
	var sig, noise float64
	for i := range min(len(got), len(ref)) {
		sig += float64(ref[i]) * float64(ref[i])
		d := float64(got[i] - ref[i])
		noise += d * d
	}
	return 10 * math.Log10(sig/noise)
}

// ALAC .m4a 精确播放编码前的采样（seek.flac 的前两秒），并能跳到指定帧。
func TestALAC(t *testing.T) {
	b := readFixture(t, "seek.m4a")
	got := decodeAll(t, b)
	flac := decodeAll(t, readFixture(t, "seek.flac"))
	if len(got) != 2*44100*2 {
		t.Fatalf("decoded %d samples", len(got))
	}
	if d := maxDiff(got, flac); d != 0 {
		t.Fatalf("off from the FLAC by up to %g", d)
	}
	seekLands(t, b, got, 0, 0, 1, 4095, 4096, 50000, 88199)
}

// AAC .m4a 按编辑列表（edit list）丢弃编码器预填充，因此与原音频对齐且时长一致。
// 跳转时会解码前一个包，其声音与目标包重叠。
func TestAACInMP4(t *testing.T) {
	b := readFixture(t, "seek-aac.m4a")
	s, err := openStream(downloaded(b), 0)
	if err != nil {
		t.Fatal(err)
	}
	if s.SampleRate() != 44100 || s.Len() != 3*44100 {
		t.Fatalf("rate %d, length %d", s.SampleRate(), s.Len())
	}
	got := decodeAll(t, b)
	if len(got) != 3*44100*2 {
		t.Fatalf("decoded %d samples", len(got))
	}
	if db := snr(got, decodeAll(t, readFixture(t, "seek.flac"))); db < 20 {
		t.Errorf("%.1f dB from the source", db)
	}
	// 编码器替换的噪声每次解码都不同。
	seekSimilar(t, b, got, 0, 1, 4096, 50000, 123457)
}

// 分片的 AAC .m4a（如 DASH 流）播放内容与完整文件相同。其影片头（movie header）
// 没有编辑列表，因此编码器预填充也会播放：分片内容相当于完整文件去掉预填充后的部分。
func TestFragmentedAAC(t *testing.T) {
	b := readFixture(t, "seek-aac-frag.m4a")
	got := decodeAll(t, b)
	whole := decodeAll(t, readFixture(t, "seek-aac.m4a"))
	const prime = 1024
	if len(got) < len(whole)+prime*2 {
		t.Fatalf("decoded %d samples, the whole file %d", len(got), len(whole))
	}
	if db := snr(got[prime*2:], whole); db < 20 {
		t.Errorf("%.1f dB from the whole file", db)
	}
	seekSimilar(t, b, got, 0, 1, 4096, 50000, 123457)
}

// AAC 的每个包都解码为 1024 帧，与容器声明的时长无关；跳转会落在顺序解码
// 对应帧的位置。某些网站的文件在开头附近有一个包短几帧，导致其后的每次跳转
// 都偏移同样帧数，跳转后约一秒的音频会错位。
func TestAACPacketsOfOtherDurations(t *testing.T) {
	b := bytes.Clone(readFixture(t, "seek-aac-frag.m4a"))
	// 头部声明第一个分片的包时长是 1016 帧。
	at := bytes.Index(b, []byte("tfhd")) + 4 + 8
	if binary.BigEndian.Uint32(b[at:]) != 1024 {
		t.Fatal("no default duration where expected")
	}
	binary.BigEndian.PutUint32(b[at:], 1016)
	got := decodeAll(t, b)
	for _, frame := range []int64{50000, 100000, 100001} {
		s, err := openStream(downloaded(b), 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.SetPosition(frame); err != nil {
			t.Fatal(err)
		}
		var read []float32
		buf := make([]float32, 4096)
		for len(read) < 44100 {
			n, err := s.Read(buf)
			read = append(read, buf[:n]...)
			if err != nil {
				break
			}
		}
		if db := snr(read, got[frame*2:]); db < 20 {
			t.Errorf("seek to %d: %.1f dB from decoding straight through", frame, db)
		}
	}
}

// 分片 .m4a 在只有第一个分片到达时即可播放，时长取自索引，
// 与网站 DASH 流的到达方式一致。
func TestFragmentedComingIn(t *testing.T) {
	b := readFixture(t, "seek-aac-frag.m4a")
	got := decodeAll(t, b)
	dl := downloaded(b)
	dl.n, dl.done = 10<<10, false
	s, err := openStream(dl, 0)
	if err != nil {
		t.Fatal(err)
	}
	if s.Len()*2 != int64(len(got)) {
		t.Fatalf("length %d, though %d frames decode", s.Len(), len(got)/2)
	}
	buf := make([]float32, 4096)
	n, err := s.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if d := maxDiff(buf[:n], got); d > 0.05 {
		t.Errorf("off by up to %.4f", d)
	}
}

// 分片 .m4a 中的 FLAC（如无损 DASH 流）解码结果与 FLAC 文件采样完全一致，
// 并能跳到指定帧。
func TestFragmentedFLAC(t *testing.T) {
	b := readFixture(t, "seek-flac-frag.m4a")
	got := decodeAll(t, b)
	flac := decodeAll(t, readFixture(t, "seek.flac"))
	if len(got) != len(flac) {
		t.Fatalf("decoded %d samples, the FLAC %d", len(got), len(flac))
	}
	if d := maxDiff(got, flac); d != 0 {
		t.Fatalf("off from the FLAC by up to %g", d)
	}
	seekLands(t, b, got, 0, 0, 1, 4095, 4096, 50000, 88199)
}

// 完整的 ADTS 帧 AAC 文件可从帧得出时长；边下边播时使用音源给出的时长，
// 跳到尚未定位的位置会继续查找帧直到该处。
func TestADTS(t *testing.T) {
	b := readFixture(t, "seek.aac")
	s, err := openStream(downloaded(b), 0)
	if err != nil {
		t.Fatal(err)
	}
	frames := s.Len()
	if s.SampleRate() != 44100 || frames%1024 != 0 || frames < 3*44100 {
		t.Fatalf("rate %d, length %d", s.SampleRate(), frames)
	}
	got := decodeAll(t, b)
	if int64(len(got)) != frames*2 {
		t.Fatalf("decoded %d samples of %d", len(got), frames*2)
	}
	seekSimilar(t, b, got, 0, 1, 4096, 50000, 123457)

	dl := downloaded(b)
	dl.done = false
	s, err = openStream(dl, 3000)
	if err != nil {
		t.Fatal(err)
	}
	if s.Len() != 3*44100 {
		t.Fatalf("length %d: not what the source said", s.Len())
	}
	if err := s.SetPosition(123457); err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 4096)
	n, err := s.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if d := maxDiff(buf[:n], got[123457*2:]); d > 0.05 {
		t.Errorf("off by up to %.4f", d)
	}
}

// wavFile 按给定的格式标签、声道数和位数生成包含 data 的 WAV，
// 并在其前放置一些写入器会加的 LIST 块。
func wavFile(tag, channels, bits, rate int, data []byte) []byte {
	align := channels * ((bits + 7) / 8)
	le16 := func(v int) []byte { return binary.LittleEndian.AppendUint16(nil, uint16(v)) }
	le32 := func(v int) []byte { return binary.LittleEndian.AppendUint32(nil, uint32(v)) }
	var b []byte
	b = append(b, "RIFF"...)
	b = append(b, le32(0)...)
	b = append(b, "WAVE"...)
	b = append(b, "fmt "...)
	b = append(b, le32(16)...)
	b = append(b, le16(tag)...)
	b = append(b, le16(channels)...)
	b = append(b, le32(rate)...)
	b = append(b, le32(rate*align)...)
	b = append(b, le16(align)...)
	b = append(b, le16(bits)...)
	b = append(b, "LIST"...)
	b = append(b, le32(5)...)
	b = append(b, "INFOx\x00"...) // 奇数长度，因此需要填充
	b = append(b, "data"...)
	b = append(b, le32(len(data))...)
	b = append(b, data...)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	return b
}

// WAV 按原样播放各种格式的采样，单声道会复制到双耳，跳转可精确到帧。
func TestWAV(t *testing.T) {
	const n = 3000
	wave := func(i int) float64 { return 0.8 * math.Sin(float64(i)/7) }
	var s16, s24, f32, u8 []byte
	for i := range n {
		l, r := wave(i), -wave(i)
		s16 = binary.LittleEndian.AppendUint16(s16, uint16(int16(l*32767)))
		s16 = binary.LittleEndian.AppendUint16(s16, uint16(int16(r*32767)))
		v := int32(l * (1<<23 - 1))
		s24 = append(s24, byte(v), byte(v>>8), byte(v>>16))
		f32 = binary.LittleEndian.AppendUint32(f32, math.Float32bits(float32(l)))
		f32 = binary.LittleEndian.AppendUint32(f32, math.Float32bits(float32(r)))
		u8 = append(u8, byte(int(l*127)+128))
	}
	tests := []struct {
		name  string
		file  []byte
		mono  bool
		right float64 // 右声道相对左声道的系数
		tol   float64
	}{
		{"16-bit stereo", wavFile(1, 2, 16, 44100, s16), false, -1, 2.0 / 32767},
		{"24-bit mono", wavFile(1, 1, 24, 48000, s24), true, 1, 1.0 / (1 << 22)},
		{"float stereo", wavFile(3, 2, 32, 44100, f32), false, -1, 1e-7},
		{"8-bit mono", wavFile(1, 1, 8, 8000, u8), true, 1, 2.0 / 127},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decodeAll(t, tt.file)
			if len(got) != n*2 {
				t.Fatalf("decoded %d samples", len(got))
			}
			for i := range n {
				if d := math.Abs(float64(got[2*i]) - wave(i)); d > tt.tol {
					t.Fatalf("frame %d: left %f, want %f", i, got[2*i], wave(i))
				}
				if d := math.Abs(float64(got[2*i+1]) - tt.right*wave(i)); d > tt.tol {
					t.Fatalf("frame %d: right %f, want %f", i, got[2*i+1], tt.right*wave(i))
				}
			}
			seekLands(t, tt.file, got, 0, 0, 1, 1234, 2999)
		})
	}
}

// 边写边发、未声明数据长度的 WAV 会播放到文件末尾。
func TestWAVOfUnknownLength(t *testing.T) {
	b := wavFile(1, 2, 16, 44100, make([]byte, 4000))
	binary.LittleEndian.PutUint32(b[len(b)-4000-4:], 0)
	if got := decodeAll(t, b); len(got) != 2000 {
		t.Fatalf("decoded %d samples", len(got))
	}
}
