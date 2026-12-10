package netease

import (
	"errors"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// PurchasedAlbums 读取购买记录，不能用收藏接口或普通专辑的付费标记代替。
func (s *Source) PurchasedAlbums(offset int) (*music.AlbumList, error) {
	if err := checkOffset(offset); err != nil {
		return nil, err
	}
	b, err := s.api("/api/digitalAlbum/purchased", object{"offset": offset, "limit": pageSize, "total": true}, requestOptions{auth: true})
	if err != nil {
		return nil, err
	}
	items, ok := b["paidAlbums"].([]any)
	if !ok {
		return nil, errors.New(i18n.T("NetEase returned invalid data"))
	}
	albums := make([]music.Album, 0, len(items))
	for _, item := range items {
		raw := obj(item)
		al := music.Album{ID: str(raw["albumId"]), Name: str(raw["albumName"]), ImageURL: image(raw["cover"]), Artists: convert(raw["artists"], artistOf)}
		if !validID(al.ID) || al.Name == "" {
			return nil, errors.New(i18n.T("NetEase returned invalid data"))
		}
		albums = append(albums, al)
	}
	more := len(albums) >= pageSize
	if total, ok := b["total"]; ok {
		more = int64(offset)+int64(len(albums)) < number(total)
	}
	return &music.AlbumList{Albums: albums, More: len(albums) > 0 && more}, nil
}
