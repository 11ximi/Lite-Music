// Package speech 在设备上生成播客字幕：Silero 检测语音片段，
// Qwen3-ASR 通过 sherpa-onnx 转写并添加标点；除下载模型外不联网。
package speech

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"runtime"
	"time"
)

// SampleRate 是模型输入采样率，单位为 Hz。
const SampleRate = 16000

// Segment 保存两次停顿间的语音文本及时间范围。
type Segment struct {
	Start, End time.Duration
	Text       string
}

// Source 提供待转写音频，按其采样率读取各声道交错的采样。
type Source interface {
	SampleRate() int
	Channels() int
	Read(dst []float32) (int, error)
}

// Recognizer 持有约 1 GB 的模型内存，直到关闭；Transcribe 不可并发调用。
type Recognizer struct {
	rec, vad uintptr
}

// NewRecognizer 加载 Download 保存在 root 下的模型和动态库。
func NewRecognizer(root string) (*Recognizer, error) {
	return newRecognizer(filepath.Join(root, ModelName), libDir(root))
}

func newRecognizer(dir, res string) (*Recognizer, error) {
	if err := load(res); err != nil {
		return nil, err
	}
	var cs cstrings
	cfg := cOfflineRecognizerConfig{
		feat:           cFeatureConfig{sampleRate: SampleRate, featureDim: 80},
		decodingMethod: cs.of("greedy_search"),
	}
	m := &cfg.model
	// 最多使用一半 CPU 核心且不超过 4 个线程，为界面和系统留出资源。
	m.numThreads = int32(min(max(runtime.NumCPU()/2, 1), 4))
	m.provider = cs.of("cpu")
	m.qwen3ASR = cQwen3ASR{
		convFrontend: cs.of(filepath.Join(dir, "conv_frontend.onnx")),
		encoder:      cs.of(filepath.Join(dir, "encoder.int8.onnx")),
		decoder:      cs.of(filepath.Join(dir, "decoder.int8.onnx")),
		tokenizer:    cs.of(filepath.Join(dir, "tokenizer")),
		// 片段最长 maxSpeech 秒，快速讲话约 150 字，需为标点留出余量。
		maxTotalLen:  768,
		maxNewTokens: 256,
		temperature:  1e-6,
		topP:         0.8,
		seed:         42,
	}
	r := &Recognizer{}
	r.rec = sherpa.createRecognizer(&cfg)
	if r.rec == 0 {
		return nil, errors.New("speech: the model would not load")
	}
	vc := cVadModelConfig{
		silero: cSileroVad{
			model:      cs.of(filepath.Join(res, "silero_vad.onnx")),
			threshold:  0.5,
			minSilence: 0.5,
			minSpeech:  0.25,
			windowSize: 512,
			maxSpeech:  maxSpeech,
		},
		sampleRate: SampleRate,
		numThreads: 1,
		provider:   cs.of("cpu"),
	}
	r.vad = sherpa.createVad(&vc, 2*maxSpeech)
	runtime.KeepAlive(cs)
	if r.vad == 0 {
		sherpa.destroyRecognizer(r.rec)
		return nil, errors.New("speech: the voice activity detector would not load")
	}
	return r, nil
}

// maxSpeech 单位为秒，超时后检测器会在较短停顿处分段。
const maxSpeech = 20

func (r *Recognizer) Close() {
	if r.vad != 0 {
		sherpa.destroyVad(r.vad)
	}
	if r.rec != 0 {
		sherpa.destroyRecognizer(r.rec)
	}
	r.rec, r.vad = 0, 0
}

// Transcribe 从节目位置 from 转写至 until；until 为 0 时读到结尾，ctx 取消时停止。
// src 应已定位到 from。每完成一段调用 said，并定期通过 heard 报告已完成位置。
func (r *Recognizer) Transcribe(ctx context.Context, src Source, from, until time.Duration, said func(Segment), heard func(time.Duration)) error {
	sherpa.vadReset(r.vad)
	rs := newResampler(src.SampleRate(), src.Channels())
	in := make([]float32, 8192*max(src.Channels(), 1))
	var out []float32
	var fed int64 // 已送入检测器的采样数
	limit := int64(-1)
	if until > from {
		limit = int64((until - from).Seconds() * SampleRate)
	}
	at := func(n int64) time.Duration { return from + time.Duration(n)*time.Second/SampleRate }
	// 已完成位置不包含检测器仍缓冲的音频，无论其中是否有语音。
	var done time.Duration
	lastHeard := from
	drain := func() error {
		for sherpa.vadEmpty(r.vad) == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
			seg := sherpa.vadFront(r.vad)
			start, n := seg.start, int64(seg.n)
			text := r.decode(seg)
			sherpa.destroySeg(seg)
			sherpa.vadPop(r.vad)
			s := Segment{Start: at(start), End: at(start + n), Text: text}
			done = s.End
			if s.Text != "" {
				said(s)
			}
		}
		return nil
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := src.Read(in)
		out = rs.push(out[:0], in[:n])
		end := limit >= 0 && fed+int64(len(out)) >= limit
		if end {
			out = out[:limit-fed]
		}
		if len(out) > 0 {
			sherpa.vadAccept(r.vad, &out[0], int32(len(out)))
			fed += int64(len(out))
		}
		if e := drain(); e != nil {
			return e
		}
		if done > lastHeard+2*time.Second {
			lastHeard = done
			heard(done)
		}
		if end || err == io.EOF {
			sherpa.vadFlush(r.vad)
			if e := drain(); e != nil {
				return e
			}
			heard(at(fed))
			return nil
		}
		if err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		// 静音且没有待处理片段时，已输入的音频均已完成。
		if sherpa.vadEmpty(r.vad) != 0 && sherpa.vadDetected(r.vad) == 0 {
			done = at(fed)
		}
	}
}

func (r *Recognizer) decode(seg *cSpeechSegment) string {
	if seg.n <= 0 {
		return ""
	}
	stream := sherpa.createStream(r.rec)
	defer sherpa.destroyStream(stream)
	sherpa.acceptWaveform(stream, SampleRate, seg.samples, seg.n)
	sherpa.decode(r.rec, stream)
	res := sherpa.result(stream)
	if res == nil {
		return ""
	}
	defer sherpa.destroyResult(res)
	return goString(res.text)
}
