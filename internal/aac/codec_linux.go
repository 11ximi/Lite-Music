//go:build linux && !android

package aac

import (
	"encoding/binary"

	mygoaac "github.com/egoist/mygo/audio/aac"
	"github.com/egoist/mygo/audio/mp4"
	aacpcm "github.com/tphakala/go-aac/pcm"
)

func init() {
	mp4.RegisterCodec("mp4a", func(asc []byte) (mp4.Codec, error) {
		fd, err := aacpcm.NewRawDecoder(asc)
		if err != nil {
			return nil, err
		}
		return &goAACCodec{fd: fd}, nil
	})
}

type goAACCodec struct {
	fd  *aacpcm.FrameDecoder
	pcm []byte
}

func (c *goAACCodec) SampleRate() int   { return c.fd.SampleRate() }
func (c *goAACCodec) Reset()            { c.fd.Reset() }
func (c *goAACCodec) Preroll() int      { return 1 }
func (c *goAACCodec) PacketFrames() int { return mygoaac.FrameLength }

func (c *goAACCodec) Decode(dst []float32, packet []byte) ([]float32, error) {
	pcm, n, err := c.fd.DecodeFrame(c.pcm[:0], packet)
	if err != nil {
		return dst, err
	}
	c.pcm = pcm
	ch := c.fd.Channels()
	right := 0
	if ch > 1 {
		right = 2
	}
	for i := range n {
		f := pcm[i*ch*2:]
		dst = append(dst,
			float32(int16(binary.LittleEndian.Uint16(f)))/(1<<15),
			float32(int16(binary.LittleEndian.Uint16(f[right:])))/(1<<15))
	}
	return dst, nil
}
