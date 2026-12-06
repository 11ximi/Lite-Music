package soda

import (
	"context"
	"net/url"
	"strings"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

func image(value any) string {
	text := str(value)
	if m := obj(value); m != nil {
		bases := rows(m["urls"])
		if len(bases) > 0 {
			text = str(bases[0])
		} else {
			text = str(m["url"])
		}
		uri := str(m["uri"])
		if m["need_complete_url"] != true && uri != "" && !strings.Contains(text, uri) {
			text += uri
		}
		if prefix := str(m["template_prefix"]); prefix != "" && !strings.Contains(text, "~tplv-") {
			text += "~" + prefix + "-image.image"
		}
	}
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return ""
	}
	return text
}
func song(t object) music.Track {
	a := obj(t["album"])
	track := music.Track{ID: str(t["id"]), Source: ID, Name: str(first(t["name"], i18n.T("Untitled Track"))), Duration: number(first(t["duration"], t["duration_ms"])),
		Album: music.Album{ID: str(a["id"]), Name: str(a["name"]), ImageURL: image(a["url_cover"])}}
	for _, row := range rows(t["artists"]) {
		a := obj(row)
		track.Artists = append(track.Artists, music.Artist{ID: str(a["id"]), Name: str(first(a["name"], a["simple_display_name"])), ImageURL: image(a["url_avatar"])})
	}
	return track
}
func collection(p object) music.Playlist {
	return music.Playlist{ID: str(p["id"]), Name: str(first(p["title"], p["name"], i18n.T("Playlist"))),
		ImageURL: image(first(p["url_cover"], p["cover"])), Description: str(first(p["description"], p["desc"])),
		Owner: str(obj(p["owner"])["nickname"]), TrackCount: int(number(p["count_tracks"]))}
}
func resourceTrack(r object) object {
	e := obj(r["entity"])
	return obj(first(obj(e["track_wrapper"])["track"], e["track"], r["track"]))
}
func resourcePlaylist(r object) object {
	return obj(first(obj(r["entity"])["playlist"], r["playlist"]))
}
func appendPlaylists(out []music.Playlist, resources []any, seen map[string]bool) []music.Playlist {
	for _, row := range resources {
		p := resourcePlaylist(obj(row))
		id := str(p["id"])
		if validID(id) && !seen[id] {
			seen[id] = true
			out = append(out, collection(p))
		}
	}
	return out
}
func (s *Source) recommendations(ctx context.Context) ([]music.Playlist, error) {
	data, err := s.api(ctx, "/luna/discover/mix", object{"count": 8})
	if err != nil {
		return nil, err
	}
	var result []music.Playlist
	seen := map[string]bool{}
	for _, block := range rows(data["inner_block"]) {
		result = appendPlaylists(result, rows(obj(block)["resources"]), seen)
	}
	if len(result) == 0 {
		return nil, unavailable(i18n.T("Soda Music returned no featured playlists"))
	}
	return result, nil
}
func (s *Source) categories(ctx context.Context) (music.Section, error) {
	data, err := s.api(ctx, "/luna/discover", object{})
	result := music.Section{Title: i18n.T("Styles & Scenes")}
	if err != nil {
		return result, err
	}
	seen, seenPlaylists := map[string]bool{}, map[string]bool{}
	for _, b := range rows(data["blocks"]) {
		for _, v := range rows(obj(b)["inner_block"]) {
			inner := obj(v)
			result.Playlists = appendPlaylists(result.Playlists, rows(inner["resources"]), seenPlaylists)
			for _, row := range rows(inner["resources"]) {
				r := obj(row)
				if str(r["type"]) != "radio" {
					continue
				}
				radio, style := obj(obj(r["entity"])["radio"]), obj(r["style"])
				id := str(first(radio["radio_id"], r["resource_id"]))
				if !validID(id) || seen[id] {
					continue
				}
				seen[id] = true
				cover := first(radio["url_cover"])
				if covers := rows(style["cover_url_list"]); len(covers) > 0 {
					cover = covers[0]
				}
				result.Links = append(result.Links, music.Link{Title: str(first(radio["radio_name"], style["title"], inner["title"], i18n.T("Music Category"))), Subtitle: str(style["desc"]), ImageURL: image(cover), Page: "radio:" + id})
			}
		}
	}
	if len(result.Links)+len(result.Playlists) == 0 {
		return result, unavailable(i18n.T("Soda Music returned no categories"))
	}
	return result, nil
}
func (s *Source) Home() (*music.Browse, error) {
	ctx := s.operation()
	playlists, playlistErr := s.recommendations(ctx)
	categories, categoryErr := s.categories(ctx)
	if ctx.Err() != nil {
		return nil, unavailable(i18n.T("The Soda Music request was canceled"))
	}
	if playlistErr != nil && categoryErr != nil {
		return nil, playlistErr
	}
	featured := music.Section{Title: i18n.T("Featured Playlists"), MorePage: "recommended"}
	if playlistErr == nil {
		featured.Playlists = playlists[:min(5, len(playlists))]
	}
	categories.Title = i18n.T("Styles & Scenes")
	categories.MorePage = "categories"
	categories.Links = categories.Links[:min(5, len(categories.Links))]
	categories.Playlists = categories.Playlists[:min(5, len(categories.Playlists))]
	return &music.Browse{Title: i18n.T("Soda Music"), Sections: []music.Section{featured, categories}}, nil
}
func (s *Source) Browse(page string) (*music.Browse, error) {
	ctx := s.operation()
	switch page {
	case "recommended":
		p, err := s.recommendations(ctx)
		if err != nil {
			return nil, err
		}
		return &music.Browse{Title: i18n.T("Featured Playlists"), Sections: []music.Section{{Playlists: p}}}, nil
	case "categories":
		section, err := s.categories(ctx)
		if err != nil {
			return nil, err
		}
		return &music.Browse{Title: i18n.T("Styles & Scenes"), Sections: []music.Section{section}}, nil
	}
	if !strings.HasPrefix(page, "radio:") {
		return nil, notSupported()
	}
	id := strings.TrimPrefix(page, "radio:")
	if err := checkID(id); err != nil {
		return nil, err
	}
	section, err := s.categories(ctx)
	if err != nil {
		return nil, err
	}
	var category *music.Link
	for _, link := range section.Links {
		if link.Page == page {
			copy := link
			category = &copy
			break
		}
	}
	if category == nil {
		return nil, unavailable(i18n.T("This public music category was not found"))
	}
	data, err := s.api(ctx, "/luna/feed/radio/tracks", object{"radio_id": id, "count": 30, "cursor": ""})
	if err != nil {
		return nil, err
	}
	result := music.Section{}
	seen := map[string]bool{}
	for _, item := range rows(data["items"]) {
		t := resourceTrack(obj(item))
		id := str(t["id"])
		if validID(id) && !seen[id] {
			seen[id] = true
			result.Tracks = append(result.Tracks, song(t))
		}
	}
	result.Playlists = appendPlaylists(nil, rows(data["items"]), map[string]bool{})
	if len(result.Tracks)+len(result.Playlists) == 0 {
		return nil, unavailable(i18n.T("This category has no public music available"))
	}
	return &music.Browse{Title: category.Title, Subtitle: category.Subtitle, Sections: []music.Section{result}}, nil
}
func (s *Source) Playlist(id string) (*music.Playlist, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	ctx := s.operation()
	var result *music.Playlist
	var tracks []music.Track
	seen, cursors := map[string]bool{}, map[string]bool{}
	cursor := ""
	for page := 0; page < 10; page++ {
		params := object{"playlist_id": id, "count": 50}
		if cursor != "" {
			params["cursor"] = cursor
		}
		data, err := s.api(ctx, "/luna/playlist/detail", params)
		if err != nil {
			return nil, err
		}
		if p := obj(data["playlist"]); result == nil && str(p["id"]) == id {
			converted := collection(p)
			result = &converted
		}
		previous := len(tracks)
		for _, item := range rows(data["media_resources"]) {
			t := resourceTrack(obj(item))
			trackID := str(t["id"])
			if validID(trackID) && !seen[trackID] {
				seen[trackID] = true
				tracks = append(tracks, song(t))
			}
		}
		cursor = str(data["next_cursor"])
		if cursor == "" || cursor == "0" || cursors[cursor] || len(tracks) == previous || data["has_more"] == false {
			break
		}
		if !validID(cursor) {
			return nil, unavailable(i18n.T("Invalid Soda Music page cursor"))
		}
		cursors[cursor] = true
	}
	if result == nil {
		return nil, unavailable(i18n.T("This public playlist was not found"))
	}
	result.Tracks = tracks
	result.TrackCount = len(tracks)
	return result, nil
}

func (s *Source) detail(ctx context.Context, id string) (object, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	data, err := s.api(ctx, "/luna/h5/seo_track?track_id="+url.QueryEscape(id)+"&device_platform=web", nil)
	if err != nil {
		return nil, err
	}
	// Some public responses omit track metadata; reject an explicit mismatch.
	track := obj(first(data["track"], obj(data["seo_track"])["track"]))
	if returned := str(track["id"]); returned != "" && returned != id {
		return nil, unavailable(i18n.T("Soda Music returned a different track"))
	}
	return data, nil
}
