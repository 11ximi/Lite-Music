package appicon

import (
	"bytes"
	"os"
	"slices"
	"testing"

	"image/png"
)

// resources/app.ico 是提交的构建产物：重新生成应与仓库中的一致，否则先运行 go run ./icon/pack。
func TestCommittedIconMatchesThePNG(t *testing.T) {
	src, err := os.ReadFile("../../resources/icon.png")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../../resources/app.ico")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ICO(src)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("resources/app.ico is stale: run go run ./icon/pack (%d bytes, want %d)", len(want), len(got))
	}
}

// 每帧都是可解码的正方形 PNG，且覆盖 Windows 用到的大小。
func TestFramesDecode(t *testing.T) {
	b, err := os.ReadFile("../../resources/app.ico")
	if err != nil {
		t.Fatal(err)
	}
	frames, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	var sizes []int
	for size := range frames {
		sizes = append(sizes, size)
	}
	slices.Sort(sizes)
	if want := []int{16, 32, 48, 64, 128, 256}; !slices.Equal(sizes, want) {
		t.Fatalf("sizes %v, want %v", sizes, want)
	}
	for size, frame := range frames {
		img, err := png.Decode(bytes.NewReader(frame))
		if err != nil {
			t.Fatalf("%d: %v", size, err)
		}
		if b := img.Bounds(); b.Dx() != size || b.Dy() != size {
			t.Errorf("%d is %dx%d", size, b.Dx(), b.Dy())
		}
	}
	largest, err := Largest(b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(largest, frames[256]) {
		t.Error("Largest is not the 256 frame")
	}
}
