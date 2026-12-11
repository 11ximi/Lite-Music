package qqmusic

import "github.com/YisuCoder/Lite-Music/internal/music"

// 未支持的能力始终返回明确错误，不提供空成功结果。
type unsupported struct{}

func (unsupported) Playlists() ([]music.Playlist, error)           { return nil, music.ErrUnsupported }
func (unsupported) Recent() ([]music.Track, error)                 { return nil, music.ErrUnsupported }
func (unsupported) IsLiked([]string) (map[string]bool, error)      { return nil, music.ErrUnsupported }
func (unsupported) Like(string, bool) error                        { return music.ErrUnsupported }
func (unsupported) CreatePlaylist(string) (*music.Playlist, error) { return nil, music.ErrUnsupported }
func (unsupported) RenamePlaylist(string, string) error            { return music.ErrUnsupported }
func (unsupported) DeletePlaylist(string) error                    { return music.ErrUnsupported }
func (unsupported) AddToPlaylist(string, []string) error           { return music.ErrUnsupported }
func (unsupported) RemoveFromPlaylist(string, []string) error      { return music.ErrUnsupported }
func (unsupported) MovePlaylistTrack(string, int, int) error       { return music.ErrUnsupported }
func (unsupported) FollowArtist(string, bool) error                { return music.ErrUnsupported }
func (unsupported) SaveAlbum(string, bool) error                   { return music.ErrUnsupported }
func (unsupported) SavedAlbums(int) (*music.AlbumList, error)      { return nil, music.ErrUnsupported }
func (unsupported) PurchasedAlbums(int) (*music.AlbumList, error)  { return nil, music.ErrUnsupported }
func (unsupported) Shows() ([]music.Show, error)                   { return nil, music.ErrUnsupported }
func (unsupported) Show(string, int) (*music.ShowPage, error)      { return nil, music.ErrUnsupported }
func (unsupported) SubscribeShow(string, bool) error               { return music.ErrUnsupported }
func (unsupported) Stations() ([]music.Station, error)             { return nil, music.ErrUnsupported }
func (unsupported) StationNext(string) ([]music.Track, error)      { return nil, music.ErrUnsupported }
func (unsupported) Comments(string, int) (*music.CommentPage, error) {
	return nil, music.ErrUnsupported
}
func (unsupported) LikeComment(string, string, bool) error { return music.ErrUnsupported }
