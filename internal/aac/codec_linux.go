package aac

import (
	"encoding/binary"

	"github.com/egoist/mygo/audio/aac"
	"github.com/egoist/mygo/audio/mp4"
	aacpcm "github.com/tphakala/go-aac/pcm"
)

func init() {
	mp4.RegisterCodec("mp4a", func(config []byte) (mp4.Codec, error) {
		fd, err := aacpcm.NewRawDecoder(config)
		if err != nil {
			return nil, err
		}
		return &codec{fd: fd}, nil
	})
}

type codec struct {
	fd  *aacpcm.FrameDecoder
	pcm []byte
}

func (c *codec) SampleRate() int   { return c.fd.SampleRate() }
func (c *codec) Reset()            { c.fd.Reset() }
func (c *codec) Preroll() int      { return 1 }
func (c *codec) PacketFrames() int { return aac.FrameLength }

func (c *codec) Decode(dst []float32, packet []byte) ([]float32, error) {
	pcm, n, err := c.fd.DecodeFrame(c.pcm[:0], packet)
	if err != nil {
		return dst, err
	}
	c.pcm = pcm
	channels := c.fd.Channels()
	right := 0
	if channels > 1 {
		right = 2
	}
	for i := range n {
		frame := pcm[i*channels*2:]
		dst = append(dst,
			float32(int16(binary.LittleEndian.Uint16(frame)))/(1<<15),
			float32(int16(binary.LittleEndian.Uint16(frame[right:])))/(1<<15))
	}
	return dst, nil
}
