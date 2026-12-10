package app

import (
	"errors"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/netease"
	"github.com/YisuCoder/Lite-Music/internal/qqmusic"
)

// 点击已购入口才请求购买记录，点击专辑进入现有详情，播放按钮仍使用原播放队列。
func TestPurchasedAlbumsNavigation(t *testing.T) {
	a := catalogApp()
	a.account = &music.Account{ID: "1"}
	a.home = &music.Browse{}
	without(a, "isLiked")
	ch := posts(a)
	asked := make(chan int, 2)
	fake(a).purchasedAlbums = func(offset int) (*music.AlbumList, error) {
		asked <- offset
		return &music.AlbumList{Albums: []music.Album{{ID: "8", Name: "迷跡波"}}}, nil
	}
	a.savedAlbums = []music.Album{{ID: "saved"}}
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if len(asked) != 0 {
		t.Fatal("进入已购页面前预先请求了购买记录")
	}
	if err := tt.Click("Purchased Albums"); err != nil {
		t.Fatal(err)
	}
	if offset := wait(t, asked, "已购首页请求"); offset != 0 {
		t.Fatalf("首页偏移=%d", offset)
	}
	runPost(t, ch)
	settled(tt)
	if a.route.page != pagePurchasedAlbums || len(a.purchasedAlbums) != 1 || len(a.savedAlbums) != 1 || a.savedAlbums[0].ID != "saved" {
		t.Fatal("已购页面没有独立保存购买记录")
	}
	if err := tt.Click("迷跡波"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.route.page != pageAlbum || a.route.id != "8" || a.pl.Current() != nil {
		t.Fatalf("专辑卡片未仅打开详情：%+v", a.route)
	}
	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	if tr := a.pl.Current(); tr == nil || tr.ID != "1" {
		t.Fatalf("专辑播放没有复用队列：%+v", tr)
	}
}

// 点击重试重新请求失败页，点击刷新从首页重新读取购买记录而不累加旧结果。
func TestPurchasedAlbumsRetryAndRefresh(t *testing.T) {
	a := newTestApp()
	a.account = &music.Account{ID: "1"}
	ch := posts(a)
	step := 0
	fake(a).purchasedAlbums = func(offset int) (*music.AlbumList, error) {
		if offset != 0 {
			t.Errorf("首页重试或刷新偏移=%d", offset)
		}
		step++
		if step == 1 {
			return nil, errors.New("offline")
		}
		id := "first"
		if step == 3 {
			id = "refreshed"
		}
		return &music.AlbumList{Albums: []music.Album{{ID: id, Name: id}}}, nil
	}
	a.open(route{page: pagePurchasedAlbums})
	runPost(t, ch)
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	runPost(t, ch)
	settled(tt)
	if len(a.purchasedAlbums) != 1 || a.purchasedAlbums[0].ID != "first" {
		t.Fatal("重试没有恢复购买列表")
	}
	if err := tt.Click("Refresh Purchased Albums"); err != nil {
		t.Fatal(err)
	}
	runPost(t, ch)
	settled(tt)
	if len(a.purchasedAlbums) != 1 || a.purchasedAlbums[0].ID != "refreshed" {
		t.Fatal("刷新没有替换旧购买列表")
	}
}

// 购买列表去重后仍按原始记录数翻页；分页失败保留已有专辑，重试不跳过失败页。
func TestPurchasedAlbumsPagination(t *testing.T) {
	a := newTestApp()
	a.account = &music.Account{ID: "1"}
	ch := posts(a)
	offsets := make(chan int, 4)
	attempt := 0
	fake(a).purchasedAlbums = func(offset int) (*music.AlbumList, error) {
		offsets <- offset
		attempt++
		switch attempt {
		case 1:
			return &music.AlbumList{Albums: []music.Album{{ID: "1"}, {ID: "1"}}, More: true}, nil
		case 2:
			return nil, errors.New("offline")
		case 3:
			return &music.AlbumList{Albums: []music.Album{{ID: "1"}, {ID: "2"}}, More: true}, nil
		default:
			return &music.AlbumList{More: true}, nil
		}
	}
	for step, want := range []int{0, 2, 2, 4} {
		a.loadPurchasedAlbums(a.library)
		runPost(t, ch)
		if got := wait(t, offsets, "购买记录分页"); got != want {
			t.Fatalf("第 %d 次偏移=%d，期望 %d", step, got, want)
		}
		if step == 1 && (len(a.purchasedAlbums) != 1 || a.purchasedAlbumsPaged.err == "") {
			t.Fatal("失败页丢失已有专辑或错误提示")
		}
	}
	ids := []string{}
	for _, al := range a.purchasedAlbums {
		ids = append(ids, al.ID)
	}
	if !slices.Equal(ids, []string{"1", "2"}) || a.purchasedAlbumsPaged.more {
		t.Fatalf("去重或空页终止错误：%v，more=%v", ids, a.purchasedAlbumsPaged.more)
	}
}

// 切换音源或退出账号后清掉购买记录，并丢弃已经完成但尚未投递的旧响应。
func TestPurchasedAlbumsDiscardAfterLeaving(t *testing.T) {
	for _, signOut := range []bool{false, true} {
		name := "source switch"
		if signOut {
			name = "sign out"
		}
		t.Run(name, func(t *testing.T) {
			a := newTestApp()
			a.account = &music.Account{ID: "1"}
			lib := a.library
			ch := posts(a)
			fake(a).purchasedAlbums = func(int) (*music.AlbumList, error) {
				return &music.AlbumList{Albums: []music.Album{{ID: "old"}}}, nil
			}
			a.loadPurchasedAlbums(lib)
			late := wait(t, ch, "旧账号购买响应")
			if signOut {
				a.signOut(lib)
			} else {
				other := addFake(a, newFakeSource("other"))
				a.switchSource(other.id)
			}
			late()
			if len(lib.purchasedAlbums) != 0 || lib.purchasedAlbumsPaged.loaded || lib.purchasedAlbumsPaged.loading || lib.purchasedOffset != 0 {
				t.Fatal("离开音源或账号后旧购买记录重新写回")
			}
		})
	}
}

// 会话失效时清掉之前已加载的购买记录，并提供重新登录而不是显示空购买列表。
func TestPurchasedAlbumsExpiredSession(t *testing.T) {
	a := newTestApp()
	a.account = &music.Account{ID: "1"}
	a.purchasedAlbums = []music.Album{{ID: "old"}}
	a.purchasedAlbumsPaged = paged{loaded: true, more: true}
	ch := posts(a)
	fake(a).purchasedAlbums = func(int) (*music.AlbumList, error) { return nil, music.ErrSignIn }
	a.loadPurchasedAlbums(a.library)
	runPost(t, ch)
	if a.account != nil || len(a.purchasedAlbums) != 0 || a.purchasedAlbumsPaged.loaded || !a.needsSignIn || !a.signIn.open {
		t.Fatal("会话过期仍保留购买记录或没有登录恢复操作")
	}
}

// 账号查询发现同一音源已换成另一个账号时也必须清缓存，不能只比较是否登录。
func TestPurchasedAlbumsAccountChanged(t *testing.T) {
	a := newTestApp()
	a.account = &music.Account{ID: "1"}
	a.purchasedAlbums = []music.Album{{ID: "old"}}
	a.purchasedAlbumsPaged = paged{loaded: true}
	ch := posts(a)
	fake(a).account = func() (*music.Account, error) { return &music.Account{ID: "2"}, nil }
	a.loadAccount(a.library)
	runPost(t, ch)
	if a.account.ID != "2" || len(a.purchasedAlbums) != 0 || a.purchasedAlbumsPaged.loaded {
		t.Fatal("账号替换后仍显示上一个账号的购买记录")
	}
}

// 内置音源只有网易云能生成已购路由，QQ 和本地不因通用页面实现而多出入口。
func TestPurchasedAlbumsSupportedSources(t *testing.T) {
	a := localApp(t)
	ncm, qq := netease.New(t.TempDir()), qqmusic.New(t.TempDir(), nil)
	defer ncm.Close()
	defer qq.Close()
	for _, src := range []music.Source{a.src, ncm, qq} {
		a.library = newLibrary(src)
		found := false
		for _, item := range a.sidebarItems() {
			found = found || item.route.page == pagePurchasedAlbums
		}
		if found != (src.Info().ID == netease.ID) {
			t.Fatalf("音源 %s 的已购入口状态错误：%v", src.Info().ID, found)
		}
	}
}
