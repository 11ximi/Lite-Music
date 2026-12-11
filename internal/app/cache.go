package app

import (
	"path/filepath"

	"github.com/egoist/mygo"

	"github.com/YisuCoder/Lite-Music/internal/player"
)

// newCoverDiskCache 保留压缩封面；目录不可用时不影响正常网络取图。
func newCoverDiskCache() *coverStore {
	dir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return nil
	}
	return newCoverStore(filepath.Join(dir, "covers"), 128<<20)
}

// newSongCache 在应用缓存目录创建歌曲缓存，无目录时返回 nil。
func newSongCache(mb int) *player.Cache {
	dir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return nil
	}
	return player.NewCache(filepath.Join(dir, "songs"), int64(mb)<<20)
}

func (a *app) applyCacheLimit() {
	if cache := a.pl.Cache; cache != nil {
		limit := int64(a.settings.CacheMB) << 20
		go func() {
			cache.SetLimit(limit)
			a.measureCache()
		}()
	}
}

// measureCache 在协程中统计缓存占用，供设置页显示。
func (a *app) measureCache() {
	cache := a.pl.Cache
	if cache == nil {
		return
	}
	go func() {
		n := cache.Size()
		a.post(func() {
			a.cacheUsed = n
			if a.settingsWin != nil {
				a.settingsWin.Invalidate()
			}
		})
	}()
}

func (a *app) clearCache() {
	if cache := a.pl.Cache; cache != nil {
		a.cacheUsed = 0
		go func() {
			cache.Clear()
			a.measureCache()
		}()
	}
}

// cacheUsage 返回最近一次测量的缓存占用。
func (a *app) cacheUsage() string {
	switch n := a.cacheUsed; {
	case n < 0:
		return T("Measuring the space used…")
	case n >= 1<<30:
		return Tf("%.1f GB used", float64(n)/(1<<30))
	default:
		return Tf("%d MB used", n>>20)
	}
}
