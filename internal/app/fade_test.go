package app

import (
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 封面显示后加载完成则淡入，首次显示前已就绪则直接显示。
func TestArtFadesIn(t *testing.T) {
	bmp := ui.NewSignal[*ui.Bitmap](nil)
	var anim *ui.Animated
	tt := newTester(t, func() {
		anim = coverFade(bmp.Get)
		ui.Box().Style(s.Width(40), s.Height(40), ui.LiveOpacity(anim))
	}, 100, 100)
	tt.Frame()
	if in := anim.Peek(); in != 0 {
		t.Fatalf("shown %v while loading", in)
	}
	readyBmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 4, 4)))
	bmp.Set(readyBmp)
	tt.Frame()
	tt.Advance(artFade.Duration / 3)
	if in := anim.Peek(); in <= 0 || in >= 1 {
		t.Errorf("shown %v a third of the way", in)
	}
	tt.Advance(artFade.Duration)
	if in := anim.Peek(); in != 1 {
		t.Errorf("shown %v once faded in", in)
	}

	var readyAnim *ui.Animated
	readySig := ui.NewSignal(readyBmp)
	ready := newTester(t, func() {
		readyAnim = coverFade(readySig.Get)
		ui.Box().Style(s.Width(40), s.Height(40), ui.LiveOpacity(readyAnim))
	}, 100, 100)
	ready.Frame()
	if in := readyAnim.Peek(); in != 1 {
		t.Errorf("a cover ready at once shown %v", in)
	}
}
