package app

import (
	"image"
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
)

// 头像异步加载完成后必须局部重绘；此前只读取一次缓存，头像到达后仍停在占位圆。
func TestAccountAvatarUpdatesWhenArtworkArrives(t *testing.T) {
	a := newTestApp()
	a.account = &music.Account{ID: "1", Name: "Alex", ImageURL: "cover:avatar"}
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	name, ok := tt.AccessByRole(ui.RoleText, "Alex")
	if !ok {
		t.Fatalf("account name missing: %q", tt.Texts())
	}
	// 账号行左内边距 8、头像直径 24、头像到名字间距 8；头像中心在名字左侧 20 DIP。
	cx := int(name.Bounds.X - 20)
	cy := int(name.Bounds.Y + name.Bounds.H/2)
	before := tt.Image().RGBAAt(cx, cy)

	avatar := image.NewRGBA(image.Rect(0, 0, 48, 48))
	for y := range 48 {
		for x := range 48 {
			avatar.SetRGBA(x, y, color.RGBA{30, 180, 110, 255})
		}
	}
	a.art.art[sized("cover:avatar", 72)] = &artwork{bmp: ui.NewBitmap(avatar), tint: s.RGB(30, 180, 110)}
	a.modelChanged()
	settled(tt)
	after := tt.Image().RGBAAt(cx, cy)
	if after == before {
		t.Fatalf("avatar did not repaint after artwork loaded: %v", after)
	}
	if after.G < 120 || after.G < after.R+40 || after.G < after.B+30 {
		t.Fatalf("avatar center is not artwork color: %v", after)
	}
}
