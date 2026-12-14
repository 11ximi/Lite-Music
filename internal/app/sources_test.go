package app

import (
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// addOther 添加名为 Other 的第二音源，便于区分页面和侧栏。
func addOther(a *app) (*fakeSource, *library) {
	other := newFakeSource("other")
	other.info.Name = "Other"
	return other, addFake(a, other)
}

// chooseSource 通过侧栏选择音源。
func chooseSource(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click("Music Source"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

// 至少两个音源时才显示切换器。
func TestSwitcherNeedsAnotherSource(t *testing.T) {
	a := newTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("Music Source"); ok {
		t.Error("a switcher with nothing to switch to")
	}
	addOther(a)
	tt.Frame()
	if _, ok := tt.Find("Music Source"); !ok {
		t.Error("no switcher with two sources")
	}
}

// 切换器支持键盘：Escape 关闭且保留原音源，向下再 Enter 切换到下一项。
func TestSwitchSourceWithKeys(t *testing.T) {
	a := newTestApp()
	_, lib := addOther(a)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("Music Source"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Other"); !ok {
		t.Fatal("the dropdown didn't open")
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, ok := tt.Find("Other"); ok || a.library == lib {
		t.Fatalf("Escape: open %v, active %q", ok, a.library.id)
	}

	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.library != lib || a.settings.Source != "other" {
		t.Fatalf("active %q, remembered %q", a.library.id, a.settings.Source)
	}
	if _, ok := tt.Find("fake"); ok {
		t.Error("the dropdown stayed open")
	}
}

// 切换音源后显示并首次加载其首页和歌单，记住选择；返回时恢复原音源页面并激活它。
func TestSwitchSource(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	without(a, "isLiked")
	other, lib := addOther(a)
	lib.started = false
	other.playlists = func() ([]music.Playlist, error) {
		return []music.Playlist{{ID: "1", Name: "Other's list", Mine: true}}, nil
	}
	other.home = func() (*music.Browse, error) {
		return &music.Browse{Sections: []music.Section{{Title: "Other's shelf", Albums: []music.Album{{ID: "8", Name: "Other's album"}}}}}, nil
	}
	a.mine = []music.Playlist{{ID: "10", Name: "My list", Mine: true}}
	a.playlists["10"] = &music.Playlist{ID: "10", Name: "My list", Mine: true}
	list := route{page: pagePlaylist, src: "fake", id: "10"}
	a.open(list)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	chooseSource(t, tt, "Other")
	if a.library != lib || a.route != (route{page: pageHome, src: "other"}) || a.settings.Source != "other" {
		t.Fatalf("active %q on %+v, remembered %q", a.library.id, a.route, a.settings.Source)
	}
	until(t, ch, func() bool { return len(lib.mine) > 0 && lib.home != nil })
	tt.Frame()
	if _, ok := tt.Find("Other's list"); !ok {
		t.Errorf("no playlist of its in the sidebar: %q", tt.Texts())
	}
	if _, ok := tt.Find("My list"); ok {
		t.Error("the other source's playlist stayed in the sidebar")
	}
	if _, ok := tt.Find("Other's album"); !ok {
		t.Errorf("no Home of its: %q", tt.Texts())
	}

	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.library != a.libs[0] || a.route != list || a.settings.Source != "fake" {
		t.Fatalf("back: active %q on %+v, remembered %q", a.library.id, a.route, a.settings.Source)
	}
	if _, ok := tt.Find("My list"); !ok {
		t.Error("its playlist didn't come back to the sidebar")
	}
}

// 跳转当前音源不做操作，已移除音源的页面回退到当前音源首页。
func TestSwitchToNoOtherSource(t *testing.T) {
	a := newTestApp()
	a.switchSource("fake")
	a.switchSource("gone")
	if len(a.history) != 0 || a.route.page != pageHome {
		t.Fatalf("on %+v, history %v", a.route, a.history)
	}
	a.show(route{page: pageArtist, src: "gone", id: "1"})
	if a.route != (route{page: pageHome, src: "fake"}) || a.library != a.libs[0] {
		t.Errorf("on %+v, active %q", a.route, a.library.id)
	}
}

// 切换后才返回的结果归入原音源，切回时复用而不重复请求。
func TestAnswerLandsInItsOwnLibrary(t *testing.T) {
	asked := make(chan string, 4)
	a := newTestApp()
	ch := posts(a)
	without(a, "isLiked")
	first := a.library
	fake(a).playlist = func(id string) (*music.Playlist, error) {
		asked <- id
		return &music.Playlist{ID: id, Name: "Late list", Tracks: []music.Track{song("1", "Late song")}}, nil
	}
	_, lib := addOther(a)
	a.open(route{page: pagePlaylist, id: "7"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	wait(t, asked, "the playlist")

	chooseSource(t, tt, "Other")
	runPost(t, ch)
	tt.Frame()
	if first.playlists["7"] == nil || lib.playlists["7"] != nil {
		t.Fatalf("landed in the first %v, in the other %v", first.playlists["7"] != nil, lib.playlists["7"] != nil)
	}
	if a.library != lib {
		t.Errorf("the answer switched the source to %q", a.library.id)
	}
	if _, ok := tt.Find("Late song"); ok {
		t.Error("the answer showed on the other source's page")
	}

	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if _, ok := tt.Find("Late song"); !ok || len(asked) > 0 {
		t.Errorf("shows %q, asked %d more", tt.Texts(), len(asked))
	}
}

// 播放非当前音源的歌曲时，喜欢操作和状态均使用歌曲自己的音源。
func TestHeartOfASongOfAnotherSource(t *testing.T) {
	liked := make(chan string, 1)
	a := newTestApp()
	other, lib := addOther(a)
	lib.account = &music.Account{ID: "1"}
	other.like = func(id string, on bool) error { liked <- id; return nil }
	fake(a).like = func(string, bool) error { t.Error("liked with the active source"); return nil }
	tr := song("7", "宝船")
	tr.Source = "other"
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click("Like"); err != nil {
		t.Fatal(err)
	}
	if id := wait(t, liked, "the like"); id != "7" || !lib.liked["7"] || a.libs[0].liked["7"] {
		t.Errorf("liked %s; in its library %v, in the active one %v", id, lib.liked["7"], a.libs[0].liked["7"])
	}
}

// 移除某项能力后隐藏对应功能，恢复后重新显示。
func TestHiddenWithoutCapability(t *testing.T) {
	// 使用歌曲自己的心形按钮，以覆盖没有其他按钮的页面。
	playing := func(a *app) {
		a.pl.Cue([]music.Track{song("7", "宝船")})
		a.pl.SetLyrics(nil)
	}
	page := func(r route) func(a *app) { return func(a *app) { a.route = r } }
	loaded := func(a *app) {
		a.account = &music.Account{ID: "1", Name: "小明"}
		a.artists["12"] = &artistData{page: &music.ArtistPage{Artist: music.Artist{ID: "12", Name: "乙"}, Tracks: []music.Track{song("1", "一")}}}
		a.albums["8"] = &albumData{album: &music.AlbumPage{Album: music.Album{ID: "8", Name: "迷跡波"}}}
		a.playlists["30"] = &music.Playlist{ID: "30", Name: "华语经典"}
		a.shows["5"] = &showData{show: &music.Show{ID: "5", Name: "夜航"}, page: paged{loaded: true}}
	}
	for _, c := range []struct {
		name, capability, label string
		set                     func(a *app)
	}{
		{"liked songs", "liked", "Liked Songs", nil},
		{"radio", "stations", "Radio", nil},
		{"podcasts", "shows", "Podcasts", nil},
		{"saved albums", "savedAlbums", "Saved Albums", nil},
		{"search", "search", "Search", nil},
		{"new playlist", "createPlaylist", "New Playlist", nil},
		{"heart", "like", "Like", playing},
		{"follow", "followArtist", "Follow", page(route{page: pageArtist, src: "fake", id: "12"})},
		{"save album", "saveAlbum", "Save", page(route{page: pageAlbum, src: "fake", id: "8"})},
		{"subscribe", "subscribeShow", "Subscribe", page(route{page: pageShow, src: "fake", id: "5"})},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := newTestApp()
			loaded(a)
			if c.set != nil {
				c.set(a)
			}
			tt := ui.NewTester(a.view, 1200, 800)
			settled(tt)
			if _, ok := tt.Find(c.label); !ok {
				t.Fatalf("no %q while it can: %q", c.label, tt.Texts())
			}
			without(a, c.capability)
			settled(tt)
			if _, ok := tt.Find(c.label); ok {
				t.Errorf("%q shows without %s", c.label, c.capability)
			}
		})
	}
}

// 无评论能力的音源不显示评论标签，当前在评论页时回退队列。
func TestCommentsGoWithoutCapability(t *testing.T) {
	asked := make(chan string, 1)
	a := newTestApp()
	fake(a).comments = func(track string, _ int) (*music.CommentPage, error) {
		asked <- track
		return &music.CommentPage{}, nil
	}
	without(a, "comments")
	a.pl.Cue([]music.Track{song("7", "宝船")})
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneComments
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if _, ok := tt.Find("Comments"); ok {
		t.Error("a Comments tab without comments")
	}
	if a.npPane != paneQueue {
		t.Errorf("on pane %d", a.npPane)
	}
	if len(asked) > 0 {
		t.Error("asked a source without comments for them")
	}
}

// 歌单菜单仅提供音源支持的重命名和删除，两者都不支持则不显示菜单。
func TestPlaylistMenuGoesWithoutCapability(t *testing.T) {
	menu := func(t *testing.T, a *app, tt *ui.Tester) []string {
		t.Helper()
		tt.Frame()
		if err := tt.RightClick("睡前"); err != nil {
			t.Fatal(err)
		}
		items := tt.Menu()
		tt.CloseMenu()
		return items
	}
	a := editTestApp()
	a.route, a.homeLoading = route{page: pageHome, src: "fake"}, true
	tt := ui.NewTester(a.view, 1200, 800)
	if items := menu(t, a, tt); len(items) < 2 {
		t.Fatalf("the menu is %q", items)
	}
	without(a, "renamePlaylist")
	if err := tt.RightClick("睡前"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Rename…"); err == nil {
		t.Error("offered to rename without being able to")
	}
	if err := tt.ChooseMenuItem("Delete Playlist…"); err != nil {
		t.Errorf("no deleting without renaming: %v", err)
	}
	a.deleting.open = false
	without(a, "deletePlaylist")
	if items := menu(t, a, tt); items != nil {
		t.Errorf("a menu of %q with nothing to do", items)
	}

	a.route = route{page: pagePlaylist, src: "fake", id: "10"}
	tt.Frame()
	if _, ok := tt.Find("More"); ok {
		t.Error("the playlist's page has a menu with nothing in it")
	}
}

// 歌曲菜单隐藏音源不支持的歌单操作。
func TestSongMenuGoesWithoutCapability(t *testing.T) {
	a := editTestApp()
	a.playlists["10"].Tracks = append(a.playlists["10"].Tracks, song("3", "三"))
	without(a, "addToPlaylist", "removeFromPlaylist", "movePlaylistTrack")
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	for _, item := range []string{"Add to Playlist", "Remove from Playlist", "Move Up", "Move Down"} {
		for _, label := range tt.Menu() {
			if label == item {
				t.Errorf("offered %q without being able to", item)
			}
		}
	}
	tt.CloseMenu()
}

// 加载页面失败时显示错误和重试入口，重试成功后显示页面。
func TestPageErrorRetries(t *testing.T) {
	offline := errors.New("offline")
	for _, c := range []struct {
		name string
		r    route
		set  func(f *fakeSource, fails func() error)
	}{
		{"playlist", route{page: pagePlaylist, id: "7"}, func(f *fakeSource, fails func() error) {
			f.playlist = func(id string) (*music.Playlist, error) {
				if err := fails(); err != nil {
					return nil, err
				}
				return &music.Playlist{ID: id, Name: "Answered"}, nil
			}
		}},
		{"artist", route{page: pageArtist, id: "7"}, func(f *fakeSource, fails func() error) {
			f.artist = func(id string) (*music.ArtistPage, error) {
				if err := fails(); err != nil {
					return nil, err
				}
				return &music.ArtistPage{Artist: music.Artist{ID: id, Name: "Answered"}}, nil
			}
		}},
		{"album", route{page: pageAlbum, id: "7"}, func(f *fakeSource, fails func() error) {
			f.album = func(id string) (*music.AlbumPage, error) {
				if err := fails(); err != nil {
					return nil, err
				}
				return &music.AlbumPage{Album: music.Album{ID: id, Name: "Answered"}}, nil
			}
		}},
		{"show", route{page: pageShow, id: "7"}, func(f *fakeSource, fails func() error) {
			f.show = func(id string, _ int) (*music.ShowPage, error) {
				if err := fails(); err != nil {
					return nil, err
				}
				return &music.ShowPage{Show: music.Show{ID: id, Name: "Answered"}}, nil
			}
		}},
		{"browse", route{page: pageBrowse, id: "7"}, func(f *fakeSource, fails func() error) {
			f.browse = func(string) (*music.Browse, error) {
				if err := fails(); err != nil {
					return nil, err
				}
				return &music.Browse{Title: "Answered"}, nil
			}
		}},
		{"liked", route{page: pageLiked}, func(f *fakeSource, fails func() error) {
			f.liked = func(int) (*music.Page, error) {
				if err := fails(); err != nil {
					return nil, err
				}
				return &music.Page{Tracks: []music.Track{song("1", "Answered")}}, nil
			}
		}},
		{"stations", route{page: pageStations}, func(f *fakeSource, fails func() error) {
			f.stations = func() ([]music.Station, error) {
				if err := fails(); err != nil {
					return nil, err
				}
				return []music.Station{{ID: "1", Name: "Answered"}}, nil
			}
		}},
		{"podcasts", route{page: pageShows}, func(f *fakeSource, fails func() error) {
			f.shows = func() ([]music.Show, error) {
				if err := fails(); err != nil {
					return nil, err
				}
				return []music.Show{{ID: "1", Name: "Answered"}}, nil
			}
		}},
		{"saved albums", route{page: pageSavedAlbums}, func(f *fakeSource, fails func() error) {
			f.savedAlbums = func(int) (*music.AlbumList, error) {
				if err := fails(); err != nil {
					return nil, err
				}
				return &music.AlbumList{Albums: []music.Album{{ID: "1", Name: "Answered"}}}, nil
			}
		}},
		{"search", route{page: pageSearch, query: "q", kind: music.SearchTracks}, func(f *fakeSource, fails func() error) {
			f.search = func(string, music.SearchKind, int) (*music.SearchResult, error) {
				if err := fails(); err != nil {
					return nil, err
				}
				return &music.SearchResult{Tracks: []music.Track{song("1", "Answered")}}, nil
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := newTestApp()
			ch := posts(a)
			without(a, "isLiked")
			var tries atomic.Int32
			c.set(fake(a), func() error {
				if tries.Add(1) == 1 {
					return offline
				}
				return nil
			})
			a.open(c.r)
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Frame()
			runPost(t, ch)
			tt.Frame()
			tt.Frame()
			if !tt.HasText("offline") {
				t.Errorf("doesn't say what's wrong: %q", tt.Texts())
			}
			if err := tt.Click("Retry"); err != nil {
				t.Fatalf("%v: %q", err, tt.Texts())
			}
			runPost(t, ch)
			tt.Frame()
			tt.Frame()
			if tries.Load() != 2 {
				t.Errorf("asked %d times", tries.Load())
			}
			if _, ok := tt.Find("Retry"); ok || !tt.HasText("Answered") {
				t.Errorf("once it answered, shows %q", tt.Texts())
			}
		})
	}
}

// 首页加载失败时显示错误和重试入口。
func TestHomeErrorRetries(t *testing.T) {
	var tries atomic.Int32
	a := newTestApp()
	ch := posts(a)
	without(a, "recent")
	fake(a).home = func() (*music.Browse, error) {
		if tries.Add(1) == 1 {
			return nil, errors.New("offline")
		}
		return &music.Browse{Sections: []music.Section{{Title: "Shelf", Albums: []music.Album{{ID: "1", Name: "Answered"}}}}}, nil
	}
	a.loadHome(a.library)
	runPost(t, ch)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("offline") {
		t.Errorf("doesn't say what's wrong: %q", tt.Texts())
	}
	if err := tt.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	runPost(t, ch)
	tt.Frame()
	if _, ok := tt.Find("Answered"); !ok {
		t.Errorf("once it answered, shows %q", tt.Texts())
	}
}

// ErrSignIn 只自动打开一次登录框，关闭后页面保留手动登录入口。
func TestErrSignInAsksOnce(t *testing.T) {
	var tries atomic.Int32
	a := newTestApp()
	ch := posts(a)
	fake(a).playlist = func(string) (*music.Playlist, error) { tries.Add(1); return nil, music.ErrSignIn }
	a.open(route{page: pagePlaylist, id: "7"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	runPost(t, ch)
	if !a.signIn.open || a.signIn.lib != a.library || !a.needsSignIn {
		t.Fatalf("dialog %+v, needs signing in %v", a.signIn, a.needsSignIn)
	}
	settled(tt)
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.signIn.open {
		t.Fatal("Cancel left the dialog open")
	}

	if err := tt.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	runPost(t, ch)
	settled(tt)
	if a.signIn.open || tries.Load() != 2 {
		t.Fatalf("asked again: dialog open %v, tried %d times", a.signIn.open, tries.Load())
	}

	if err := tt.Click("Sign In"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	if !a.signIn.open {
		t.Error("the page's Sign In opened no dialog")
	}
}

// 音源返回 ErrSetup 时保留恢复操作，确保能打开音源设置。
func TestErrSetupOffersSourceSettings(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	fake(a).playlist = func(string) (*music.Playlist, error) { return nil, music.ErrSetup }
	a.library.askedSetup = true
	a.open(route{page: pagePlaylist, id: "7"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	runPost(t, ch)
	tt.Frame()
	if !a.needsSetup {
		t.Fatal("source setup failure was lost")
	}
	// 测试环境不创建真实窗口，先标记目标页，验证按钮选择音源设置。
	a.settingsPage = "general"
	if err := tt.Click("Music Sources"); err != nil {
		t.Fatal(err)
	}
	if a.settingsPage != "sources" {
		t.Fatal("setup action did not select source settings")
	}
}

// 音源返回的设置错误说明会显示在内容页和设置页，不能丢失。
func TestErrSetupSaysWhy(t *testing.T) {
	const why = "Install ffmpeg to play this"
	a := newTestApp()
	ch := posts(a)
	fake(a).playlist = func(string) (*music.Playlist, error) {
		return nil, fmt.Errorf("loading: %w", music.Fail(music.ErrSetup, why))
	}
	a.library.askedSetup = true // 打开窗口需要真实应用
	a.open(route{page: pagePlaylist, id: "7"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	runPost(t, ch)
	tt.Frame()
	if _, ok := tt.Find(why); !ok {
		t.Errorf("the page doesn't say why: %q", tt.Texts())
	}

	settings := sourcesView(a, 800)
	settings.Frame()
	if _, ok := settings.Find(why); !ok {
		t.Errorf("the settings don't say why: %q", settings.Texts())
	}
}

// 点击账号行登录入口打开对话框，登录成功显示账号，退出后恢复。
func TestSignInAndOut(t *testing.T) {
	asked := make(chan struct{}, 1)
	signedOut := make(chan struct{}, 1)
	a := newTestApp()
	ch := posts(a)
	f := fake(a)
	f.signIn = func() (*music.Account, error) {
		asked <- struct{}{}
		return &music.Account{ID: "1", Name: "小明"}, nil
	}
	f.signOut = func() error { signedOut <- struct{}{}; return nil }
	a.homeLoading = true // 确保显示的是该对话框的登录按钮
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Sign in to fake"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if !a.signIn.open {
		t.Fatal("no dialog")
	}
	if err := tt.Click("Sign In"); err != nil {
		t.Fatal(err)
	}
	wait(t, asked, "signing in")
	until(t, ch, func() bool { return a.account != nil })
	if a.signIn.open || a.signIn.waiting {
		t.Errorf("the dialog stayed: %+v", a.signIn)
	}
	settled(tt)
	if _, ok := tt.Find("小明"); !ok {
		t.Fatalf("no account in %q", tt.Texts())
	}
	if _, ok := tt.Find("Sign in to fake"); ok {
		t.Error("still offers to sign in")
	}

	if err := tt.Click("小明"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Sign Out"); err != nil {
		t.Fatal(err)
	}
	wait(t, signedOut, "signing out")
	settled(tt)
	if a.account != nil {
		t.Error("still signed in")
	}
	if _, ok := tt.Find("Sign in to fake"); !ok {
		t.Errorf("doesn't offer to sign in again: %q", tt.Texts())
	}
}

// 音源设置页先读取未使用音源的账号，避免向已经登录的账号重复提供登录操作。
func TestSourcesAskAnUnusedSourceItsAccount(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	other := newFakeSource("other")
	other.account = func() (*music.Account, error) { return &music.Account{ID: "1", Name: "小明"}, nil }
	lib := addFake(a, other)
	lib.started, lib.accountAsked = false, false
	settings := sourcesView(a, 1000)
	settings.Frame()
	until(t, ch, func() bool { return lib.account != nil })
	settled(settings)
	if _, ok := settings.Find("Sign Out"); !ok {
		t.Errorf("doesn't offer to sign out: %q", settings.Texts())
	}
}

// 登录失败在对话框显示原因并允许重试。
func TestSignInFails(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	fake(a).signIn = func() (*music.Account, error) { return nil, errors.New("the code expired") }
	a.promptSignIn(a.library)
	a.startSignIn()
	if !a.signIn.waiting {
		t.Fatal("not waiting")
	}
	runPost(t, ch)
	if !a.signIn.open || a.signIn.waiting || a.signIn.err != "the code expired" || a.account != nil {
		t.Errorf("the dialog is %+v, account %+v", a.signIn, a.account)
	}
}

// 立即重试失败时保持对话框布局；此前等待提示与错误高度不同，导致布局弹跳；较慢请求仍显示等待状态。
func TestSignInFailingAtOnceStaysPut(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	msg := "Paste your session's cookie in Settings > Music Sources > Example, which says how to find it"
	slow := make(chan struct{})
	var hold chan struct{}
	fake(a).signIn = func() (*music.Account, error) {
		if hold != nil {
			<-hold
		}
		return nil, errors.New(msg)
	}
	tt := ui.NewTester(func() { a.signInDialog(a.pal) }, 800, 600)
	a.promptSignIn(a.library)
	settled(tt)
	if err := tt.Click(T("Sign In")); err != nil {
		t.Fatal(err)
	}
	runPost(t, ch)
	settled(tt)
	before, ok := tt.Find(msg)
	if !ok {
		t.Fatalf("doesn't say why: %q", tt.Texts())
	}

	if err := tt.Click(T("Sign In")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	runPost(t, ch)
	for range 30 {
		if r, ok := tt.Find(msg); !ok || r != before {
			t.Fatalf("the error went from %v to %v (shown %v)", before, r, ok)
		}
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}

	hold = slow
	if err := tt.Click(T("Sign In")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(signInSettle)
	tt.Frame()
	if _, ok := tt.Find(T("Waiting for you to finish signing in…")); !ok {
		t.Errorf("doesn't say it's waiting: %q", tt.Texts())
	}
	close(slow)
	runPost(t, ch)
}

// 关闭对话框后登录成功仍生效，并刷新用户内容。
func TestSignInEndsAfterDialog(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	f := fake(a)
	f.signIn = func() (*music.Account, error) { return &music.Account{ID: "1", Name: "小明"}, nil }
	f.playlists = func() ([]music.Playlist, error) { return []music.Playlist{{ID: "10", Name: "通勤", Mine: true}}, nil }
	a.promptSignIn(a.library)
	a.startSignIn()
	a.signIn.open = false
	until(t, ch, func() bool { return a.account != nil && len(a.mine) > 0 })
	if a.signIn.open {
		t.Error("the dialog came back")
	}
}

// 音源启动时查询账号，已登录则无需对话框，未登录也不强制提示。
func TestAccountAskedOnStart(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	fake(a).account = func() (*music.Account, error) { return &music.Account{ID: "1", Name: "小明"}, nil }
	a.library.started = false
	a.startLibrary(a.library)
	until(t, ch, func() bool { return a.account != nil })
	if a.signIn.open {
		t.Error("asked the listener to sign in")
	}
}

// 音源在第一帧就显示自己的内容，不必等异步能力查询返回。
func TestSourceShowsAsItselfAtOnce(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	f := newFakeSource("source")
	f.info.Navigation = []music.NavItem{{Title: "Daily", Page: "daily"}}
	answer := make(chan struct{})
	f.account = func() (*music.Account, error) {
		<-answer
		return &music.Account{ID: "1", Name: "小明"}, nil
	}
	lib := newLibrary(f)
	a.libs, a.allLibs, a.library = []*library{lib}, []*library{lib}, lib
	a.route = route{page: pageHome, src: lib.id}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	check := func() {
		t.Helper()
		if _, ok := tt.Find("Daily"); !ok {
			t.Error("its own page isn't in the sidebar")
		}
		if tt.HasText("Sign in to source") || tt.HasText("Settings") {
			t.Error("the account's row says what isn't known yet")
		}
	}
	check()
	a.startLibrary(lib)
	tt.Frame()
	check()
	close(answer)
	until(t, ch, func() bool { return a.account != nil })
	tt.Frame()
	if !tt.HasText("小明") {
		t.Error("who's signed in doesn't show")
	}
}

// 首次账号结果不应重置启动时的内容；此前首页每次启动加载两次且推荐内容跳变。
func TestFirstAccountLoadsNothingAgain(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	f := fake(a)
	f.account = func() (*music.Account, error) { return &music.Account{ID: "1", Name: "小明"}, nil }
	asked, answer := make(chan struct{}, 4), make(chan struct{})
	f.home = func() (*music.Browse, error) {
		asked <- struct{}{}
		<-answer
		return &music.Browse{Sections: []music.Section{{Title: "Picks"}}}, nil
	}
	a.library.started, a.library.accountAsked = false, false
	a.startLibrary(a.library)
	wait(t, asked, "Home")
	until(t, ch, func() bool { return a.account != nil })
	close(answer)
	until(t, ch, func() bool { return a.home != nil })
	select {
	case <-asked:
		t.Error("Home was asked for again")
	case <-time.After(50 * time.Millisecond):
	}
}

// 启动时因未知账号而失败的请求，确认账号后应重试。
func TestFirstAccountLoadsAgainWhatFailed(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	f := fake(a)
	answer := make(chan struct{})
	f.account = func() (*music.Account, error) {
		<-answer
		return &music.Account{ID: "1", Name: "小明"}, nil
	}
	f.home = func() (*music.Browse, error) { return nil, errors.New("not yet") }
	a.library.started, a.library.accountAsked = false, false
	a.startLibrary(a.library)
	until(t, ch, func() bool { return a.homeErr != "" })
	f.home = func() (*music.Browse, error) {
		return &music.Browse{Sections: []music.Section{{Title: "Picks"}}}, nil
	}
	close(answer)
	until(t, ch, func() bool { return a.home != nil })
}

// 账号确认前的喜欢状态查询结果会被丢弃，确认后必须重查，避免永远显示未喜欢。
func TestLikeAskedBeforeAccountAskedAgain(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	f := fake(a)
	accountGo, likedGo := make(chan struct{}), make(chan struct{})
	f.account = func() (*music.Account, error) {
		<-accountGo
		return &music.Account{ID: "1", Name: "小明"}, nil
	}
	f.isLiked = func(ids []string) (map[string]bool, error) {
		<-likedGo
		return map[string]bool{"1": true}, nil
	}
	a.library.started, a.library.accountAsked = false, false
	a.startLibrary(a.library)
	tr := song("1", "Song")
	a.wantLike(&tr)
	a.askLikes()
	close(accountGo)
	until(t, ch, func() bool { return a.account != nil })
	close(likedGo)
	a.wantLike(&tr)
	a.askLikes()
	until(t, ch, func() bool { return a.isLiked(&tr) })
}

// 切换语言后下一帧使用所选语言，切回英语同样生效。
func TestSetLanguage(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a := newTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	onMainThread(func() { a.setLanguage(i18n.Chinese) })
	if i18n.Language() != i18n.Chinese || a.settings.Language != i18n.Chinese {
		t.Fatalf("language %q, kept %q", i18n.Language(), a.settings.Language)
	}
	tt.Frame()
	if _, ok := tt.Find(T("Liked Songs")); !ok {
		t.Errorf("no %q in %q", T("Liked Songs"), tt.Texts())
	}

	onMainThread(func() { a.setLanguage(i18n.English) })
	tt.Frame()
	if _, ok := tt.Find("Liked Songs"); !ok {
		t.Errorf("English didn't come back: %q", tt.Texts())
	}
}

// 登录期间显示音源二维码和提示，结束后移除。
func TestSignInShowsPrompt(t *testing.T) {
	release := make(chan struct{})
	a := newTestApp()
	ch := posts(a)
	src := &promptingSource{fakeSource: newFakeSource("qr")}
	src.signIn = func() (*music.Account, error) {
		src.show(music.SignInPrompt{QR: "https://example.com/code", Text: "Scan this code"})
		<-release
		return &music.Account{ID: "1", Name: "Me"}, nil
	}
	lib := addFake(a, src)
	a.homeLoading = true // 确保显示的是该对话框的登录按钮
	a.promptSignIn(lib)
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click("Sign In"); err != nil {
		t.Fatal(err)
	}
	runPost(t, ch)
	settled(tt)
	if a.signIn.qr == nil {
		t.Fatal("no QR code")
	}
	if _, ok := tt.Find("Scan this code"); !ok {
		t.Errorf("the prompt doesn't show: %q", tt.Texts())
	}
	close(release)
	until(t, ch, func() bool { return lib.account != nil })
	if a.signIn.open {
		t.Error("the dialog stayed")
	}
}

// promptingSource 提供登录期间的提示内容。
type promptingSource struct {
	*fakeSource
	show func(music.SignInPrompt)
}

func (s *promptingSource) OnSignInPrompt(show func(music.SignInPrompt)) { s.show = show }

// 登录其他音源成功后切换到该音源；若提前关闭对话框则只登录，不切换页面。
func TestSignInSwitchesToTheSource(t *testing.T) {
	signIn := func(closed bool) (*app, *library) {
		release := make(chan struct{})
		a := newTestApp()
		ch := posts(a)
		src := newFakeSource("other")
		src.signIn = func() (*music.Account, error) {
			<-release
			return &music.Account{ID: "1", Name: "Me"}, nil
		}
		lib := addFake(a, src)
		a.promptSignIn(lib)
		a.startSignIn()
		if closed {
			a.promptSignIn(a.libs[0]) // 此后的另一个对话框
		}
		close(release)
		until(t, ch, func() bool { return lib.account != nil })
		return a, lib
	}
	if a, lib := signIn(false); a.library != lib {
		t.Errorf("still on %s after signing in", a.library.id)
	}
	if a, lib := signIn(true); a.library == lib {
		t.Error("moved after the dialog had gone")
	}
}

// 恢复跟随系统后重新使用系统语言。
func TestFollowSystemLanguage(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	was := systemLanguages
	defer func() { systemLanguages = was }()
	systemLanguages = func() []string { return []string{"zh-Hans-CN"} }
	a := newTestApp()
	onMainThread(func() { a.setLanguage(i18n.English) })
	if i18n.Language() != i18n.English {
		t.Fatalf("speaks %q", i18n.Language())
	}
	onMainThread(func() { a.setLanguage(i18n.System) })
	if i18n.Language() != i18n.Chinese || a.settings.Language != i18n.System {
		t.Fatalf("speaks %q, kept %q", i18n.Language(), a.settings.Language)
	}
}

// 设置侧栏每次只打开所选页面。
func TestSettingsSidebarOpensPages(t *testing.T) {
	a := newTestApp()
	tt := ui.NewTester(a.settingsView, 780, 800)
	tt.Frame()
	if _, ok := tt.Find("Language"); !ok {
		t.Fatalf("General isn't the first page: %q", tt.Texts())
	}
	if err := tt.Click("Playback"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if _, ok := tt.Find("Quality"); !ok {
		t.Errorf("no Quality on Playback: %q", tt.Texts())
	}
	if _, ok := tt.Find("Language"); ok {
		t.Error("General's still showing")
	}
}

// 设置搜索跨页面过滤，无结果时提示，选择页面则退出搜索。
func TestSettingsSearch(t *testing.T) {
	a := newTestApp()
	tt := ui.NewTester(a.settingsView, 780, 800)
	tt.Frame()
	if err := tt.Click("Search Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Type("QUALITY")
	settled(tt)
	if _, ok := tt.Find("Quality"); !ok {
		t.Fatalf("didn't find it: %q", tt.Texts())
	}
	if _, ok := tt.Find("Language"); ok {
		t.Error("shows what it didn't look for")
	}
	if _, ok := tt.Find("Even Out Loudness"); ok {
		t.Error("shows a row of the same page it didn't look for")
	}

	a.settingsQuery = "zzzz"
	a.syncSignals()
	settled(tt)
	if _, ok := tt.Find("No settings found"); !ok {
		t.Errorf("says nothing of finding nothing: %q", tt.Texts())
	}

	// 按页面名称搜索会匹配整个页面。
	a.settingsQuery = "playback"
	a.syncSignals()
	settled(tt)
	if _, ok := tt.Find("Even Out Loudness"); !ok {
		t.Errorf("the page's rows aren't there: %q", tt.Texts())
	}

	if err := tt.Click("Cache"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.settingsQuery != "" || a.settingsPage != "cache" {
		t.Errorf("query %q on page %q", a.settingsQuery, a.settingsPage)
	}
}

// 搜索结果中的控件与原设置页行为一致。
func TestSettingsFoundControlWorks(t *testing.T) {
	a := newTestApp()
	a.settingsQuery = "loudness"
	tt := ui.NewTester(a.settingsView, 780, 800)
	settled(tt)
	was := a.settings.Normalize
	// 标题和开关的标签相同，应点击行末开关。
	top, ok1 := tt.Find("Even Out Loudness")
	bottom, ok2 := tt.Find("Adjust each song's volume by what its source measured of it, for them to sound as loud as each other")
	if !ok1 || !ok2 {
		t.Fatalf("not found: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: 780 - 28 - 16 - 12, Y: (top.Y + bottom.Y + bottom.H) / 2})
	tt.Frame()
	if a.settings.Normalize == was {
		t.Error("the switch did nothing")
	}
}

// 停用当前音源会切到其他音源并记住选择，最后一个启用的音源不能被停用。
func TestTurnSourceOff(t *testing.T) {
	a := newTestApp()
	_, other := addOther(a)
	first := a.libs[0]
	a.switchSource(other.id)
	settings := func() *ui.Tester {
		tt := sourcesView(a, 1400)
		tt.Frame()
		return tt
	}
	tt := settings()
	if err := tt.Click("Enable " + other.name()); err != nil {
		t.Fatal(err)
	}
	if a.library != first {
		t.Fatalf("still on %s", a.library.id)
	}
	if a.route != (route{page: pageHome, src: first.id}) {
		t.Errorf("went to %+v", a.route)
	}
	if a.sourceByID(other.id) != nil {
		t.Error("its songs can still play")
	}
	if !slices.Contains(a.settings.DisabledSources, other.id) {
		t.Error("not kept")
	}

	a.setSourceEnabled(first, false)
	if len(a.libs) != 1 || a.libs[0] != first {
		t.Fatalf("turned the last one off: %d left", len(a.libs))
	}

	a.setSourceEnabled(other, true)
	if a.sourceByID(other.id) == nil || slices.Contains(a.settings.DisabledSources, other.id) {
		t.Error("didn't come back on")
	}
}
