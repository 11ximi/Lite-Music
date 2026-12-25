package app

import (
	"image"
	"image/draw"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
)

// 已登录账号行直接显示登出小按钮，点击即登出，不经过下拉菜单。
func TestAccountSignOutButton(t *testing.T) {
	a := newTestApp()
	a.account = &music.Account{ID: "1", Name: "小明"}
	tt := newTester(t, a.view, 1000, 700)
	settled(tt)
	out, ok := tt.AccessByRole(ui.RoleButton, T("Sign Out"))
	if !ok || out.Bounds.W <= 0 {
		t.Fatalf("sign out button missing: %+v ok=%t", out, ok)
	}
	if err := tt.Focus(T("Sign Out")); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	if a.account != nil {
		t.Fatal("account still signed in")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, T("Sign Out")); ok {
		t.Fatal("sign out button lingered after signing out")
	}
	if !tt.HasText(Tf("Sign in to %s", "fake")) {
		t.Fatal("signed-out row did not offer sign in again")
	}
}

// 设置 MM_FRAMES 后，保存明暗主题下账号行与登出按钮的截图。
func TestAccountRowFrames(t *testing.T) {
	dir := os.Getenv("MM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.account = &music.Account{ID: "1", Name: "小明"}
		tt := newTester(t, a.view, 1000, 600)
		tt.SetDark(dark)
		settled(tt)
		img := tt.Image()
		s := float32(img.Bounds().Dx()) / 1000
		crop := image.Rect(0, int(400*s), int((sidebarWidth+20)*s), img.Bounds().Dy())
		out := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		draw.Draw(out, out.Bounds(), img, crop.Min, draw.Src)
		name := "account-light.png"
		if dark {
			name = "account-dark.png"
		}
		saveFrame(t, dir, name, out)
	}
}
