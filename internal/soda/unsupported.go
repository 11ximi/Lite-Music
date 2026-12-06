package soda

import (
	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

type unsupported struct{}

func notSupported() error {
	return music.Fail(music.ErrUnsupported, i18n.T("This feature is not supported by the Soda Music guest source"))
}
func (unsupported) Setting(string) string            { return "" }
func (unsupported) SetSetting(string, string) error  { return notSupported() }
func (unsupported) SignIn() (*music.Account, error)  { return nil, notSupported() }
func (unsupported) SignOut() error                   { return notSupported() }
func (unsupported) Account() (*music.Account, error) { return nil, notSupported() }
func (unsupported) Search(string, music.SearchKind, int) (*music.SearchResult, error) {
	return nil, notSupported()
}
func (unsupported) Suggest(string) ([]string, error)                   { return nil, notSupported() }
func (unsupported) Playlists() ([]music.Playlist, error)               { return nil, notSupported() }
func (unsupported) Album(string) (*music.AlbumPage, error)             { return nil, notSupported() }
func (unsupported) Artist(string) (*music.ArtistPage, error)           { return nil, notSupported() }
func (unsupported) Liked(int) (*music.Page, error)                     { return nil, notSupported() }
func (unsupported) Recent() ([]music.Track, error)                     { return nil, notSupported() }
func (unsupported) IsLiked([]string) (map[string]bool, error)          { return nil, notSupported() }
func (unsupported) Like(string, bool) error                            { return notSupported() }
func (unsupported) LikeEpisode(string, bool) error                     { return notSupported() }
func (unsupported) CreatePlaylist(string) (*music.Playlist, error)     { return nil, notSupported() }
func (unsupported) RenamePlaylist(string, string) error                { return notSupported() }
func (unsupported) DeletePlaylist(string) error                        { return notSupported() }
func (unsupported) AddToPlaylist(string, []string) error               { return notSupported() }
func (unsupported) RemoveFromPlaylist(string, []string) error          { return notSupported() }
func (unsupported) MovePlaylistTrack(string, int, int) error           { return notSupported() }
func (unsupported) SavePlaylist(string, bool) error                    { return notSupported() }
func (unsupported) FollowArtist(string, bool) error                    { return notSupported() }
func (unsupported) SaveAlbum(string, bool) error                       { return notSupported() }
func (unsupported) SavedAlbums(int) (*music.AlbumList, error)          { return nil, notSupported() }
func (unsupported) Shows() ([]music.Show, error)                       { return nil, notSupported() }
func (unsupported) Show(string, int) (*music.ShowPage, error)          { return nil, notSupported() }
func (unsupported) SubscribeShow(string, bool) error                   { return notSupported() }
func (unsupported) Stations() ([]music.Station, error)                 { return nil, notSupported() }
func (unsupported) StationNext(string) ([]music.Track, error)          { return nil, notSupported() }
func (unsupported) Comments(string, int) (*music.CommentPage, error)   { return nil, notSupported() }
func (unsupported) LikeComment(string, string, bool) error             { return notSupported() }
func (unsupported) PostComment(string, string) (*music.Comment, error) { return nil, notSupported() }
func (unsupported) RemotePlay([]string, int, int64) error              { return notSupported() }
func (unsupported) RemotePause() error                                 { return notSupported() }
func (unsupported) RemoteResume() error                                { return notSupported() }
func (unsupported) RemoteSeek(int64) error                             { return notSupported() }
func (unsupported) RemoteVolume(int) error                             { return notSupported() }
func (unsupported) RemoteState() (*music.RemoteState, error)           { return nil, notSupported() }
func (unsupported) RemoteDevices() ([]music.Device, error)             { return nil, notSupported() }
func (unsupported) RemoteUse(string) error                             { return notSupported() }
