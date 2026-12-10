package player

import (
	"github.com/YisuCoder/Lite-Music/internal/music"
	"testing"
	"time"
)

// nothing 为播放器测试提供默认不支持的音源方法。
type nothing struct{}

func (nothing) Info() music.Info                                 { return music.Info{} }
func (nothing) Can(string) bool                                  { return false }
func (nothing) SignIn() (*music.Account, error)                  { return nil, music.ErrUnsupported }
func (nothing) SignOut() error                                   { return music.ErrUnsupported }
func (nothing) Account() (*music.Account, error)                 { return nil, nil }
func (nothing) Suggest(string) ([]string, error)                 { return nil, music.ErrUnsupported }
func (nothing) Playlists() ([]music.Playlist, error)             { return nil, music.ErrUnsupported }
func (nothing) Playlist(string) (*music.Playlist, error)         { return nil, music.ErrUnsupported }
func (nothing) Album(string) (*music.AlbumPage, error)           { return nil, music.ErrUnsupported }
func (nothing) Artist(string) (*music.ArtistPage, error)         { return nil, music.ErrUnsupported }
func (nothing) Liked(int) (*music.Page, error)                   { return nil, music.ErrUnsupported }
func (nothing) Recent() ([]music.Track, error)                   { return nil, music.ErrUnsupported }
func (nothing) Home() (*music.Browse, error)                     { return nil, music.ErrUnsupported }
func (nothing) Browse(string) (*music.Browse, error)             { return nil, music.ErrUnsupported }
func (nothing) IsLiked([]string) (map[string]bool, error)        { return nil, music.ErrUnsupported }
func (nothing) Like(string, bool) error                          { return music.ErrUnsupported }
func (nothing) CreatePlaylist(string) (*music.Playlist, error)   { return nil, music.ErrUnsupported }
func (nothing) RenamePlaylist(string, string) error              { return music.ErrUnsupported }
func (nothing) DeletePlaylist(string) error                      { return music.ErrUnsupported }
func (nothing) AddToPlaylist(string, []string) error             { return music.ErrUnsupported }
func (nothing) RemoveFromPlaylist(string, []string) error        { return music.ErrUnsupported }
func (nothing) MovePlaylistTrack(string, int, int) error         { return music.ErrUnsupported }
func (nothing) FollowArtist(string, bool) error                  { return music.ErrUnsupported }
func (nothing) SaveAlbum(string, bool) error                     { return music.ErrUnsupported }
func (nothing) SavedAlbums(int) (*music.AlbumList, error)        { return nil, music.ErrUnsupported }
func (nothing) PurchasedAlbums(int) (*music.AlbumList, error)    { return nil, music.ErrUnsupported }
func (nothing) Shows() ([]music.Show, error)                     { return nil, music.ErrUnsupported }
func (nothing) Show(string, int) (*music.ShowPage, error)        { return nil, music.ErrUnsupported }
func (nothing) SubscribeShow(string, bool) error                 { return music.ErrUnsupported }
func (nothing) Stations() ([]music.Station, error)               { return nil, music.ErrUnsupported }
func (nothing) StationNext(string) ([]music.Track, error)        { return nil, music.ErrUnsupported }
func (nothing) Comments(string, int) (*music.CommentPage, error) { return nil, music.ErrUnsupported }
func (nothing) LikeComment(string, string, bool) error           { return music.ErrUnsupported }
func (nothing) Search(string, music.SearchKind, int) (*music.SearchResult, error) {
	return nil, music.ErrUnsupported
}
func (nothing) Lyrics(string) (*music.Lyrics, error)         { return nil, music.ErrUnsupported }
func (nothing) Stream(string, string) (*music.Stream, error) { return nil, music.ErrUnsupported }

// 音源不存在时停止播放并报告错误。
func TestSourceGone(t *testing.T) {
	posted := make(chan func(), 16)
	p := New(func(fn func()) { posted <- fn })
	p.Source = func(string) music.Source { return nil }
	p.PlayQueue([]music.Track{{ID: "a", Source: "gone"}}, 0)
	deadline := time.Now().Add(2 * time.Second)
	for p.Err() == "" && time.Now().Before(deadline) {
		select {
		case fn := <-posted:
			fn()
		case <-time.After(10 * time.Millisecond):
		}
	}
	if p.Err() == "" || p.Playing() {
		t.Errorf("err %q, playing %v", p.Err(), p.Playing())
	}
}
