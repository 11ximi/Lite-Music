package netease

import (
	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"time"
)

func convert[T any](v any, f func(any) T) []T {
	a := rows(v)
	out := make([]T, 0, len(a))
	for _, item := range a {
		out = append(out, f(item))
	}
	return out
}
func artistOf(v any) music.Artist {
	a := obj(v)
	return music.Artist{ID: str(a["id"]), Name: str(a["name"]), ImageURL: image(first(a["picUrl"], a["img1v1Url"])), Following: flag(a["followed"])}
}
func dateOf(v any) string {
	if ms := number(v); ms > 0 {
		return time.UnixMilli(ms).UTC().Format("2006-01-02")
	}
	return ""
}
func albumOf(v any) music.Album {
	a := obj(v)
	artists := convert(a["artists"], artistOf)
	if len(artists) == 0 && a["artist"] != nil {
		artists = []music.Artist{artistOf(a["artist"])}
	}
	return music.Album{ID: str(a["id"]), Name: str(a["name"]), ImageURL: image(first(a["picUrl"], a["blurPicUrl"])), Artists: artists, Released: dateOf(a["publishTime"]), Saved: flag(a["subscribed"]) || flag(a["isSub"])}
}
func trackOf(v any) music.Track {
	a := obj(v)
	id := str(a["id"])
	name := str(a["name"])
	if name == "" {
		name = i18n.T("Unknown Song")
	}
	return music.Track{ID: id, Source: ID, Name: name, Artists: convert(first(a["ar"], a["artists"]), artistOf), Album: albumOf(first(a["al"], a["album"])), Duration: number(first(a["dt"], a["duration"])), URL: origin + "/#/song?id=" + id, Unavailable: number(obj(a["privilege"])["st"]) < 0}
}
func (s *Source) playlistOf(v any) music.Playlist {
	a := obj(v)
	creator := obj(a["creator"])
	s.mu.Lock()
	uid := ""
	if s.state.Session != nil {
		uid = s.state.Session.Account.ID
	}
	s.mu.Unlock()
	mine := uid != "" && str(first(creator["userId"], a["userId"])) == uid
	return music.Playlist{ID: str(a["id"]), Name: str(a["name"]), ImageURL: image(first(a["coverImgUrl"], a["picUrl"])), Description: str(first(a["description"], a["copywriter"])), Owner: str(creator["nickname"]), TrackCount: int(number(first(a["trackCount"], a["songCount"]))), Mine: mine, Saved: flag(a["subscribed"]), Fixed: mine && number(a["specialType"]) == 5, Tracks: convert(a["tracks"], trackOf)}
}
func showOf(v any) music.Show {
	a := obj(v)
	return music.Show{ID: str(a["id"]), Name: str(a["name"]), ImageURL: image(a["picUrl"]), Description: str(a["desc"]), Publisher: str(obj(a["dj"])["nickname"]), EpisodeCount: int(number(a["programCount"])), Subscribed: flag(a["subed"]) || flag(a["subscribed"])}
}
func episodeOf(v any) music.Track {
	p := obj(v)
	t := trackOf(p["mainSong"])
	radio := obj(p["radio"])
	if name := str(p["name"]); name != "" {
		t.Name = name
	}
	t.ShowID = str(radio["id"])
	t.Album = music.Album{Name: str(radio["name"]), ImageURL: image(first(p["coverUrl"], radio["picUrl"]))}
	t.Artists = []music.Artist{{Name: str(first(obj(p["dj"])["nickname"], radio["name"]))}}
	t.Description = str(p["description"])
	t.Published = dateOf(p["createTime"])
	t.URL = origin + "/#/program?id=" + str(p["id"])
	return t
}
func commentOf(v any) music.Comment {
	a := obj(v)
	user := obj(a["user"])
	return music.Comment{ID: str(a["commentId"]), Author: str(user["nickname"]), AvatarURL: image(user["avatarUrl"]), Text: str(a["content"]), Time: number(a["time"]), Likes: int(number(a["likedCount"])), Liked: flag(a["liked"])}
}
