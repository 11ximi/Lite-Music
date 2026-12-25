package app

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/music"
	"github.com/11ximi/lite-music/internal/netease"
)

// sidebarShowcaseApp 构造一个与真实网易云界面一致的中文已登录场景，
// 只用于无窗口截图，不连接网络也不读取真实账号。
func sidebarShowcaseApp() *app {
	a := newTestApp()
	src := fake(a)
	src.info = music.Info{
		ID:   netease.ID,
		Name: T("NetEase Cloud Music"),
		Navigation: []music.NavItem{
			{Title: T("Discover Music"), Builtin: "home", Icon: "home"},
			{Title: T("Charts"), Page: "charts", Icon: "chart"},
			{Title: T("Daily Picks"), Page: "daily", Icon: "calendar"},
			{Title: T("Liked Songs"), Builtin: "liked", Icon: "heart"},
			{Title: T("Saved Albums"), Builtin: "savedAlbums", Icon: "album"},
			{Title: T("Purchased Albums"), Builtin: "purchasedAlbums", Icon: "shoppingBag"},
			{Title: T("Personal FM"), Builtin: "stations", Icon: "radio"},
			{Title: T("Podcasts"), Builtin: "shows", Icon: "podcast"},
		},
	}
	a.library.id = netease.ID
	a.route = route{page: pageHome, src: netease.ID}
	a.settings.Source = netease.ID
	tracks := framesTracks(a)
	for i, name := range []string{"夜航", "潮汐", "一路向北", "纸船", "港口夜色", "安静时刻", "末班渡轮", "雪原"} {
		tracks[i].Name = name
		tracks[i].Artists = []music.Artist{{ID: "a1", Name: "北行乐队"}}
		tracks[i].Album.Name = "极夜"
	}
	a.account = &music.Account{ID: "u1", Name: "林间听众", ImageURL: "avatar:1"}
	avatar := coverImage(style.RGB(90, 130, 190), style.RGB(190, 120, 160))
	a.art.art[sized("avatar:1", 72)] = &artwork{bmp: ui.NewBitmap(avatar), tint: dominantColor(avatar)}
	a.library.likedPaged.loaded = true
	a.library.likedList = tracks[:2]
	a.library.home = &music.Browse{
		Title: T("Discover Music"),
		Sections: []music.Section{
			{Title: T("Discover"), Links: []music.Link{
				{Title: T("Daily Picks"), Page: "daily", ImageURL: "cover:0", Subtitle: T("Recommendations for your taste"), Icon: "calendar"},
			}},
			{Title: T("Recommended Playlists"), Playlists: []music.Playlist{
				{ID: "p1", Name: "晚间散步", ImageURL: "cover:0", Owner: "云村", TrackCount: 28},
				{ID: "p2", Name: "专注时刻", ImageURL: "cover:1", Owner: "云村", TrackCount: 45},
				{ID: "p3", Name: "深夜电波", ImageURL: "cover:2", Owner: "云村", TrackCount: 36},
				{ID: "p4", Name: "周末慢跑", ImageURL: "cover:0", Owner: "云村", TrackCount: 24},
			}},
		},
	}
	a.mine = []music.Playlist{
		{ID: "m1", Name: "晚间散步", ImageURL: "cover:1", Mine: true},
		{ID: "m2", Name: "专注时刻", ImageURL: "cover:2", Mine: true},
	}
	a.saved = []music.Playlist{{ID: "s1", Name: "通勤路上", ImageURL: "cover:0", Saved: true}}
	return a
}

// TestSidebarCustomizeFrames 导出侧栏自定义面板的中文真实数据截图。
func TestSidebarCustomizeFrames(t *testing.T) {
	dir := framesDir(t)
	oldLang := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(oldLang)
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		a := sidebarShowcaseApp()
		a.settings.Language = i18n.Chinese
		tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(tt)
		if err := tt.Click(T("Customize Sidebar")); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		saveFrame(t, dir, "sidebar-customize-"+theme+".png", tt.Image())
		row, ok := tt.AccessByRole(ui.RoleMenuItemCheckBox, T("Charts"))
		if !ok {
			t.Fatal("Charts row missing")
		}
		tt.ClickAt(row.Bounds.Center())
		settled(tt)
		saveFrame(t, dir, "sidebar-customize-hidden-"+theme+".png", tt.Image())
	}
}
