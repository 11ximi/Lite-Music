package app

import (
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// forgetPurchasedAlbums 同时取消旧响应的写入资格，退出账号或切换音源后不保留购买记录。
func (lib *library) forgetPurchasedAlbums() {
	lib.purchasedGeneration++
	lib.purchasedAlbums = nil
	lib.purchasedAlbumsPaged = paged{}
	lib.purchasedOffset = 0
}

// loadPurchasedAlbums 只在进入页面或滚动到下一页时查询，购买记录与收藏缓存相互独立。
func (a *app) loadPurchasedAlbums(lib *library) {
	if !lib.can("purchasedAlbums") || lib.purchasedAlbumsPaged.loading {
		return
	}
	if lib.signedOut() {
		lib.purchasedAlbumsPaged.err = a.problem(lib, music.ErrSignIn, T("Couldn't load your purchased albums"))
		return
	}
	lib.purchasedAlbumsPaged.loading, lib.purchasedAlbumsPaged.err = true, ""
	offset, generation := lib.purchasedOffset, lib.purchasedGeneration
	go func() {
		page, err := answered(lib.src.PurchasedAlbums(offset))
		a.post(func() {
			if generation != lib.purchasedGeneration {
				return
			}
			lib.purchasedAlbumsPaged.loading = false
			if err != nil {
				if errors.Is(err, music.ErrSignIn) {
					lib.forgetPurchasedAlbums()
					lib.account, lib.accountAsked = nil, true
				}
				lib.purchasedAlbumsPaged.err = a.problem(lib, err, T("Couldn't load your purchased albums"))
				return
			}
			seen := make(map[string]bool, len(lib.purchasedAlbums)+len(page.Albums))
			for _, al := range lib.purchasedAlbums {
				seen[al.ID] = true
			}
			for _, al := range page.Albums {
				if !seen[al.ID] {
					lib.purchasedAlbums = append(lib.purchasedAlbums, al)
					seen[al.ID] = true
				}
			}
			lib.purchasedOffset += len(page.Albums)
			lib.purchasedAlbumsPaged.loaded = true
			lib.purchasedAlbumsPaged.more = page.More && len(page.Albums) > 0
		})
	}()
}

func (a *app) purchasedAlbumsPage() {
	lib := a.library
	if !lib.can("purchasedAlbums") {
		a.infoState("purchased-unsupported", iconShoppingBag, T("This source doesn't support purchased albums"))
		return
	}
	if lib.needsSignIn && lib.signedOut() {
		a.pageState(pageStateSpec{
			key: "purchased-sign-in", tone: stateSignIn, placement: stateFull, icon: iconUser,
			title: Tf("Sign in to %s to see this", lib.name()),
			actions: []pageStateAction{{
				key: "sign-in", label: T("Sign In"), icon: iconUser, primary: true,
				onClick: func() { a.promptSignIn(lib) },
			}},
		})
		return
	}
	header := func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
			ui.Box().Style(s.Grow(1)).Children(func() { a.heading(a.builtinTitle("purchasedAlbums"), "") })
			iconButton(iconRefresh, 16, a.pal.muted, T("Refresh Purchased Albums")).Key("refresh-purchased").
				Disabled(lib.purchasedAlbumsPaged.loading).OnClick(func() {
				lib.forgetPurchasedAlbums()
				a.loadPurchasedAlbums(lib)
				a.modelChanged()
			})
		})
	}
	albums := lib.purchasedAlbums
	if len(albums) == 0 && !lib.purchasedAlbumsPaged.loaded && lib.purchasedAlbumsPaged.loading {
		a.collectionSkeleton(a.pageShimmer(), collectionSkeletonSpec{grid: true, minWidth: 156, header: header})
		return
	}
	empty := ""
	if lib.purchasedAlbumsPaged.loaded && len(albums) == 0 {
		empty = T("Albums you purchase on NetEase will show here")
	}
	a.virtualCollection(collectionSpec{
		grid: true, minWidth: 156, count: len(albums),
		itemKey: func(i int) string { return albums[i].ID },
		header:  header,
		item:    func(i int) { a.albumCard(&albums[i]) },
		footer: func() {
			a.pageFoot(&lib.purchasedAlbumsPaged, func() {
				a.loadPurchasedAlbums(lib)
				a.modelChanged()
			}, empty)
		},
		paged: &lib.purchasedAlbumsPaged,
	})
}
