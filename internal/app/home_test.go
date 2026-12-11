package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/local"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// localApp 仅使用内置本地音源，数据放入测试目录，初始没有音乐文件夹。
func localApp(t *testing.T) *app {
	t.Helper()
	a := newTestApp()
	a.local = local.New(t.TempDir())
	a.libs = nil
	a.library = addFake(a, a.local)
	a.route = route{page: pageHome, src: local.ID}
	return a
}

// 音源首页首个歌曲分区显示为推荐卡片，其余显示为内容架，点击卡片打开对应内容。
func TestHomeShowsTheSourcesSections(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	fake(a).home = func() (*music.Browse, error) {
		return &music.Browse{Sections: []music.Section{
			{Title: "For You", Tracks: []music.Track{song("1", "一")}},
			{Title: "New Albums", Albums: []music.Album{{ID: "8", Name: "迷跡波"}}},
			{Title: "Popular", Playlists: []music.Playlist{{ID: "42", Name: "飙升榜"}}},
		}}, nil
	}
	a.loadHome(a.library)
	runPost(t, ch)
	tt := ui.NewTester(a.view, 1200, 1400)
	tt.Frame()
	if _, ok := tt.Find("For You"); !ok {
		t.Fatal("no feature card")
	}
	if err := tt.Click("迷跡波"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageAlbum, src: "fake", id: "8"}) {
		t.Fatalf("the album's card opened %+v", a.route)
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if err := tt.Click("飙升榜"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pagePlaylist, src: "fake", id: "42"}) {
		t.Fatalf("the playlist's card opened %+v", a.route)
	}
}

// browseApp 按请求页名返回内容，并通过 asked 记录请求。
func browseApp() (*app, chan func(), chan string) {
	a := newTestApp()
	ch := posts(a)
	without(a, "isLiked")
	asked := make(chan string, 8)
	fake(a).browse = func(page string) (*music.Browse, error) {
		asked <- page
		return &music.Browse{Title: "Page " + page, Sections: []music.Section{{Tracks: []music.Track{song(page+"-1", "Song of "+page)}}}}, nil
	}
	return a, ch, asked
}

// 查看全部只加载一次，前进和返回复用已加载页面。
func TestSeeAllOpensBrowsePage(t *testing.T) {
	a, ch, asked := browseApp()
	a.home = &music.Browse{Sections: []music.Section{{Title: "New Albums", Albums: []music.Album{{ID: "8", Name: "迷跡波"}}, MorePage: "albums"}}}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("See All"); err != nil {
		t.Fatal(err)
	}
	browse := route{page: pageBrowse, src: "fake", id: "albums"}
	if a.route != browse {
		t.Fatalf("opened %+v", a.route)
	}
	if page := wait(t, asked, "the page"); page != "albums" {
		t.Fatalf("asked for %q", page)
	}
	runPost(t, ch)
	tt.Frame()
	if _, ok := tt.Find("Page albums"); !ok {
		t.Fatalf("the page shows %q", tt.Texts())
	}

	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.route != (route{page: pageHome, src: "fake"}) {
		t.Fatalf("back went to %+v", a.route)
	}
	tt.Key(0, ui.KeyForward)
	tt.Frame()
	if a.route != browse {
		t.Fatalf("forward went to %+v", a.route)
	}
	if _, ok := tt.Find("Page albums"); !ok || len(asked) > 0 {
		t.Errorf("shows %q, asked %d more", tt.Texts(), len(asked))
	}
}

// 音源页面缓存过期后重新打开，先显示旧内容再刷新；此前直到重启才更新最近播放等页面。
func TestBrowsePageFreshensWhenOpenedLater(t *testing.T) {
	a, ch, asked := browseApp()
	a.home = &music.Browse{Sections: []music.Section{{Title: "New Albums", Albums: []music.Album{{ID: "8", Name: "迷跡波"}}, MorePage: "albums"}}}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("See All"); err != nil {
		t.Fatal(err)
	}
	wait(t, asked, "the page")
	runPost(t, ch)
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	a.library.browses["albums"].at = time.Now().Add(-listsFresh - time.Second)
	tt.Key(0, ui.KeyForward)
	tt.Frame()
	if page := wait(t, asked, "the page again"); page != "albums" {
		t.Fatalf("asked for %q", page)
	}
	if _, ok := tt.Find("Page albums"); !ok {
		t.Errorf("showed %q while asking again", tt.Texts())
	}
	runPost(t, ch)
}

// 分区链接可继续打开指定页面，该页中的歌曲可直接播放。
func TestLinkOpensBrowsePage(t *testing.T) {
	a, ch, asked := browseApp()
	a.home = &music.Browse{Sections: []music.Section{{Title: "Moods", Links: []music.Link{{Title: "Calm", Page: "calm"}}}}}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Calm"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageBrowse, src: "fake", id: "calm"}) {
		t.Fatalf("opened %+v", a.route)
	}
	wait(t, asked, "the page")
	runPost(t, ch)
	tt.Frame()
	if err := tt.Click("Song of calm"); err != nil {
		t.Fatal(err)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "calm-1" {
		t.Errorf("playing %+v", cur)
	}
}

// 音源自定义侧栏入口打开对应页面，移除浏览能力后入口消失。
func TestNavItemOpensBrowsePage(t *testing.T) {
	a, _, asked := browseApp()
	fake(a).info.Navigation = []music.NavItem{{Title: "Top Songs", Page: "top", Icon: "chart"}}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Top Songs"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageBrowse, src: "fake", id: "top"}) {
		t.Fatalf("opened %+v", a.route)
	}
	if page := wait(t, asked, "the page"); page != "top" {
		t.Fatalf("asked for %q", page)
	}
	without(a, "browse")
	tt.Frame()
	if _, ok := tt.Find("Top Songs"); ok {
		t.Error("the entry stayed without browsing")
	}
}

// 侧栏按音源 Navigation 的名称和顺序显示，过滤未列出或不支持的入口；未提供时使用默认页面。
func TestNavigationIsTheSidebar(t *testing.T) {
	a, _, _ := browseApp()
	f := fake(a)
	f.caps["stations"], f.caps["liked"], f.caps["shows"] = true, true, true
	f.info.Navigation = []music.NavItem{
		{Title: "Top Songs", Page: "top", Icon: "chart"},
		{Title: "My FM", Builtin: "stations"},
		{Builtin: "home"},
		{Title: "Not Possible", Builtin: "savedAlbums"},
		{Title: "Nonsense", Builtin: "nope"},
	}
	a.library.caps = probeCaps(f)
	without(a, "savedAlbums")
	got := func() []string {
		var labels []string
		for _, item := range a.sidebarItems() {
			labels = append(labels, item.label)
		}
		return labels
	}
	if labels := strings.Join(got(), ","); labels != "Top Songs,My FM,Home" {
		t.Fatalf("sidebar: %s", labels)
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("My FM"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pageStations {
		t.Fatalf("opened %+v", a.route)
	}
	if _, ok := tt.Find("Liked Songs"); ok {
		t.Error("an entry the source didn't list")
	}
	f.info.Navigation = nil
	if labels := strings.Join(got(), ","); labels != "Home,Liked Songs,Purchased Albums,Radio,Podcasts" {
		t.Fatalf("default sidebar: %s", labels)
	}
}

// 音源无自定义首页时，显示可播放的最近歌曲和可打开的歌单。
func TestHomeFallsBackToRecentAndPlaylists(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	without(a, "home", "isLiked")
	fake(a).recent = func() ([]music.Track, error) { return []music.Track{song("1", "一")}, nil }
	fake(a).playlists = func() ([]music.Playlist, error) { return []music.Playlist{{ID: "10", Name: "通勤", Mine: true}}, nil }
	a.loadHome(a.library)
	a.loadMine(a.library)
	until(t, ch, func() bool { return len(a.recent) > 0 && len(a.mine) > 0 })
	a.mineCollapsed = true // 让卡片成为唯一显示的内容
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("一"); err != nil {
		t.Fatal(err)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "1" {
		t.Fatalf("playing %+v", cur)
	}
	if err := tt.Click("通勤"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pagePlaylist, src: "fake", id: "10"}) {
		t.Errorf("opened %+v", a.route)
	}
}

// 自定义首页加载较慢时不应先显示默认歌单；此前每次启动都会被替换并导致布局跳动。
func TestHomeWaitsForTheSourcesOwn(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	without(a, "isLiked")
	answer := make(chan struct{})
	fake(a).home = func() (*music.Browse, error) {
		<-answer
		return &music.Browse{Sections: []music.Section{{Title: "推荐歌单", Playlists: []music.Playlist{{ID: "20", Name: "夜跑"}}}}}, nil
	}
	fake(a).playlists = func() ([]music.Playlist, error) { return []music.Playlist{{ID: "10", Name: "通勤", Mine: true}}, nil }
	a.mineCollapsed = true // 让侧栏也不列出它
	a.loadHome(a.library)
	a.loadMine(a.library)
	until(t, ch, func() bool { return len(a.mine) > 0 })
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if tt.HasText("通勤") {
		t.Error("the playlists show while Home loads")
	}
	close(answer)
	until(t, ch, func() bool { return a.home != nil })
	tt.Frame()
	if !tt.HasText("夜跑") || tt.HasText("通勤") {
		t.Error("Home isn't the source's own")
	}
}

// 音源首页无分区时回退到默认首页。
func TestHomeWithoutSectionsFallsBack(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	fake(a).home = func() (*music.Browse, error) { return &music.Browse{}, nil }
	fake(a).recent = func() ([]music.Track, error) { return []music.Track{song("1", "一")}, nil }
	a.loadHome(a.library)
	runPost(t, ch)
	if a.home != nil || len(a.recent) != 1 {
		t.Errorf("home %+v, recent %+v", a.home, a.recent)
	}
}

// 无内容时显示空状态，支持登录的音源还应提供登录入口。
func TestHomeEmptyState(t *testing.T) {
	a := newTestApp()
	without(a, "signIn")
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("Nothing here yet"); !ok {
		t.Fatalf("Home shows %q", tt.Texts())
	}

	a = newTestApp()
	tt = ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Sign In"); err != nil {
		t.Fatal(err)
	}
	if !a.signIn.open || a.signIn.lib != a.library {
		t.Errorf("the dialog is %+v", a.signIn)
	}
}

// 本地首页为空时通过可替换的文件夹对话框添加音乐目录。
func TestLocalEmptyHomeAddsFolder(t *testing.T) {
	asked := 0
	real := pickFolders
	pickFolders = func(*app, func([]string)) { asked++ }
	defer func() { pickFolders = real }()

	a := localApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Add a Music Folder"); err != nil {
		t.Fatal(err)
	}
	if asked != 1 {
		t.Errorf("asked for folders %d times", asked)
	}
}

type progressiveHomeSource struct {
	music.Source
	progress func(func(*music.Browse)) (*music.Browse, error)
}

func (s *progressiveHomeSource) HomeProgress(publish func(*music.Browse)) (*music.Browse, error) {
	return s.progress(publish)
}

// 首次进入可显示提前返回的推荐；刷新保留旧内容，失效前的补图不能污染新账号。
func TestProgressiveHomeKeepsCachedContentAndRejectsStaleResults(t *testing.T) {
	for _, mode := range []string{"initial", "refresh", "invalidated"} {
		t.Run(mode, func(t *testing.T) {
			a := newTestApp()
			ch := posts(a)
			ready := &music.Browse{Sections: []music.Section{{Playlists: []music.Playlist{{ID: "ready"}}}}}
			final := &music.Browse{Sections: []music.Section{{Playlists: []music.Playlist{{ID: "final"}}}}}
			old := &music.Browse{Sections: []music.Section{{Playlists: []music.Playlist{{ID: "old"}}}}}
			release := make(chan struct{})
			defer func() {
				select {
				case <-release:
				default:
					close(release)
				}
			}()
			a.src = &progressiveHomeSource{Source: a.src, progress: func(publish func(*music.Browse)) (*music.Browse, error) {
				publish(ready)
				<-release
				return final, nil
			}}
			a.caps["home"] = true
			a.home = nil
			if mode == "refresh" {
				a.home = old
			}
			a.loadHome(a.library)
			runPost(t, ch)
			if mode == "refresh" && a.home != old || mode != "refresh" && a.home != ready {
				t.Fatal("首次内容未发布或后台刷新覆盖了已有内容")
			}
			if !a.homeLoading {
				t.Fatal("补图仍在加载时失去在途标志")
			}
			if mode == "invalidated" {
				a.library.forget()
				a.home = old
			}
			close(release)
			runPost(t, ch)
			if mode == "invalidated" {
				if a.home != old {
					t.Fatal("失效前的结果覆盖了新的首页")
				}
			} else if a.home != final || a.homeLoading {
				t.Fatal("完整首页没有替换提前发布结果")
			}
		})
	}
}

// 首页显示较久后会刷新，新鲜缓存不重复请求。
func TestHomeFreshens(t *testing.T) {
	asked := make(chan struct{}, 4)
	a := newTestApp()
	fake(a).home = func() (*music.Browse, error) { asked <- struct{}{}; return nil, nil }

	a.homeAt = time.Now().Add(-homeFresh / 2)
	a.freshenHome()
	if a.homeLoading {
		t.Fatal("loaded Home anew while fresh")
	}
	a.homeAt = time.Now().Add(-2 * homeFresh)
	a.freshenHome()
	wait(t, asked, "Home")
}

// 推荐歌单标题旁的刷新按钮强制重新加载首页，期间保留旧内容且不重复请求。
func TestRecommendedPlaylistsRefresh(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	started, release := make(chan struct{}, 2), make(chan struct{})
	fake(a).home = func() (*music.Browse, error) {
		started <- struct{}{}
		<-release
		return &music.Browse{Sections: []music.Section{{Title: "Recommended Playlists", Playlists: []music.Playlist{{ID: "2", Name: "新歌单"}}}}}, nil
	}
	old := &music.Browse{Sections: []music.Section{{Title: "Recommended Playlists", Playlists: []music.Playlist{{ID: "1", Name: "旧歌单"}}}}}
	a.home, a.homeAt = old, time.Now()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Refresh Recommended Playlists"); err != nil {
		t.Fatal(err)
	}
	wait(t, started, "Home")
	if a.home != old {
		t.Error("the old recommendations went while refreshing")
	}
	a.loadHome(a.library) // 刷新尚未完成时，按钮或缓存触发不会再次请求。
	select {
	case <-started:
		t.Fatal("Home was asked for again while loading")
	default:
	}
	close(release)
	runPost(t, ch)
	if a.toast != T("Recommendations updated") {
		t.Errorf("toast = %q", a.toast)
	}
	tt.Frame()
	if a.home.Sections[0].Playlists[0].Name != "新歌单" {
		t.Errorf("Home shows %+v", a.home.Sections)
	}
}

// 刷新失败时保留已显示的首页并给出错误。
func TestHomeRefreshFailureKeepsContent(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	fake(a).home = func() (*music.Browse, error) { return nil, errors.New("offline") }
	a.home = &music.Browse{Sections: []music.Section{{Title: "Old Home"}}}
	a.homeAt = time.Now()
	a.loadHome(a.library)
	runPost(t, ch)
	if a.home == nil || a.home.Sections[0].Title != "Old Home" || a.homeErr == "" {
		t.Errorf("home %+v, error %q", a.home, a.homeErr)
	}
}

// 音源的首页重新加载时保持旧内容，浏览页在音源声明内容变化后重新加载。
func TestLibraryChangedReloadsWhatShows(t *testing.T) {
	a, ch, asked := browseApp()
	a.browses["top"] = &browseData{page: &music.Browse{Title: "Old"}}
	a.browses["other"] = &browseData{page: &music.Browse{Title: "Other"}}
	a.home = &music.Browse{Sections: []music.Section{{Title: "Old Home"}}}
	a.route = route{page: pageBrowse, src: "fake", id: "top"}

	a.libraryChanged(a.library)
	if a.home == nil || a.browses["top"].page == nil || a.browses["top"].page.Title != "Old" {
		t.Errorf("what shows went: home %+v, page %+v", a.home, a.browses["top"].page)
	}
	if a.browses["other"] != nil {
		t.Error("a page not showing was kept")
	}
	if page := wait(t, asked, "the page shown"); page != "top" {
		t.Fatalf("asked for %q", page)
	}
	until(t, ch, func() bool { return a.browses["top"].page.Title == "Page top" })
}
