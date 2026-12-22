package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/speech"
)

func TestAuditWallRebuildsTilesWhenQueueReplaced(t *testing.T) {
	a, tt := wallApp(t, 12, 0)
	next := make([]music.Track, 12)
	for i := range next {
		next[i] = song(fmt.Sprintf("new-%02d", i), fmt.Sprintf("新歌%02d", i))
		next[i].Source = "fake"
		next[i].Album.ImageURL = "cover:new"
	}
	a.pl.Cue(next)
	a.playChanged()
	a.modelChanged()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("新歌00"); !ok {
		t.Fatalf("wall did not rebuild new tracks: %q", tt.Texts())
	}
	if _, ok := tt.Find("歌000"); ok {
		t.Fatalf("wall kept old track tile: %q", tt.Texts())
	}
}

func TestAuditCoverRebuildsAcrossSourcesWithSameID(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{
		{ID: "7", Source: "a", Name: "A", Album: music.Album{ImageURL: "cover:a"}},
		{ID: "7", Source: "b", Name: "B", Album: music.Album{ImageURL: "cover:b"}},
	})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	giveCover(a, "cover:a", coverImage(style.RGB(200, 30, 30), style.RGB(180, 20, 20)))
	giveCover(a, "cover:b", coverImage(style.RGB(30, 40, 220), style.RGB(20, 30, 200)))
	tt := newTester(t, a.view, 860, 560)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	rect, ok := tt.Find("Album Cover")
	if !ok {
		t.Fatal("cover missing")
	}
	before := tt.Image()
	a.pl.Next()
	a.playChanged()
	a.modelChanged()
	settled(tt)
	after := tt.Image()
	if changedPixels(before, after, rect) < 100 {
		t.Fatal("cover did not change for same ID on another source")
	}
}

func TestAuditCaptionsFollowCurrentLine(t *testing.T) {
	a := captionsTestApp(t, true)
	segs := make([]speech.Segment, 24)
	for i := range segs {
		segs[i] = speech.Segment{Start: time.Duration(i) * 10 * time.Second, End: time.Duration(i)*10*time.Second + 9*time.Second, Text: "line-" + strings.Repeat("x", i+1)}
	}
	a.captions.program = testEpisode
	a.captions.tr = &transcript{Model: speech.ModelName, Segments: segs, Spans: []span{{0, 240 * sec}}}
	a.captions.lines = speech.Lines(segs)
	a.pl.Hold(155 * time.Second)
	a.nowPlaying = true
	tt := newTester(t, a.view, 1200, 800)
	settled(tt)
	for range 10 {
		tt.Advance(10 * time.Millisecond)
		tt.Frame()
	}
	if a.lyricAt != 15 {
		t.Fatalf("captions did not follow current line: at=%d scroll=%.1f", a.lyricAt, a.lyricScroll.Y())
	}
	if a.lyricScroll.Y() <= 0 {
		t.Fatalf("captions scroll did not move: %.1f", a.lyricScroll.Y())
	}
}

func TestAuditLanguageRebuildsPersistentLabels(t *testing.T) {
	old := i18n.Language()
	defer i18n.SetLanguage(old)
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "Song", "Artist")})
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	onMainThread(func() { a.setLanguage(i18n.Chinese) })
	settled(tt)
	if _, ok := tt.AccessByRole(ui.RoleButton, T("Play/Pause")); !ok {
		t.Fatalf("player bar did not rebuild for language: %q", tt.Texts())
	}
	if _, ok := tt.Find(Tf("Sign in to %s", "fake")); !ok {
		t.Fatalf("account row did not rebuild for language: %q", tt.Texts())
	}
}

func TestAuditInactiveWindowStopsPlayingFramesAndTimers(t *testing.T) {
	for _, ps := range playerStyles[1:] {
		a := newTestApp()
		a.settings.PlayerStyle = ps.id
		a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
		a.pl.Hold(12 * time.Second)
		a.nowPlaying = true
		tt := newTester(t, a.view, 1200, 800)
		settled(tt)
		tt.SetWindowActive(false)
		tt.Frame()
		tt.Advance(3 * time.Second)
		tt.Frame()
		if tt.FrameRequested() {
			t.Fatalf("%s inactive: asks for frames", ps.id)
		}
	}
}

func TestAuditAccountSwitchClearsPrivateListsAndIgnoresStaleLoads(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	lib := a.library
	lib.account = &music.Account{ID: "old", Name: "Old"}
	a.account = lib.account
	a.mine = []music.Playlist{{ID: "old-pl", Name: "Old Playlist"}}
	a.saved = []music.Playlist{{ID: "old-saved", Name: "Old Saved"}}
	a.recent = []music.Track{song("r", "Old Recent", "A")}
	release := make(chan struct{})
	asked := make(chan struct{}, 1)
	fake(a).liked = func(offset int) (*music.Page, error) {
		asked <- struct{}{}
		<-release
		return &music.Page{Tracks: []music.Track{song("old-liked", "Old Liked", "A")}}, nil
	}
	a.loadLikedPage(lib)
	<-asked
	a.signOut(lib)
	if len(a.mine) != 0 || len(a.saved) != 0 || len(a.recent) != 0 {
		t.Fatalf("account private cache survived sign out: mine=%v saved=%v recent=%v", a.mine, a.saved, a.recent)
	}
	close(release)
	for range 4 {
		select {
		case fn := <-ch:
			fn()
		default:
		}
	}
	if len(lib.likedList) != 0 {
		t.Fatalf("stale liked response wrote after sign out: %v", lib.likedList)
	}
}

func TestAuditReopenedSignInDoesNotOverrideNewAccount(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	lib := a.library
	calls := 0
	firstStarted := make(chan struct{}, 1)
	release := make(chan struct{})
	fake(a).signIn = func() (*music.Account, error) {
		calls++
		if calls == 1 {
			firstStarted <- struct{}{}
			<-release
			return &music.Account{ID: "A", Name: "Old"}, nil
		}
		return &music.Account{ID: "B", Name: "New"}, nil
	}
	a.promptSignIn(lib)
	a.startSignIn()
	<-firstStarted
	a.promptSignIn(lib)
	a.startSignIn()
	until(t, ch, func() bool { return lib.account != nil && lib.account.ID == "B" })
	close(release)
	for range 4 {
		select {
		case fn := <-ch:
			fn()
		default:
		}
	}
	if lib.account == nil || lib.account.ID != "B" {
		t.Fatalf("stale sign in overwrote newer account: %+v", lib.account)
	}
}

func TestAuditAccountRowFollowsSourceSwitch(t *testing.T) {
	a := newTestApp()
	other := addFake(a, newFakeSource("other"))
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	a.switchSource(other.id)
	settled(tt)
	if _, ok := tt.Find(Tf("Sign in to %s", "other")); !ok {
		t.Fatalf("account row kept old source: %q", tt.Texts())
	}
	if err := tt.Click(Tf("Sign in to %s", "other")); err != nil {
		t.Fatal(err)
	}
	if a.signIn.lib != other {
		t.Fatalf("account row opened sign-in for %v", a.signIn.lib)
	}
}

func TestAuditSaveSettingsFailureIsReported(t *testing.T) {
	a := newTestApp()
	a.settings.path = t.TempDir() + "/settings.json"
	old := renameSettings
	renameSettings = func(string, string) error { return fmt.Errorf("disk full") }
	t.Cleanup(func() { renameSettings = old })
	a.choosePane(paneStage)
	if a.settingsSaveErr == "" || !a.toastErr || !strings.Contains(a.toast, "Couldn't save settings") {
		t.Fatalf("save failure not reported: err=%q toast=%q toastErr=%v", a.settingsSaveErr, a.toast, a.toastErr)
	}
}

func TestAuditFontRowScalesWithText(t *testing.T) {
	a := newTestApp()
	a.settings.path = t.TempDir() + "/settings.json"
	a.settings.InterfaceFont = "0xProto Nerd Font"
	a.settingsQuery = "Interface Font"
	tt := newTester(t, a.settingsView, 780, 640)
	tt.SetPreferences(ui.Preferences{TextScale: 2})
	settled(tt)
	field, ok := tt.AccessByRole(ui.RoleComboBox, T("Interface Font"))
	if !ok {
		t.Fatalf("font field missing: %q", tt.Texts())
	}
	if field.Bounds.H < 48 {
		t.Fatalf("font input stayed fixed height at 200%%: %+v", field.Bounds)
	}
	apply, ok := tt.AccessByRole(ui.RoleButton, T("Apply")+" "+T("Interface Font"))
	if !ok || apply.Bounds.W <= 0 || apply.Bounds.Y+apply.Bounds.H > 640 {
		t.Fatalf("apply button off layout: %+v ok=%v", apply.Bounds, ok)
	}
}

func TestAuditSavedAlbumsDeduplicatesAndKeepsOffset(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	fake(a).savedAlbums = func(offset int) (*music.AlbumList, error) {
		switch offset {
		case 0:
			return &music.AlbumList{Albums: []music.Album{{ID: "a"}, {ID: "b"}, {ID: "c"}}, More: true}, nil
		case 3:
			return &music.AlbumList{Albums: []music.Album{{ID: "c"}, {ID: "d"}, {ID: "e"}}, More: false}, nil
		default:
			t.Fatalf("unexpected offset %d", offset)
			return nil, nil
		}
	}
	a.route = route{page: pageSavedAlbums, src: "fake"}
	a.loadSavedAlbums(a.library)
	runPost(t, ch)
	if a.library.savedAlbumsOffset != 3 || len(a.library.savedAlbums) != 3 {
		t.Fatalf("first page: len=%d offset=%d", len(a.library.savedAlbums), a.library.savedAlbumsOffset)
	}
	a.loadSavedAlbums(a.library)
	runPost(t, ch)
	got := make([]string, len(a.library.savedAlbums))
	for i, al := range a.library.savedAlbums {
		got[i] = al.ID
	}
	if strings.Join(got, ",") != "a,b,c,d,e" || a.library.savedAlbumsOffset != 6 || a.library.savedAlbumsPaged.more {
		t.Fatalf("second page: %v offset=%d more=%v", got, a.library.savedAlbumsOffset, a.library.savedAlbumsPaged.more)
	}
}

func TestAuditDialogScrollKeysDoNotStealFocusedInput(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	value := ui.NewSignal("")
	open := ui.NewSignal(true)
	tt := newTester(t, func() {
		th := ui.LightTheme()
		applyTheme(th, a.pal)
		c := ui.Current()
		ui.Themed(th).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.DialogBase(open, func(backdrop, panel ui.Element) {
				panel.Key("probe").Label("Probe Dialog")
				a.dialogShell(c, a.pal, panel, 360, "probe-input-body", func() {
					ui.TextInput(value).Key("probe-input").Label("Name")
					ui.Box().Style(style.Height(800))
				}, nil, func() {
					ui.ButtonBase().Key("ok").Label("OK").Style(style.Width(80), style.Height(40)).OnClick(func() {})
				})
			})
		})
	}, 480, 320)
	settled(tt)
	if err := tt.Focus("Name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("abc")
	tt.Key(0, ui.KeyHome)
	tt.Type("X")
	tt.Frame()
	if value.Peek() != "Xabc" {
		t.Fatalf("Home key was stolen from focused input: %q", value.Peek())
	}
	tt.Key(0, ui.KeyEnd)
	tt.Type("!")
	tt.Frame()
	if value.Peek() != "Xabc!" {
		t.Fatalf("End key was stolen from focused input: %q", value.Peek())
	}
}
