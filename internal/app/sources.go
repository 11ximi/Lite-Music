package app

import (
	"errors"
	"log"
	"time"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/local"
	"github.com/11ximi/lite-music/internal/music"
)

// T 返回当前语言的译文，见 i18n 包。
func T(text string) string { return i18n.T(text) }

// TC 按上下文选择译文。
func TC(text, context string) string { return i18n.TC(text, context) }

// Tf 翻译格式串并格式化。
func Tf(format string, args ...any) string { return i18n.Tf(format, args...) }

// N 标记表中待显示时再翻译的文本。
func N(text string) string { return i18n.N(text) }

// 创建音源库时预先查询 capabilities，供视图隐藏不支持的功能。
var capabilities = []string{
	"signIn", "signOut", "account",
	"search", "suggest",
	"playlists", "playlist", "album", "artist", "liked", "recent",
	"home", "browse",
	"isLiked", "like",
	"createPlaylist", "renamePlaylist", "deletePlaylist", "addToPlaylist", "removeFromPlaylist", "movePlaylistTrack",
	"followArtist", "saveAlbum", "savedAlbums", "purchasedAlbums",
	"shows", "show", "subscribeShow",
	"stations",
	"comments", "likeComment",
	"lyrics", "stream",
}

func probeCaps(src music.Source) map[string]bool {
	caps := make(map[string]bool, len(capabilities))
	for _, name := range capabilities {
		if src.Can(name) {
			caps[name] = true
		}
	}
	return caps
}

// library 保存单个音源的状态；切换后才返回的结果仍写入原库，切回时即可显示。
type library struct {
	id      string
	src     music.Source
	caps    map[string]bool // 音源支持的能力
	started bool            // 已请求过列表内容

	account          *music.Account
	accountBusy      bool   // 正在查询账号
	accountAsked     bool   // 已确认账号或查询失败
	signInGeneration uint64 // 同一音源重新发起登录后丢弃旧结果。
	// needsSignIn 和 needsSetup 记录音源要求登录或设置，asked 防止重复自动跳转。
	needsSignIn, needsSetup bool
	askedSignIn, askedSetup bool
	// setupReason 保留音源返回的设置原因。
	setupReason string

	mine, saved []music.Playlist // 用户歌单：自建和收藏
	mineAt      time.Time        // 上次请求时间

	liked      map[string]bool // 已知喜欢状态的歌曲
	wantLikes  []string        // 本帧显示过心形按钮、待查询的歌曲
	likedList  []music.Track   // 喜欢歌曲页
	likedPaged paged
	likedAt    time.Time // 喜欢歌曲首页的请求时间
	likedFresh bool      // 正在重新请求

	recent         []music.Track
	home           *music.Browse // 音源自定义首页
	homeErr        string
	homeLoading    bool
	homeGeneration uint64    // 丢弃账号或内容失效前发起的首页结果。
	homeAt         time.Time // 首页内容上次请求时间

	playlists         map[string]*music.Playlist
	loadingPl         map[string]bool
	playAfterLoad     map[string]bool      // 首次详情已显示、权限补充期间请求的整表播放。
	contentGeneration uint64               // 账号或内容清理后拒绝旧详情与辅助结果。
	plAt              map[string]time.Time // 各歌单上次加载时间
	freshPl           map[string]bool      // 正在刷新的已加载歌单
	plErr             map[string]string
	artists           map[string]*artistData
	albums            map[string]*albumData
	shows             map[string]*showData
	browses           map[string]*browseData
	searches          map[route]*searchData
	searched          route                    // 侧栏返回时显示的最近搜索
	previewTracks     map[string][]music.Track // 榜单卡片首曲预览缓存
	previewLoading    map[string]bool
	previewFailed     map[string]bool

	subscribed     []music.Show
	subscribedOnce bool // 已请求订阅列表
	subscribedBusy bool
	subscribedErr  string

	stations     []music.Station
	stationsBusy bool
	stationsOnce bool
	stationsErr  string

	savedAlbums           []music.Album
	savedAlbumsPaged      paged
	savedAlbumsOffset     int
	savedAlbumsGeneration uint64

	purchasedAlbums      []music.Album
	purchasedAlbumsPaged paged
	purchasedOffset      int    // 按服务端原始记录推进，去重不影响分页。
	purchasedGeneration  uint64 // 清理后丢弃仍在途中的旧响应。
}

func newLibrary(src music.Source) *library {
	lib := &library{id: src.Info().ID, src: src, caps: probeCaps(src)}
	lib.forget()
	return lib
}

// forget 清空可能已失效的音源缓存。
func (l *library) forget() {
	l.homeGeneration++
	l.contentGeneration++
	l.savedAlbumsGeneration++
	l.homeLoading = false
	l.accountBusy = false
	l.playlists = map[string]*music.Playlist{}
	l.loadingPl = map[string]bool{}
	l.playAfterLoad = map[string]bool{}
	l.plAt = map[string]time.Time{}
	l.freshPl = map[string]bool{}
	l.plErr = map[string]string{}
	l.artists = map[string]*artistData{}
	l.albums = map[string]*albumData{}
	l.shows = map[string]*showData{}
	l.browses = map[string]*browseData{}
	l.searches = map[route]*searchData{}
	l.previewTracks = map[string][]music.Track{}
	l.previewLoading = map[string]bool{}
	l.previewFailed = map[string]bool{}
	l.liked = nil
	l.likedList, l.likedPaged, l.likedAt, l.likedFresh = nil, paged{}, time.Time{}, false
	l.savedAlbums, l.savedAlbumsPaged, l.savedAlbumsOffset = nil, paged{}, 0
	l.forgetPurchasedAlbums()
	l.subscribed, l.subscribedOnce, l.subscribedBusy, l.subscribedErr = nil, false, false, ""
	l.stations, l.stationsOnce, l.stationsBusy, l.stationsErr = nil, false, false, ""
}

func (l *library) can(what string) bool { return l != nil && l.caps[what] }

// accountUnknown 表示音源尚未返回账号状态。
func (l *library) accountUnknown() bool { return l.can("account") && !l.accountAsked }

// signedOut 仅在音源确认需要登录且没有账号后返回 true。
func (l *library) signedOut() bool {
	return l.can("signIn") && l.account == nil && !l.accountUnknown()
}

func (l *library) name() string {
	if l.id == local.ID {
		return T("Local Files")
	}
	return l.src.Info().Name
}

// libOf 按音源 ID 查库，找不到则返回 nil。
func (a *app) libOf(id string) *library {
	for _, lib := range a.libs {
		if lib.id == id {
			return lib
		}
	}
	return nil
}

// trackLib 查找歌曲所属音源库，未声明音源时使用当前库。
func (a *app) trackLib(tr *music.Track) *library {
	if lib := a.libOf(tr.Source); lib != nil {
		return lib
	}
	return a.library
}

// boot 加载当前音源页面并恢复播放，其他音源按需加载。
func (a *app) boot() {
	a.startLibrary(a.library)
	a.restoreSession()
	if a.local != nil {
		a.local.Rescan()
	}
}

// startLibrary 首次加载音源的侧栏和首页。
func (a *app) startLibrary(lib *library) {
	if lib.started {
		return
	}
	lib.started = true
	a.loadAccount(lib)
	a.loadMine(lib)
	a.loadHome(lib)
}

// activate 切换当前音源库及其侧栏和页面。
func (a *app) activate(lib *library) {
	if lib == a.library {
		return
	}
	if a.library != nil {
		a.library.forgetPurchasedAlbums()
	}
	a.library = lib
	// 侧栏不属于页面历史：只有真正换源才回到顶部，同源切页与后退保留。
	if a.navScroll != nil {
		a.navScroll.ScrollTo(0, 0)
	}
	a.settings.Source = lib.id
	a.saveSettings()
	a.dismissSuggestions()
	a.noticesOpen = false
	a.startLibrary(lib)
}

// switchSource 与侧栏切换器一样打开目标音源首页。
func (a *app) switchSource(id string) {
	if lib := a.libOf(id); lib != nil && lib != a.library {
		a.open(route{page: pageHome, src: id})
	}
}

// leaveSource 在当前音源停用后切到首个启用音源。
func (a *app) leaveSource() {
	a.switchSource(a.libs[0].id)
}

// errNoAnswer 表示音源未返回必需结果，避免空结果导致崩溃。
var errNoAnswer = errors.New("the source gave no answer")

// answered 将无错误的空结果转换为 errNoAnswer。
func answered[T any](v *T, err error) (*T, error) {
	if v == nil && err == nil {
		return nil, errNoAnswer
	}
	return v, err
}

// problem 为页面或提示生成错误说明；ErrSignIn 和 ErrSetup 引导修复，非主动操作只自动引导一次。
func (a *app) problem(lib *library, err error, msg string) string {
	log.Printf("source %s: %s: %v", lib.id, msg, err)
	switch {
	case errors.Is(err, music.ErrSignIn):
		lib.needsSignIn = true
		if !lib.askedSignIn {
			lib.askedSignIn = true
			a.promptSignIn(lib)
		}
		return Tf("Sign in to %s to see this", lib.name())
	case errors.Is(err, music.ErrSetup):
		lib.needsSetup, lib.setupReason = true, music.Reason(err)
		if !lib.askedSetup {
			lib.askedSetup = true
			a.openSourceSettings()
		}
		if lib.setupReason != "" {
			return lib.setupReason
		}
		return Tf("%s needs setting up first", lib.name())
	case errors.Is(err, music.ErrUnsupported):
		return msg
	}
	return msg + ": " + err.Error()
}

// actionFailed 提示操作失败，必要时引导登录或设置。
func (a *app) actionFailed(lib *library, err error, msg string) {
	log.Printf("source %s: %s: %v", lib.id, msg, err)
	switch {
	case errors.Is(err, music.ErrSignIn):
		a.promptSignIn(lib)
	case errors.Is(err, music.ErrSetup):
		lib.needsSetup, lib.setupReason = true, music.Reason(err)
		a.openSourceSettings()
	default:
		a.showToast(msg, true)
	}
}

// sourceFailed 接收播放器报告的音源前置要求。
func (a *app) sourceFailed(source string, err error) {
	if lib := a.libOf(source); lib != nil {
		a.problem(lib, err, T("Couldn't play this song"))
	}
}

// libraryChanged 响应音源内容变化：其他页面下次打开刷新，当前页保留旧内容；
// 首页和音源自定义页面原位刷新，避免每批文件扫描都清空页面。
func (a *app) libraryChanged(lib *library) {
	was := *lib
	lib.forget()
	lib.home, lib.browses, lib.liked = was.home, was.browses, was.liked
	if r := a.route; r.src == lib.id {
		switch r.page {
		case pagePlaylist:
			if pl := was.playlists[r.id]; pl != nil {
				lib.playlists[r.id] = pl
			}
		case pageAlbum:
			if d := was.albums[r.id]; d != nil && d.album != nil {
				lib.albums[r.id] = d
			}
		case pageArtist:
			if d := was.artists[r.id]; d != nil && d.page != nil {
				lib.artists[r.id] = d
			}
		case pageSearch:
			if d := was.searches[r]; d != nil {
				lib.searches[r] = d
			}
		case pageLiked:
			lib.likedList, lib.likedPaged = was.likedList, was.likedPaged
		}
	}
	for page := range lib.browses {
		if a.route.page != pageBrowse || a.route.id != page || a.route.src != lib.id {
			delete(lib.browses, page)
		}
	}
	a.loadMine(lib)
	a.loadHome(lib)
	if a.route.src == lib.id {
		a.reload(a.route)
	}
}

func (a *app) reload(r route) {
	if r.page == pageBrowse {
		a.loadBrowse(a.libOf(r.src), r.id, true)
		return
	}
	a.load(r)
}
