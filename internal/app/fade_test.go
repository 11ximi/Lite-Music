package app

import (
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 封面显示后加载完成则淡入，首次显示前已就绪则直接显示。
func TestArtFadesIn(t *testing.T) {
	bmpSig := ui.NewSignal[*ui.Bitmap](nil)
	var in *ui.Animated
	tt := ui.NewTester(func() {
		in = artFadeIn(func() *ui.Bitmap { return bmpSig.Get() })
		ui.Box().Style(s.Width(40), s.Height(40), ui.LiveOpacity(in))
	}, 100, 100)
	tt.Frame()
	if v := in.Get(); v != 0 {
		t.Fatalf("shown %v while loading", v)
	}
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 4, 4)))
	bmpSig.Set(bmp)
	tt.Frame()
	tt.Advance(artFade.Duration / 3)
	if v := in.Get(); v <= 0 || v >= 1 {
		t.Errorf("shown %v a third of the way", v)
	}
	tt.Advance(artFade.Duration)
	if v := in.Get(); v != 1 {
		t.Errorf("shown %v once faded in", v)
	}

	readySig := ui.NewSignal(bmp)
	var readyIn *ui.Animated
	ready := ui.NewTester(func() {
		readyIn = artFadeIn(func() *ui.Bitmap { return readySig.Get() })
		ui.Box().Style(s.Width(40), s.Height(40), ui.LiveOpacity(readyIn))
	}, 100, 100)
	ready.Frame()
	if v := readyIn.Get(); v != 1 {
		t.Errorf("a cover ready at once shown %v", v)
	}
}
