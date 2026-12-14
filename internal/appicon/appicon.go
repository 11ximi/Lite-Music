// Package appicon 把应用图标转成 Windows 的 .ico：每个尺寸一帧 PNG，
// 便于按内容哈希命名并让快捷方式引用新的路径，绕开资源管理器按路径缓存的旧图标。
package appicon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"

	xdraw "golang.org/x/image/draw"
)

// Sizes 是 .ico 保存的尺寸，与 Windows 的标题栏、任务栏、Alt-Tab 和大图标一致。
var Sizes = []int{256, 128, 64, 48, 32, 16}

// ICO 把 PNG 应用图标缩放到 Sizes，编码成 .ico 的各帧。
func ICO(src []byte) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}
	frames := make([][]byte, len(Sizes))
	for i, size := range Sizes {
		scaled := image.NewNRGBA(image.Rect(0, 0, size, size))
		xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), img, img.Bounds(), xdraw.Src, nil)
		var buf bytes.Buffer
		if err := png.Encode(&buf, scaled); err != nil {
			return nil, err
		}
		frames[i] = buf.Bytes()
	}
	var out bytes.Buffer
	header := make([]byte, 6)
	binary.LittleEndian.PutUint16(header[2:], 1)                  // 1 是图标
	binary.LittleEndian.PutUint16(header[4:], uint16(len(Sizes))) // 帧数
	out.Write(header)
	offset := 6 + 16*len(Sizes)
	for i, size := range Sizes {
		entry := make([]byte, 16)
		if size < 256 {
			entry[0], entry[1] = byte(size), byte(size)
		} // 宽高为 0 表示 256
		binary.LittleEndian.PutUint16(entry[4:], 1)  // 色彩平面
		binary.LittleEndian.PutUint16(entry[6:], 32) // 每像素位数
		binary.LittleEndian.PutUint32(entry[8:], uint32(len(frames[i])))
		binary.LittleEndian.PutUint32(entry[12:], uint32(offset))
		out.Write(entry)
		offset += len(frames[i])
	}
	for _, frame := range frames {
		out.Write(frame)
	}
	return out.Bytes(), nil
}

// Parse 返回每个尺寸的 PNG 帧，0 表示 256。只接受本包写出的 PNG 帧。
func Parse(b []byte) (map[int][]byte, error) {
	if len(b) < 6 || binary.LittleEndian.Uint16(b[2:]) != 1 {
		return nil, errors.New("appicon: not an .ico")
	}
	count := int(binary.LittleEndian.Uint16(b[4:]))
	if len(b) < 6+16*count {
		return nil, errors.New("appicon: truncated .ico")
	}
	frames := make(map[int][]byte, count)
	for i := range count {
		entry := b[6+16*i:]
		size := int(entry[0])
		if size == 0 {
			size = 256
		}
		n := int(binary.LittleEndian.Uint32(entry[8:]))
		off := int(binary.LittleEndian.Uint32(entry[12:]))
		if n <= 0 || off < 0 || off+n > len(b) {
			return nil, fmt.Errorf("appicon: frame %d is out of bounds", size)
		}
		frame := b[off : off+n]
		if !bytes.HasPrefix(frame, []byte("\x89PNG\r\n\x1a\n")) {
			return nil, fmt.Errorf("appicon: frame %d is not a PNG", size)
		}
		frames[size] = frame
	}
	return frames, nil
}

// Largest 返回尺寸最大的一帧 PNG，用作窗口图标。
func Largest(b []byte) ([]byte, error) {
	frames, err := Parse(b)
	if err != nil {
		return nil, err
	}
	best, size := []byte(nil), -1
	for s, frame := range frames {
		if s > size {
			best, size = frame, s
		}
	}
	if best == nil {
		return nil, errors.New("appicon: no frames")
	}
	return best, nil
}
