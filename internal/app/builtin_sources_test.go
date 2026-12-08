package app

import (
	"errors"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/kugou"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/netease"
	"github.com/YisuCoder/Lite-Music/internal/qqmusic"
)

// 内置网易云可通过音源菜单切换，设置中的启停会改变播放器可用音源并记住选择。
func TestBuiltInNetEaseSwitchAndDisable(t *testing.T) {
	a := newTestApp()
	src := netease.New(t.TempDir())
	defer src.Close()
	lib := addFake(a, src)
	main := ui.NewTester(a.view, 1200, 800)
	chooseSource(t, main, lib.name())
	if a.library != lib || a.settings.Source != netease.ID || a.sourceByID(netease.ID) != src {
		t.Fatal("switching did not select the native source")
	}
	a.settingsPage = "sources"
	settings := ui.NewTester(a.settingsView, 1000, 900)
	if err := settings.Click("Enable " + lib.name()); err != nil {
		t.Fatal(err)
	}
	settings.Frame()
	if a.sourceByID(netease.ID) != nil || a.library == lib || !slices.Contains(a.settings.DisabledSources, netease.ID) {
		t.Fatal("disabling the source did not detach it from playback or remember the choice")
	}
	if err := settings.Click("Enable " + lib.name()); err != nil {
		t.Fatal(err)
	}
	settings.Frame()
	if a.sourceByID(netease.ID) != src || slices.Contains(a.settings.DisabledSources, netease.ID) {
		t.Fatal("enabling the source did not restore the native implementation")
	}
}

// 设置页登录失败后可在原窗口重试、接收二维码并完成登录，修复此前登录框只在主窗口绘制的问题。
func TestSettingsSignInRetriesAndShowsQR(t *testing.T) {
	a := newTestApp()
	// 首个音源仅用于切换，登录按钮属于新增的扫码音源。
	delete(a.library.caps, "signIn")
	ch := posts(a)
	src := &promptingSource{fakeSource: newFakeSource("qr-source")}
	release := make(chan struct{})
	defer close(release)
	tries := 0
	src.signIn = func() (*music.Account, error) {
		tries++
		if tries == 1 {
			return nil, errors.New("QR request failed")
		}
		src.show(music.SignInPrompt{QR: "https://example.com/scan?k=test"})
		<-release
		return &music.Account{ID: "42", Name: "Listener"}, nil
	}
	lib := addFake(a, src)
	lib.accountAsked = true
	a.settingsPage = "sources"
	settings := ui.NewTester(a.settingsView, 1000, 900)
	if err := settings.Click(T("Sign In")); err != nil {
		t.Fatal(err)
	}
	settings.Frame()
	if !a.signIn.open || !a.signIn.inSettings || a.signIn.lib != lib {
		t.Fatalf("settings did not own the sign-in dialog: %+v", a.signIn)
	}
	if err := settings.Click(T("Sign In")); err != nil {
		t.Fatal(err)
	}
	runPost(t, ch)
	settings.Frame()
	if a.signIn.waiting || a.signIn.err == "" || lib.account != nil {
		t.Fatalf("failed login did not allow retry: %+v", a.signIn)
	}
	if err := settings.Click(T("Sign In")); err != nil {
		t.Fatal(err)
	}
	runPost(t, ch)
	settings.Frame()
	if !a.signIn.waiting || a.signIn.qr == nil || a.signIn.err != "" {
		t.Fatalf("retry did not receive a QR code: %+v", a.signIn)
	}
	// 用通道结束登录，避免依赖真实网络和系统时钟。
	release <- struct{}{}
	until(t, ch, func() bool { return lib.account != nil })
	settings.Frame()
	if a.signIn.open || lib.account.ID != "42" || a.library != lib {
		t.Fatal("completing settings sign-in did not install the account and select its source")
	}
}

// 切换语言会刷新内置音源的数据，修复原先只刷新 JavaScript 音源导致标题语言不变的问题。
func TestBuiltInSourceRefreshesOnLanguageChange(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a := newTestApp()
	src := newFakeSource(netease.ID)
	delete(src.caps, "playlists")
	src.home = func() (*music.Browse, error) {
		return &music.Browse{Title: i18n.T("Home"), Sections: []music.Section{{Title: "catalog"}}}, nil
	}
	lib := addFake(a, src)
	a.switchSource(lib.id)
	ch := posts(a)
	onMainThread(func() { a.setLanguage(i18n.Chinese) })
	runPost(t, ch)
	if lib.home == nil || lib.home.Title != i18n.T("Home") {
		t.Fatal("the built-in source did not reload its page in the selected language")
	}
	onMainThread(func() { a.setLanguage(i18n.English) })
	runPost(t, ch)
	if lib.home == nil || lib.home.Title != "Home" {
		t.Fatal("the built-in source kept its previously translated page")
	}
}

// 设置中的内置音源页面生成截图，供人工检查卡片与登录入口的布局。
func TestBuiltInSourcesFrame(t *testing.T) {
	dir := framesDir(t)
	a := localApp(t)
	sources := []music.Source{
		netease.New(t.TempDir()),
		qqmusic.New(t.TempDir()),
		kugou.New(t.TempDir()),
	}
	for _, src := range sources {
		defer src.(interface{ Close() error }).Close()
		addFake(a, src)
	}
	a.settingsPage = "sources"
	tt := ui.NewTester(a.settingsView, 780, 900)
	settled(tt)
	saveFrame(t, dir, "builtin-sources.png", tt.Image())
}
