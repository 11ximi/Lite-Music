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
		a.bumpLib()
		return
	}
	lib.purchasedAlbumsPaged.loading, lib.purchasedAlbumsPaged.err = true, ""
	a.bumpLib()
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
	a.ensureSignals()
	lib := a.library
	surf := settingsCardSurface(a.pal)
	if !lib.can("purchasedAlbums") {
		a.centered(T("This source doesn't support purchased albums"), nil)
		return
	}
	ui.Show(func() bool {
		a.sigUI.libRev.Get()
		return lib.needsSignIn && lib.signedOut()
	}, func() {
		a.centered(Tf("Sign in to %s to see this", lib.name()), nil)
	}, func() {
		a.scrollPage(func() {
			ui.Row().Style(s.Padding(0, 12, 0, 12), s.Gap(12), s.Align(s.Start)).Children(func() {
				ui.Box().Style(s.Grow(1)).Children(func() { a.heading(a.builtinTitle("purchasedAlbums"), "") })
				iconButton(iconRefresh, 16, a.pal.muted, T("Refresh Purchased Albums")).
					Key("refresh-purchased").
					Style(s.Width(32), s.Height(32), s.Radius(999), s.Background(surf.bg), s.BorderWidth(1), s.BorderColor(surf.border), s.Shadow(surf.shadow), s.Hover(s.Background(a.pal.hover), s.BorderColor(a.pal.accent.Alpha(0.28)))).
					Disabled(func() bool {
						a.sigUI.libRev.Get()
						return lib.purchasedAlbumsPaged.loading
					}).OnClick(func() {
					lib.forgetPurchasedAlbums()
					a.loadPurchasedAlbums(lib)
				})
			})
			ui.Dynamic(func() {
				a.sigUI.libRev.Get()
				ui.Box().Style(s.Padding(0, 12, 0, 12)).Children(func() { a.albumGrid(lib.purchasedAlbums) })
			})
			a.pageFoot(&lib.purchasedAlbumsPaged, func() { a.loadPurchasedAlbums(lib) })
			ui.Show(func() bool {
				a.sigUI.libRev.Get()
				return lib.purchasedAlbumsPaged.loaded && len(lib.purchasedAlbums) == 0
			}, func() {
				a.empty(T("Albums you purchase on NetEase will show here"))
			})
		})
	})
}
