package app

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// longHome 为首页提供足够多的歌单以支持滚动。
func longHome(a *app) {
	for i := range 40 {
		a.mine = append(a.mine, music.Playlist{ID: fmt.Sprint(i + 1), Name: "歌单", Mine: true})
	}
	a.mineCollapsed = true
}

// 内容延伸到视口外时显示边缘遮罩：初始显示底部，滚到底后显示顶部。
func TestScrollEdgesFollowContent(t *testing.T) {
	a := newTestApp()
	longHome(a)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if a.underTop {
		t.Error("top edge shows before scrolling")
	}
	if !a.underBottom {
		t.Error("no bottom edge over a long page")
	}
	tt.Scroll(ui.Point{X: 800, Y: 400}, 0, 100000)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	if !a.underTop {
		t.Error("no top edge after scrolling")
	}
	if a.underBottom {
		t.Error("bottom edge shows at the end of the page")
	}
}

// 内容完全放得下时不显示边缘遮罩。
func TestShortPageHasNoEdges(t *testing.T) {
	a := newTestApp()
	a.mine = []music.Playlist{{ID: "1", Name: "歌单", Mine: true}}
	tt := ui.NewTester(a.view, 1200, 1400)
	tt.Frame()
	if a.underTop || a.underBottom {
		t.Errorf("edges on a page that fits: top %v bottom %v", a.underTop, a.underBottom)
	}
}

// 账号菜单开关不应重置播放器边缘；此前无键内容容器被重建，遮罩重新渐入并短暂露出底层页面。
func TestAccountMenuKeepsPlayerEdge(t *testing.T) {
	a := newTestApp()
	a.account = &music.Account{ID: "1", Name: "小明"}
	longHome(a)
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	// 取播放器底部、菜单阴影右侧的像素。
	bar := func() *image.RGBA {
		img := tt.Image()
		s := float32(img.Bounds().Dx()) / 1000
		r := image.Rect(int((sidebarWidth+60)*s), int((700-playerBarHeight)*s), img.Bounds().Dx(), img.Bounds().Dy())
		out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
		return out
	}
	want := bar()
	for _, step := range []string{"open", "close"} {
		if err := tt.Click("小明"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !bytes.Equal(bar().Pix, want.Pix) {
			t.Fatalf("the player's edge changed on %s", step)
		}
	}
}
