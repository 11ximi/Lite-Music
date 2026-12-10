package netease

import (
	"errors"
	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"strings"
)

func (s *Source) mutation(path string, data object) error {
	_, err := s.api(path, data, requestOptions{auth: true})
	return err
}
func (s *Source) Like(id string, on bool) error {
	if err := checkID(id); err != nil {
		return err
	}
	if err := s.mutation("/api/radio/like", object{"trackId": id, "like": on, "alg": "itembased", "time": "3"}); err != nil {
		return err
	}
	s.noteLike(id, on)
	return nil
}
func (s *Source) CreatePlaylist(name string) (*music.Playlist, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New(i18n.T("Playlist name cannot be empty"))
	}
	b, err := s.api("/api/playlist/create", object{"name": name, "privacy": "0", "type": "NORMAL"}, requestOptions{auth: true})
	if err != nil {
		return nil, err
	}
	if obj(b["playlist"]) == nil {
		return nil, errors.New(i18n.T("NetEase did not return the new playlist"))
	}
	p := s.playlistOf(b["playlist"])
	p.Mine = true
	return &p, nil
}
func (s *Source) RenamePlaylist(id, name string) error {
	if err := checkID(id); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New(i18n.T("Playlist name cannot be empty"))
	}
	return s.mutation("/api/playlist/update/name", object{"id": id, "name": name})
}
func (s *Source) DeletePlaylist(id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	return s.mutation("/api/playlist/remove", object{"ids": jsonText([]string{id})})
}
func (s *Source) changeTracks(id string, ids []string, op string) error {
	if err := checkID(id); err != nil {
		return err
	}
	for _, id := range ids {
		if err := checkID(id); err != nil {
			return err
		}
	}
	if _, _, err := s.accountSnapshot(); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	return s.mutation("/api/playlist/manipulate/tracks", object{"pid": id, "trackIds": jsonText(ids), "op": op, "imme": "true"})
}
func (s *Source) AddToPlaylist(id string, ids []string) error { return s.changeTracks(id, ids, "add") }
func (s *Source) RemoveFromPlaylist(id string, ids []string) error {
	return s.changeTracks(id, ids, "del")
}
func (s *Source) MovePlaylistTrack(id string, from, to int) error {
	_, gen, err := s.accountSnapshot()
	if err != nil {
		return err
	}
	opt := requestOptions{auth: true, generation: &gen}
	raw, err := s.rawPlaylist(id, opt)
	if err != nil {
		return err
	}
	ids := convert(raw["trackIds"], func(v any) string { return str(obj(v)["id"]) })
	if from < 0 || to < 0 || from >= len(ids) || to >= len(ids) {
		return errors.New(i18n.T("Invalid track position. Please refresh the playlist"))
	}
	if from == to {
		return nil
	}
	for _, id := range ids {
		if err := checkID(id); err != nil {
			return err
		}
	}
	moved := ids[from]
	ids = append(ids[:from], ids[from+1:]...)
	ids = append(ids, "")
	copy(ids[to+1:], ids[to:])
	ids[to] = moved
	_, err = s.api("/api/playlist/manipulate/tracks", object{"pid": id, "trackIds": jsonText(ids), "op": "update"}, opt)
	return err
}
func subPath(on bool) string {
	if on {
		return "sub"
	}
	return "unsub"
}
func (s *Source) SaveAlbum(id string, on bool) error {
	if err := checkID(id); err != nil {
		return err
	}
	return s.mutation("/api/album/"+subPath(on), object{"id": id})
}
func (s *Source) FollowArtist(id string, on bool) error {
	if err := checkID(id); err != nil {
		return err
	}
	return s.mutation("/api/artist/"+subPath(on), object{"artistId": id, "artistIds": jsonText([]string{id})})
}
func (s *Source) SavedAlbums(offset int) (*music.AlbumList, error) {
	if err := checkOffset(offset); err != nil {
		return nil, err
	}
	b, err := s.api("/api/album/sublist", object{"offset": offset, "limit": pageSize, "total": true}, requestOptions{auth: true})
	if err != nil {
		return nil, err
	}
	albums := convert(b["data"], albumOf)
	for i := range albums {
		albums[i].Saved = true
	}
	more, ok := b["hasMore"].(bool)
	if !ok {
		more = len(albums) > 0 && int64(offset)+int64(len(albums)) < number(b["count"])
	}
	return &music.AlbumList{Albums: albums, More: more}, nil
}
func (*Source) Stations() ([]music.Station, error) {
	return []music.Station{{ID: "personal-fm", Name: i18n.T("Personal FM"), Description: i18n.T("Continuous recommendations for your taste. Sign-in required")}}, nil
}
func (s *Source) StationNext(id string) ([]music.Track, error) {
	if id != "personal-fm" {
		return nil, music.ErrUnavailable
	}
	b, err := s.api("/api/v1/radio/get", nil, requestOptions{auth: true})
	if err != nil {
		return nil, err
	}
	return convert(b["data"], trackOf), nil
}
func (s *Source) Shows() ([]music.Show, error) {
	_, gen, err := s.accountSnapshot()
	if err != nil {
		return nil, err
	}
	out := []music.Show{}
	for offset := 0; offset < 100000; offset += 1000 {
		b, err := s.api("/api/djradio/get/subed", object{"offset": offset, "limit": 1000, "total": true}, requestOptions{auth: true, generation: &gen})
		if err != nil {
			return nil, err
		}
		list := convert(b["djRadios"], showOf)
		for i := range list {
			list[i].Subscribed = true
		}
		out = append(out, list...)
		if !flag(b["hasMore"]) || len(list) < 1000 {
			return out, nil
		}
	}
	return nil, errors.New(i18n.T("Too many pages of NetEase podcasts"))
}
func (s *Source) Show(id string, offset int) (*music.ShowPage, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	if err := checkOffset(offset); err != nil {
		return nil, err
	}
	detail, err := s.api("/api/djradio/v2/get", object{"id": id}, requestOptions{})
	if err != nil {
		return nil, err
	}
	if obj(detail["data"]) == nil {
		return nil, music.ErrUnavailable
	}
	b, err := s.api("/api/dj/program/byradio", object{"radioId": id, "offset": offset, "limit": pageSize, "asc": false}, requestOptions{})
	if err != nil {
		return nil, err
	}
	episodes := convert(b["programs"], episodeOf)
	more, ok := b["more"].(bool)
	if !ok {
		more = len(episodes) > 0 && int64(offset)+int64(len(episodes)) < number(b["count"])
	}
	return &music.ShowPage{Show: showOf(detail["data"]), Episodes: episodes, More: more}, nil
}
func (s *Source) SubscribeShow(id string, on bool) error {
	if err := checkID(id); err != nil {
		return err
	}
	return s.mutation("/api/djradio/"+subPath(on), object{"id": id})
}
func (s *Source) Comments(id string, offset int) (*music.CommentPage, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	if err := checkOffset(offset); err != nil {
		return nil, err
	}
	b, err := s.api("/api/v1/resource/comments/R_SO_4_"+id, object{"rid": id, "offset": offset, "limit": pageSize, "beforeTime": 0}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return &music.CommentPage{Comments: convert(b["comments"], commentOf), Total: int(number(b["total"])), More: flag(b["more"])}, nil
}
func (s *Source) LikeComment(trackID, commentID string, on bool) error {
	if err := checkID(trackID); err != nil {
		return err
	}
	if err := checkID(commentID); err != nil {
		return err
	}
	action := "unlike"
	if on {
		action = "like"
	}
	return s.mutation("/api/v1/comment/"+action, object{"threadId": "R_SO_4_" + trackID, "commentId": commentID})
}
