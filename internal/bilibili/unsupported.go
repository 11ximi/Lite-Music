package bilibili

import "github.com/YisuCoder/Lite-Music/internal/music"

// Unsupported operations return an explicit error and are never advertised by Can.
type unsupported struct{}

func (unsupported) Recent() ([]music.Track, error)                 { return nil, music.ErrUnsupported }
func (unsupported) IsLiked([]string) (map[string]bool, error)      { return nil, music.ErrUnsupported }
func (unsupported) Like(string, bool) error                        { return music.ErrUnsupported }
func (unsupported) LikeEpisode(string, bool) error                 { return music.ErrUnsupported }
func (unsupported) CreatePlaylist(string) (*music.Playlist, error) { return nil, music.ErrUnsupported }
func (unsupported) RenamePlaylist(string, string) error            { return music.ErrUnsupported }
func (unsupported) DeletePlaylist(string) error                    { return music.ErrUnsupported }
func (unsupported) AddToPlaylist(string, []string) error           { return music.ErrUnsupported }
func (unsupported) RemoveFromPlaylist(string, []string) error      { return music.ErrUnsupported }
func (unsupported) MovePlaylistTrack(string, int, int) error       { return music.ErrUnsupported }
func (unsupported) SavePlaylist(string, bool) error                { return music.ErrUnsupported }
func (unsupported) FollowArtist(string, bool) error                { return music.ErrUnsupported }
func (unsupported) SaveAlbum(string, bool) error                   { return music.ErrUnsupported }
func (unsupported) SavedAlbums(int) (*music.AlbumList, error)      { return nil, music.ErrUnsupported }
func (unsupported) Shows() ([]music.Show, error)                   { return nil, music.ErrUnsupported }
func (unsupported) Show(string, int) (*music.ShowPage, error)      { return nil, music.ErrUnsupported }
func (unsupported) SubscribeShow(string, bool) error               { return music.ErrUnsupported }
func (unsupported) Stations() ([]music.Station, error)             { return nil, music.ErrUnsupported }
func (unsupported) StationNext(string) ([]music.Track, error)      { return nil, music.ErrUnsupported }
func (unsupported) PostComment(string, string) (*music.Comment, error) {
	return nil, music.ErrUnsupported
}
func (unsupported) Lyrics(string) (*music.Lyrics, error)     { return nil, music.ErrUnsupported }
func (unsupported) RemotePlay([]string, int, int64) error    { return music.ErrUnsupported }
func (unsupported) RemotePause() error                       { return music.ErrUnsupported }
func (unsupported) RemoteResume() error                      { return music.ErrUnsupported }
func (unsupported) RemoteSeek(int64) error                   { return music.ErrUnsupported }
func (unsupported) RemoteVolume(int) error                   { return music.ErrUnsupported }
func (unsupported) RemoteState() (*music.RemoteState, error) { return nil, music.ErrUnsupported }
func (unsupported) RemoteDevices() ([]music.Device, error)   { return nil, music.ErrUnsupported }
func (unsupported) RemoteUse(string) error                   { return music.ErrUnsupported }
