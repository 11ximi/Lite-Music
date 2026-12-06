package netease

import "github.com/YisuCoder/Lite-Music/internal/music"

// 未支持的能力始终返回明确错误，不提供空成功结果。
type unsupported struct{}

func (unsupported) LikeEpisode(string, bool) error  { return music.ErrUnsupported }
func (unsupported) SavePlaylist(string, bool) error { return music.ErrUnsupported }
func (unsupported) PostComment(string, string) (*music.Comment, error) {
	return nil, music.ErrUnsupported
}
func (unsupported) RemotePlay([]string, int, int64) error    { return music.ErrUnsupported }
func (unsupported) RemotePause() error                       { return music.ErrUnsupported }
func (unsupported) RemoteResume() error                      { return music.ErrUnsupported }
func (unsupported) RemoteSeek(int64) error                   { return music.ErrUnsupported }
func (unsupported) RemoteVolume(int) error                   { return music.ErrUnsupported }
func (unsupported) RemoteState() (*music.RemoteState, error) { return nil, music.ErrUnsupported }
func (unsupported) RemoteDevices() ([]music.Device, error)   { return nil, music.ErrUnsupported }
func (unsupported) RemoteUse(string) error                   { return music.ErrUnsupported }
