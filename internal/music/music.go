// Package music 定义播放器及其视图所理解的音乐对象（曲目、专辑等，
// 无论来自哪个音源）以及音源需要实现的接口。
// 音源直接集成在 Go 程序中，由应用统一注册。
package music

import (
	"context"
	"errors"
	"strings"
	"time"
)

// ID 由音源自身定义，在其他音源中没有意义。

type Artist struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ImageURL string `json:"imageUrl,omitempty"`
	// Following 表示听众已关注（适用于支持 followArtist 的音源）。
	Following bool `json:"following,omitempty"`
}

type Album struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	ImageURL string   `json:"imageUrl,omitempty"`
	Artists  []Artist `json:"artists,omitempty"`
	Released string   `json:"released,omitempty"` // 音源给出的格式，如 2024-03-01
	// Saved 表示听众已收藏（适用于支持 saveAlbum 的音源）。
	Saved bool `json:"saved,omitempty"`
}

type Track struct {
	ID string `json:"id"`
	// Source 是歌曲所属音源的 ID，播放器据此寻找音源，由音源填写。
	Source   string   `json:"source,omitempty"`
	Name     string   `json:"name"`
	Artists  []Artist `json:"artists,omitempty"`
	Album    Album    `json:"album"`
	Duration int64    `json:"duration"` // 毫秒
	// URL 是曲目在音源中的页面，用于分享。
	URL string `json:"url,omitempty"`
	// Unavailable 表示听众无法播放（适用于能判断的音源）。
	Unavailable bool `json:"unavailable,omitempty"`

	// 播客单集也是普通曲目，只是会按音源提供的信息标明所属节目、
	// 简介和发布时间。
	ShowID      string `json:"showId,omitempty"`
	Description string `json:"description,omitempty"`
	Published   string `json:"published,omitempty"`
}

// ArtistNames 按演职人员列表的格式连接曲目艺人名。
func (t *Track) ArtistNames() string {
	names := make([]string, len(t.Artists))
	for i, a := range t.Artists {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

func (t *Track) Length() time.Duration { return time.Duration(t.Duration) * time.Millisecond }

type Playlist struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	ImageURL    string  `json:"imageUrl,omitempty"`
	Description string  `json:"description,omitempty"`
	Owner       string  `json:"owner,omitempty"`
	TrackCount  int     `json:"trackCount,omitempty"`
	Mine        bool    `json:"mine,omitempty"`  // 听众自己的
	Saved       bool    `json:"saved,omitempty"` // 收藏自他人
	Fixed       bool    `json:"fixed,omitempty"` // 听众自己的，但由音源维护，例如“喜欢的歌曲”
	Tracks      []Track `json:"tracks,omitempty"`
	// PermissionsPending 仅用于提前发布的完整快照，表示辅助播放权限仍在查询。
	// 此时未标记不可播放的歌曲仍需由 Stream 复核真实权限。
	PermissionsPending bool `json:"permissionsPending,omitempty"`
}

// ProgressivePlaylist 可在辅助权限查询完成前发布完整、有序的歌单快照。
// publish 同步调用且可为 nil；发布后的对象必须保持不变，最终结果通过返回值交付。
type ProgressivePlaylist interface {
	PlaylistProgress(id string, publish func(*Playlist)) (*Playlist, error)
}

// PlaylistPreviewer 按需返回歌单前几首预览曲目，供卡片取首曲封面而不加载完整歌单。
type PlaylistPreviewer interface {
	PreviewPlaylist(id string, limit int) ([]Track, error)
}

// ArtistPage 是艺人页面展示的内容。
type ArtistPage struct {
	Artist Artist  `json:"artist"`
	Tracks []Track `json:"tracks,omitempty"`
	Albums []Album `json:"albums,omitempty"`
}

// AlbumPage 是专辑页面展示的内容。
type AlbumPage struct {
	Album  Album   `json:"album"`
	Tracks []Track `json:"tracks,omitempty"`
}

// Account 是在音源中登录的账户。
type Account struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ImageURL string `json:"imageUrl,omitempty"`
}

// SearchKind 是搜索的类型。
type SearchKind string

const (
	SearchTracks    SearchKind = "tracks"
	SearchAlbums    SearchKind = "albums"
	SearchArtists   SearchKind = "artists"
	SearchPlaylists SearchKind = "playlists"
	SearchShows     SearchKind = "shows"
)

// SearchResult 是一页搜索结果；只有所搜索的类型会被填充。
type SearchResult struct {
	Tracks    []Track    `json:"tracks,omitempty"`
	Albums    []Album    `json:"albums,omitempty"`
	Artists   []Artist   `json:"artists,omitempty"`
	Playlists []Playlist `json:"playlists,omitempty"`
	Shows     []Show     `json:"shows,omitempty"`
	More      bool       `json:"more,omitempty"` // 还有下一页
}

// Len 返回该页中的条目总数。
func (r *SearchResult) Len() int {
	return len(r.Tracks) + len(r.Albums) + len(r.Artists) + len(r.Playlists) + len(r.Shows)
}

// Page 是一页曲目。
type Page struct {
	Tracks []Track `json:"tracks,omitempty"`
	More   bool    `json:"more,omitempty"`
}

// AlbumList 是一页专辑。
type AlbumList struct {
	Albums []Album `json:"albums,omitempty"`
	More   bool    `json:"more,omitempty"`
}

// Show 是播客节目，其单集为曲目。
type Show struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	ImageURL     string `json:"imageUrl,omitempty"`
	Description  string `json:"description,omitempty"`
	Publisher    string `json:"publisher,omitempty"`
	EpisodeCount int    `json:"episodeCount,omitempty"`
	Subscribed   bool   `json:"subscribed,omitempty"`
}

// ShowPage 是一个节目及其一页单集。
type ShowPage struct {
	Show     Show    `json:"show"`
	Episodes []Track `json:"episodes,omitempty"`
	More     bool    `json:"more,omitempty"`
}

// Station 是无限电台：持续播放 StationNext 返回的曲目。
type Station struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// Comment 是听众对某曲目的评论。
type Comment struct {
	ID        string `json:"id"`
	Author    string `json:"author"`
	AvatarURL string `json:"avatarUrl,omitempty"`
	Text      string `json:"text"`
	Time      int64  `json:"time,omitempty"` // 自 1970 年起的毫秒数
	Likes     int    `json:"likes,omitempty"`
	Liked     bool   `json:"liked,omitempty"`
}

// CommentPage 是曲目的一页评论。
type CommentPage struct {
	Comments []Comment `json:"comments,omitempty"`
	Total    int       `json:"total,omitempty"` // 所有页的评论总数（若音源提供）
	More     bool      `json:"more,omitempty"`
}

// ProgressiveHome 可在辅助资源完成前发布已可用的首页。publish 同步调用，
// 发布后的对象必须保持不变；最终结果仍通过返回值交付。
type ProgressiveHome interface {
	HomeProgress(publish func(*Browse)) (*Browse, error)
}

// Browse 是音源自行组织的页面，由它选择的分区组成：包括首页，
// 以及从 Link、MorePage 或导航打开的任意页面。
type Browse struct {
	Title    string    `json:"title,omitempty"`
	Subtitle string    `json:"subtitle,omitempty"`
	Sections []Section `json:"sections,omitempty"`
}

// Section 是列表上方的标题。一个分区可包含多种内容，按字段顺序展示。
type Section struct {
	Title     string     `json:"title,omitempty"`
	Tracks    []Track    `json:"tracks,omitempty"`
	Albums    []Album    `json:"albums,omitempty"`
	Artists   []Artist   `json:"artists,omitempty"`
	Playlists []Playlist `json:"playlists,omitempty"`
	Shows     []Show     `json:"shows,omitempty"`
	Links     []Link     `json:"links,omitempty"`
	// MorePage 包含其余内容的 Browse 页面（若有）。
	MorePage string `json:"morePage,omitempty"`
}

// Link 用于打开另一个 Browse 页面；没有封面时用 Icon 显示入口图标。
type Link struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	ImageURL string `json:"imageUrl,omitempty"`
	Icon     string `json:"icon,omitempty"`
	Page     string `json:"page"`
}

// NavItem 是侧边栏条目：通过 Page 指向音源自定义的 Browse 页面，
// 或通过 Builtin 指向应用内置页面。
type NavItem struct {
	Title string `json:"title"`
	Page  string `json:"page,omitempty"`
	// Builtin 取值为 home、liked、savedAlbums、purchasedAlbums、stations 或 shows；
	// 音源不支持的不会显示。
	Builtin string `json:"builtin,omitempty"`
	// Icon 指定应用内置图标：home、note、album、artist、playlist、radio、
	// podcast、chart、calendar、heart、search、shoppingBag 或 star。
	Icon string `json:"icon,omitempty"`
}

// Stream 是应用自行播放的音频：音源为曲目返回地址、格式及可选的大小和响度信息。
type Stream struct {
	URL     string            `json:"url"`
	Type    string            `json:"type"` // mp3、flac、ogg、wav、m4a 或 aac
	Quality string            `json:"quality,omitempty"`
	Size    int64             `json:"size,omitempty"`
	Peak    float64           `json:"peak,omitempty"`
	Gain    float64           `json:"gain,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// Lyrics 是曲目歌词：可用简单的 LRC 格式，或用 Line 精确计时（可精确到单词）；
// 存在 Lines 时优先使用。
type Lyrics struct {
	LRC         string      `json:"lrc,omitempty"`
	Translation string      `json:"translation,omitempty"` // 同样为 LRC
	Lines       []LyricLine `json:"lines,omitempty"`
}

// LyricLine 是一行计时歌词，时间从曲目开头算起，单位毫秒。
type LyricLine struct {
	Start       int64       `json:"start"`
	End         int64       `json:"end,omitempty"`
	Text        string      `json:"text,omitempty"` // 省略时由各单词拼接而成
	Translation string      `json:"translation,omitempty"`
	Words       []LyricWord `json:"words,omitempty"`
}

// LyricWord 是歌词行中的一个单词及其演唱时间。
type LyricWord struct {
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Text  string `json:"text"`
}

// Info 是音源的自我介绍。
type Info struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Navigation 是音源激活时的侧边栏内容，按此顺序显示。为空时，
	// 侧边栏为音源支持的应用内置页面各生成一个条目。
	Navigation []NavItem `json:"navigation,omitempty"`
}

var (
	// ErrSignIn 表示听众需先登录。
	ErrSignIn = errors.New("sign in first")
	// ErrSetup 表示音源无法初始化或读写本地数据。
	ErrSetup = errors.New("the source needs setting up")
	// ErrUnavailable 表示曲目无法播放。
	ErrUnavailable = errors.New("not available")
	// ErrUnsupported 表示音源不支持该操作。
	ErrUnsupported = errors.New("not supported by this source")
)

// Fail 返回上述类型的错误，并附带音源给出的面向听众的说明
// （如需要填写或安装什么）。Reason 可取回该说明。
func Fail(kind error, reason string) error {
	if reason == "" {
		return kind
	}
	return &failure{kind, reason}
}

type failure struct {
	kind   error
	reason string
}

func (f *failure) Error() string { return f.kind.Error() + ": " + f.reason }
func (f *failure) Unwrap() error { return f.kind }

// Reason 返回音源对 err 原因的说明（若有）。
func Reason(err error) string {
	var f *failure
	if errors.As(err, &f) {
		return f.reason
	}
	return ""
}

// Qualities 是听众可向音源请求的音质等级，从低到高。
// 音源可有其他等级或没有，并按自身能力返回。
var Qualities = []string{"standard", "high", "lossless"}

// SignInPrompt 是登录期间音源要求展示的内容。
type SignInPrompt struct {
	// QR 是以二维码展示的内容，用于手机扫码登录。
	QR string `json:"qr,omitempty"`
	// Text 说明操作步骤或当前进度。
	Text string `json:"text,omitempty"`
}

// SignInPage 是应用在独立窗口中展示的登录页面，与听众的其他会话隔离；
// 适用于音源没有其他登录方式、只能通过服务网站登录的情况。
type SignInPage struct {
	// SourceID 和 Name 用于标识该窗口所属音源。
	SourceID string
	Name     string
	// URL 是登录页面地址。
	URL string
	// CookiesOf 是 Cookie 的作用域：发往该地址的请求所带的 Cookie 即为结果。
	CookiesOf string
	// Until 标明登录成功所需的 Cookie：全部出现后关闭窗口，
	// 并以 Cookie 请求头返回。
	Until []string
	// UserAgent 告知页面所用的 User-Agent，用于拒绝未知客户端的网站。
	UserAgent string
	// Context 取消时关闭登录窗口；窗口本身仍受应用设置的最长登录时间限制。
	Context context.Context
}

// Prompter 是登录期间需要展示提示的音源。
type Prompter interface {
	OnSignInPrompt(show func(SignInPrompt))
}

// Recorder 是希望获知播放记录的音源，用于其 Recent。
// 自行记录播放历史的音源（如在线服务）无需实现。
type Recorder interface {
	Played(track Track)
}

// Source 是音乐来源。除 Info 和 Can 外，其他方法都可能耗时并在主线程外调用。
// 不支持的操作返回 ErrUnsupported；Can 会事先说明，以便视图隐藏相应功能。
type Source interface {
	Info() Info
	// Can 按能力名（如 "lyrics" 或 "like"）返回音源是否支持该功能。
	// 它在主线程立即返回，不启动后台任务。
	Can(what string) bool

	SignIn() (*Account, error)
	SignOut() error
	Account() (*Account, error)

	Search(query string, kind SearchKind, offset int) (*SearchResult, error)
	// Suggest 返回正在输入的搜索可能的候选。
	Suggest(query string) ([]string, error)
	// Playlists 列出听众创建和收藏的歌单。
	Playlists() ([]Playlist, error)
	Playlist(id string) (*Playlist, error)
	Album(id string) (*AlbumPage, error)
	Artist(id string) (*ArtistPage, error)
	Liked(offset int) (*Page, error)
	Recent() ([]Track, error)

	// Home 是首页展示的内容，供音源自行组织。
	Home() (*Browse, error)
	// Browse 是音源自行组织的其他页面。
	Browse(page string) (*Browse, error)

	IsLiked(ids []string) (map[string]bool, error)
	Like(id string, on bool) error

	CreatePlaylist(name string) (*Playlist, error)
	RenamePlaylist(id, name string) error
	DeletePlaylist(id string) error
	AddToPlaylist(id string, trackIDs []string) error
	RemoveFromPlaylist(id string, trackIDs []string) error
	// MovePlaylistTrack 把 from 位置的曲目移动到 to 位置。
	MovePlaylistTrack(id string, from, to int) error

	FollowArtist(id string, on bool) error
	SaveAlbum(id string, on bool) error
	SavedAlbums(offset int) (*AlbumList, error)
	// PurchasedAlbums 列出当前账号实际购买的专辑，与收藏专辑分开分页。
	PurchasedAlbums(offset int) (*AlbumList, error)

	// Shows 列出听众订阅的播客。
	Shows() ([]Show, error)
	Show(id string, offset int) (*ShowPage, error)
	SubscribeShow(id string, on bool) error

	Stations() ([]Station, error)
	// StationNext 返回电台的后续曲目。
	StationNext(id string) ([]Track, error)

	Comments(trackID string, offset int) (*CommentPage, error)
	LikeComment(trackID, commentID string, on bool) error

	Lyrics(id string) (*Lyrics, error)

	// Stream 返回曲目的音频。
	Stream(id, quality string) (*Stream, error)
}
