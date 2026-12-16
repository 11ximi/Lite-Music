package app

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/player"
)

// mainThread 接收主线程任务，TestMain 持续处理；测试本身运行在其他线程。
var mainThread = make(chan func())

// onMainThread 将 fn 交给主线程，无窗口时也可执行主题等操作，避免永久等待。
func onMainThread(fn func()) {
	done := make(chan struct{})
	mainThread <- func() {
		defer close(done)
		fn()
	}
	<-done
}

// TestMain 隔离测试数据，防止写入用户目录，并在测试期间处理主线程任务。
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "lite-music-test")
	if err != nil {
		panic(err)
	}
	mygo.App.SetPath(mygo.PathUserData, dir)
	result := make(chan int)
	go func() { result <- m.Run() }()
	code := 0
	for running := true; running; {
		select {
		case fn := <-mainThread:
			fn()
		case code = <-result:
			running = false
		}
	}
	os.RemoveAll(dir)
	os.Exit(code)
}

// fakeSource 按测试配置响应，未配置的方法返回 ErrUnsupported；默认拥有全部能力，测试可删除 caps 中不需要的项。
type fakeSource struct {
	info music.Info
	caps map[string]bool

	signIn          func() (*music.Account, error)
	signOut         func() error
	account         func() (*music.Account, error)
	search          func(query string, kind music.SearchKind, offset int) (*music.SearchResult, error)
	suggest         func(query string) ([]string, error)
	playlists       func() ([]music.Playlist, error)
	playlist        func(id string) (*music.Playlist, error)
	album           func(id string) (*music.AlbumPage, error)
	artist          func(id string) (*music.ArtistPage, error)
	liked           func(offset int) (*music.Page, error)
	recent          func() ([]music.Track, error)
	home            func() (*music.Browse, error)
	browse          func(page string) (*music.Browse, error)
	isLiked         func(ids []string) (map[string]bool, error)
	like            func(id string, on bool) error
	create          func(name string) (*music.Playlist, error)
	rename          func(id, name string) error
	remove          func(id string) error
	addTo           func(id string, tracks []string) error
	removeFrom      func(id string, tracks []string) error
	move            func(id string, from, to int) error
	follow          func(id string, on bool) error
	saveAlbum       func(id string, on bool) error
	savedAlbums     func(offset int) (*music.AlbumList, error)
	purchasedAlbums func(offset int) (*music.AlbumList, error)
	shows           func() ([]music.Show, error)
	show            func(id string, offset int) (*music.ShowPage, error)
	subscribe       func(id string, on bool) error
	stations        func() ([]music.Station, error)
	stationNext     func(id string) ([]music.Track, error)
	comments        func(track string, offset int) (*music.CommentPage, error)
	likeComment     func(track, comment string, on bool) error
	lyrics          func(id string) (*music.Lyrics, error)
	stream          func(id, quality string) (*music.Stream, error)
}

func newFakeSource(id string) *fakeSource {
	s := &fakeSource{info: music.Info{ID: id, Name: id}, caps: map[string]bool{}}
	for _, name := range capabilities {
		s.caps[name] = true
	}
	return s
}

func (s *fakeSource) Info() music.Info     { return s.info }
func (s *fakeSource) Can(what string) bool { return s.caps[what] }

func (s *fakeSource) SignIn() (*music.Account, error) {
	if s.signIn == nil {
		return nil, music.ErrUnsupported
	}
	return s.signIn()
}
func (s *fakeSource) SignOut() error {
	if s.signOut == nil {
		return nil
	}
	return s.signOut()
}
func (s *fakeSource) Account() (*music.Account, error) {
	if s.account == nil {
		return nil, nil
	}
	return s.account()
}
func (s *fakeSource) Search(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
	if s.search == nil {
		return &music.SearchResult{}, nil
	}
	return s.search(query, kind, offset)
}
func (s *fakeSource) Suggest(query string) ([]string, error) {
	if s.suggest == nil {
		return nil, nil
	}
	return s.suggest(query)
}
func (s *fakeSource) Playlists() ([]music.Playlist, error) {
	if s.playlists == nil {
		return nil, nil
	}
	return s.playlists()
}
func (s *fakeSource) Playlist(id string) (*music.Playlist, error) {
	if s.playlist == nil {
		return nil, music.ErrUnsupported
	}
	return s.playlist(id)
}
func (s *fakeSource) Album(id string) (*music.AlbumPage, error) {
	if s.album == nil {
		return nil, music.ErrUnsupported
	}
	return s.album(id)
}
func (s *fakeSource) Artist(id string) (*music.ArtistPage, error) {
	if s.artist == nil {
		return nil, music.ErrUnsupported
	}
	return s.artist(id)
}
func (s *fakeSource) Liked(offset int) (*music.Page, error) {
	if s.liked == nil {
		return &music.Page{}, nil
	}
	return s.liked(offset)
}
func (s *fakeSource) Recent() ([]music.Track, error) {
	if s.recent == nil {
		return nil, nil
	}
	return s.recent()
}
func (s *fakeSource) Home() (*music.Browse, error) {
	if s.home == nil {
		return nil, nil
	}
	return s.home()
}
func (s *fakeSource) Browse(page string) (*music.Browse, error) {
	if s.browse == nil {
		return nil, music.ErrUnsupported
	}
	return s.browse(page)
}
func (s *fakeSource) IsLiked(ids []string) (map[string]bool, error) {
	if s.isLiked == nil {
		return map[string]bool{}, nil
	}
	return s.isLiked(ids)
}
func (s *fakeSource) Like(id string, on bool) error {
	if s.like == nil {
		return nil
	}
	return s.like(id, on)
}

func (s *fakeSource) CreatePlaylist(name string) (*music.Playlist, error) {
	if s.create == nil {
		return nil, music.ErrUnsupported
	}
	return s.create(name)
}
func (s *fakeSource) RenamePlaylist(id, name string) error {
	if s.rename == nil {
		return nil
	}
	return s.rename(id, name)
}
func (s *fakeSource) DeletePlaylist(id string) error {
	if s.remove == nil {
		return nil
	}
	return s.remove(id)
}
func (s *fakeSource) AddToPlaylist(id string, tracks []string) error {
	if s.addTo == nil {
		return nil
	}
	return s.addTo(id, tracks)
}
func (s *fakeSource) RemoveFromPlaylist(id string, tracks []string) error {
	if s.removeFrom == nil {
		return nil
	}
	return s.removeFrom(id, tracks)
}
func (s *fakeSource) MovePlaylistTrack(id string, from, to int) error {
	if s.move == nil {
		return nil
	}
	return s.move(id, from, to)
}

func (s *fakeSource) FollowArtist(id string, on bool) error {
	if s.follow == nil {
		return nil
	}
	return s.follow(id, on)
}
func (s *fakeSource) SaveAlbum(id string, on bool) error {
	if s.saveAlbum == nil {
		return nil
	}
	return s.saveAlbum(id, on)
}
func (s *fakeSource) SavedAlbums(offset int) (*music.AlbumList, error) {
	if s.savedAlbums == nil {
		return &music.AlbumList{}, nil
	}
	return s.savedAlbums(offset)
}
func (s *fakeSource) PurchasedAlbums(offset int) (*music.AlbumList, error) {
	if s.purchasedAlbums == nil {
		return &music.AlbumList{}, nil
	}
	return s.purchasedAlbums(offset)
}
func (s *fakeSource) Shows() ([]music.Show, error) {
	if s.shows == nil {
		return nil, nil
	}
	return s.shows()
}
func (s *fakeSource) Show(id string, offset int) (*music.ShowPage, error) {
	if s.show == nil {
		return nil, music.ErrUnsupported
	}
	return s.show(id, offset)
}
func (s *fakeSource) SubscribeShow(id string, on bool) error {
	if s.subscribe == nil {
		return nil
	}
	return s.subscribe(id, on)
}
func (s *fakeSource) Stations() ([]music.Station, error) {
	if s.stations == nil {
		return nil, nil
	}
	return s.stations()
}
func (s *fakeSource) StationNext(id string) ([]music.Track, error) {
	if s.stationNext == nil {
		return nil, music.ErrUnsupported
	}
	return s.stationNext(id)
}
func (s *fakeSource) Comments(track string, offset int) (*music.CommentPage, error) {
	if s.comments == nil {
		return &music.CommentPage{}, nil
	}
	return s.comments(track, offset)
}
func (s *fakeSource) LikeComment(track, comment string, on bool) error {
	if s.likeComment == nil {
		return nil
	}
	return s.likeComment(track, comment, on)
}

func (s *fakeSource) Lyrics(id string) (*music.Lyrics, error) {
	if s.lyrics == nil {
		return &music.Lyrics{}, nil
	}
	return s.lyrics(id)
}
func (s *fakeSource) Stream(id, quality string) (*music.Stream, error) {
	if s.stream == nil {
		return nil, music.ErrUnavailable
	}
	return s.stream(id, quality)
}

var _ music.Source = (*fakeSource)(nil)

// addFake 添加模拟音源库，并视为启动查询已完成。
func addFake(a *app, src music.Source) *library {
	lib := newLibrary(src)
	lib.started, lib.accountAsked = true, true
	a.libs = append(a.libs, lib)
	a.allLibs = append(a.allLibs, lib)
	a.modelChanged()
	return lib
}

// newTestApp 创建仅含 fake 模拟音源的应用。
func newTestApp() *app {
	a := &app{signInOver: new(atomic.Pointer[mygo.Window]), settings: defaultSettings(), lyricAt: -1, queueAt: -1}
	a.library = addFake(a, newFakeSource("fake"))
	a.route = route{page: pageHome, src: "fake"}
	a.art = newArtCache(func(func()) {})
	a.pl = player.New(func(func()) {})
	a.pl.Source = a.sourceByID
	a.pl.SetVolume(0.5)
	a.pl.Changed = func() {
		a.playChanged()
		a.modelChanged()
	}
	return a
}

// sourcesView 构建内置音源设置页，用于交互测试。
func sourcesView(t testing.TB, a *app, h int) *ui.Tester {
	t.Helper()
	a.settingsPage = "sources"
	return newTester(t, a.settingsView, 1200, float32(h))
}

// newTester 创建无窗口测试器，并在测试结束时断言没有未跟踪读取、视图内的信号写入
// 或首轮未读取信号的静态副作用，避免只运行一次的视图悄悄失去响应式更新。
func newTester(t testing.TB, view func(), w, h float32) *ui.Tester {
	t.Helper()
	return diagnoseTester(t, ui.NewTester(view, w, h))
}

// newTesterWith 与 newTester 相同，可指定明暗主题等 Tester 选项。
func newTesterWith(t testing.TB, view func(), w, h float32, o ui.TesterOptions) *ui.Tester {
	t.Helper()
	return diagnoseTester(t, ui.NewTesterWith(view, w, h, o))
}

func diagnoseTester(t testing.TB, tt *ui.Tester) *ui.Tester {
	t.Helper()
	t.Cleanup(func() {
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("untracked signal reads: %v", u)
		}
		if w := tt.OwnedWrites(); len(w) > 0 {
			t.Errorf("signal writes in view bodies: %v", w)
		}
		if e := tt.StaticEffects(); len(e) > 0 {
			t.Errorf("static effects: %v", e)
		}
	})
	return tt
}

func fake(a *app) *fakeSource { return a.libs[0].src.(*fakeSource) }

// posts 收集主线程任务，测试确认后台任务已开始后可用 runPost 执行。
func posts(a *app) chan func() {
	ch := make(chan func(), 64)
	a.postFn = func(fn func()) { ch <- fn }
	return ch
}

// runPost 等待并执行下一个主线程任务。
func runPost(t *testing.T, ch chan func()) {
	t.Helper()
	select {
	case fn := <-ch:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("nothing was posted")
	}
}

// until 持续执行任务直到条件成立，也处理任务中新投递的任务。
func until(t *testing.T, ch chan func(), cond func() bool) {
	t.Helper()
	for !cond() {
		runPost(t, ch)
	}
}

// wait 等待通道中的下一个值。
func wait[T any](t *testing.T, ch chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(2 * time.Second):
		t.Fatalf("%s wasn't asked for", what)
		panic("unreachable")
	}
}

// without 移除模拟音源的指定能力。
func without(a *app, names ...string) {
	f := fake(a)
	for _, name := range names {
		delete(f.caps, name)
	}
	a.libs[0].caps = probeCaps(f)
	a.modelChanged()
}

// song 创建带音源归属的曲目。
func song(id, name string, artists ...string) music.Track {
	tr := music.Track{ID: id, Name: name, Duration: 200000}
	for _, ar := range artists {
		tr.Artists = append(tr.Artists, music.Artist{Name: ar})
	}
	return tr
}

// saveFrame 为 MM_FRAMES 测试保存指定名称的 PNG。
func saveFrame(t *testing.T, dir, name string, img image.Image) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// settled 推进到视图静止状态，也等待尚未到达的任务。
func settled(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
}

// coverImage 创建竖直双色渐变封面。
func coverImage(from, to style.Color) *image.RGBA {
	const size = 96
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		c := from.Mix(to, float32(y)/size)
		for x := range size {
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
		}
	}
	return img
}

// giveCover 按视图请求的尺寸填入封面及其背景，模拟加载完成。
func giveCover(a *app, url string, img *image.RGBA) {
	art := &artwork{bmp: ui.NewBitmap(img), tint: dominantColor(img)}
	for _, px := range []int{80, 96, 120, 160, 240, 400, 600} {
		a.art.art[sized(url, px)] = art
	}
	bd := *art
	bd.backdrop = ui.NewBitmap(blurImage(img))
	a.art.art[sized(url, 600)+"#backdrop"] = &bd
	a.modelChanged()
}
