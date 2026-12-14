package app

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 歌单支持创建、重命名、删除、歌曲增删移动及收藏；隐藏音源不支持的操作。

type nameDialog struct {
	open   bool
	name   string
	rename string       // 重命名的歌单，空字符串表示新建
	add    *music.Track // 新建歌单时加入的歌曲
	busy   bool         // 音源正在创建歌单
}

type deleteDialog struct {
	open bool
	id   string
	name string
}

// editable 只返回可编辑的自建歌单，排除音源自动维护的歌单。
func (a *app) editable(id string) *music.Playlist {
	for i := range a.mine {
		if a.mine[i].ID == id && !a.mine[i].Fixed {
			return &a.mine[i]
		}
	}
	return nil
}

// loadMine 加载自建和收藏歌单。
func (a *app) loadMine(lib *library) {
	if !lib.can("playlists") {
		return
	}
	lib.mineAt = time.Now()
	go func() {
		lists, err := lib.src.Playlists()
		a.post(func() {
			if err != nil {
				a.problem(lib, err, T("Couldn't load your playlists"))
				return
			}
			lib.mine, lib.saved = nil, nil
			for _, pl := range lists {
				if pl.Mine {
					lib.mine = append(lib.mine, pl)
				} else {
					lib.saved = append(lib.saved, pl)
				}
			}
			a.bumpLib()
		})
	}()
}

// playlistChanged 清除变化歌单的缓存，当前可见时重载，并更新侧栏封面。
func (a *app) playlistChanged(lib *library, id string) {
	delete(lib.playlists, id)
	if a.route.page == pagePlaylist && a.route.src == lib.id && a.route.id == id {
		a.loadPlaylist(lib, id, false)
	}
	a.loadMine(lib)
}

// newPlaylist 先命名，创建后按需加入 tr；未登录则提示登录。
func (a *app) newPlaylist(tr *music.Track) {
	if a.library.signedOut() {
		a.promptSignIn(a.library)
		return
	}
	if !a.can("createPlaylist") {
		return
	}
	a.naming = nameDialog{open: true, add: tr}
	a.bumpDialog()
}

func (a *app) startRename(pl *music.Playlist) {
	a.naming = nameDialog{open: true, name: pl.Name, rename: pl.ID}
	a.bumpDialog()
}

// submitName 创建或重命名歌单；重命名先在本地生效，失败回滚。
func (a *app) submitName() {
	d := &a.naming
	name := strings.TrimSpace(d.name)
	lib := a.library
	if name == "" || d.busy {
		return
	}
	if d.rename != "" {
		id := d.rename
		d.open = false
		a.bumpDialog()
		pl := a.editable(id)
		if pl == nil || pl.Name == name {
			return
		}
		old := pl.Name
		lib.setPlaylistName(id, name)
		a.bumpLib()
		go func() {
			err := lib.src.RenamePlaylist(id, name)
			a.post(func() {
				if err != nil {
					lib.setPlaylistName(id, old)
					a.actionFailed(lib, err, T("Couldn't rename the playlist. Try again later."))
				}
			})
		}()
		return
	}
	d.busy = true
	a.bumpDialog()
	add := d.add
	go func() {
		pl, err := answered(lib.src.CreatePlaylist(name))
		a.post(func() {
			a.naming.busy = false
			if err != nil {
				a.actionFailed(lib, err, T("Couldn't create the playlist. Try again later."))
				return
			}
			a.naming.open = false
			pl.Mine = true
			lib.mine = slices.Insert(slices.Clone(lib.mine), 0, *pl)
			pl.Tracks = nil
			lib.playlists[pl.ID] = pl
			a.open(route{page: pagePlaylist, src: lib.id, id: pl.ID})
			if add != nil {
				a.addTo(lib, pl.ID, add)
			}
		})
	}()
}

func (a *app) confirmDelete(pl *music.Playlist) {
	a.deleting = deleteDialog{open: true, id: pl.ID, name: pl.Name}
	a.bumpDialog()
}

// deleteChosen 立即移除侧栏项并离开该页，音源拒绝时恢复。
func (a *app) deleteChosen() {
	id := a.deleting.id
	lib := a.library
	a.deleting.open = false
	a.bumpDialog()
	i := slices.IndexFunc(lib.mine, func(pl music.Playlist) bool { return pl.ID == id })
	if i < 0 {
		return
	}
	pl := lib.mine[i]
	lib.mine = slices.Delete(slices.Clone(lib.mine), i, i+1)
	// 移除指向已删除歌单的历史，返回上一页。
	gone := func(r route) bool { return r.page == pagePlaylist && r.src == lib.id && r.id == id }
	a.history = slices.DeleteFunc(a.history, gone)
	a.forward = slices.DeleteFunc(a.forward, gone)
	if gone(a.route) {
		r := route{page: pageHome, src: lib.id}
		if n := len(a.history); n > 0 {
			r, a.history = a.history[n-1], a.history[:n-1]
		}
		a.show(r)
	}
	a.bumpLib()
	a.syncSignals()
	go func() {
		err := lib.src.DeletePlaylist(id)
		a.post(func() {
			if err != nil {
				lib.mine = slices.Insert(slices.Clone(lib.mine), min(i, len(lib.mine)), pl)
				a.actionFailed(lib, err, T("Couldn't delete the playlist. Try again later."))
				return
			}
			delete(lib.playlists, id)
			a.showToast(T("Playlist deleted"), false)
		})
	}()
}

func (l *library) setPlaylistName(id, name string) {
	for i := range l.mine {
		if l.mine[i].ID == id {
			l.mine[i].Name = name
		}
	}
	if pl := l.playlists[id]; pl != nil {
		pl.Name = name
	}
}

// addTo 将歌曲加入用户歌单，并提示结果。
func (a *app) addTo(lib *library, pid string, tr *music.Track) {
	id := tr.ID
	go func() {
		err := lib.src.AddToPlaylist(pid, []string{id})
		a.post(func() {
			if err != nil {
				a.actionFailed(lib, err, T("Couldn't add it to the playlist. Try again later."))
				return
			}
			a.showToast(T("Added to the playlist"), false)
			a.playlistChanged(lib, pid)
		})
	}()
}

// removeFrom 立即移除歌曲，音源拒绝时恢复。
func (a *app) removeFrom(lib *library, pid string, tr *music.Track) {
	id := tr.ID
	pl := lib.playlists[pid]
	var before []music.Track
	if pl != nil {
		// 创建新列表，避免修改播放器仍使用的旧列表。
		before = pl.Tracks
		pl.Tracks = slices.DeleteFunc(slices.Clone(before), func(t music.Track) bool { return t.ID == id })
		a.bumpLib()
	}
	go func() {
		err := lib.src.RemoveFromPlaylist(pid, []string{id})
		a.post(func() {
			if err != nil {
				if pl != nil && lib.playlists[pid] == pl {
					pl.Tracks = before
				}
				a.actionFailed(lib, err, T("Couldn't remove it from the playlist. Try again later."))
				return
			}
			// 歌曲列表已正确，只需刷新可能变化的侧栏封面。
			a.loadMine(lib)
		})
	}()
}

// moveTrack 立即上下移动歌曲，音源拒绝时回滚。
func (a *app) moveTrack(lib *library, pid string, tr *music.Track, by int) {
	pl := lib.playlists[pid]
	if pl == nil {
		return
	}
	from := slices.IndexFunc(pl.Tracks, func(t music.Track) bool { return t.ID == tr.ID })
	to := from + by
	if from < 0 || to < 0 || to >= len(pl.Tracks) {
		return
	}
	before := pl.Tracks
	moved := slices.Clone(before)
	moved[from], moved[to] = moved[to], moved[from]
	pl.Tracks = moved
	a.bumpLib()
	go func() {
		err := lib.src.MovePlaylistTrack(pid, from, to)
		a.post(func() {
			if err != nil {
				if lib.playlists[pid] == pl {
					pl.Tracks = before
				}
				a.actionFailed(lib, err, T("Couldn't move the song. Try again later."))
			}
		})
	}()
}

// playlistItems 按当前歌单 pid 提供添加、移除及移动歌曲的菜单项。
func (a *app) playlistItems(m *ui.Menu, tr *music.Track, pid string) {
	lib := a.trackLib(tr)
	if lib.signedOut() || !lib.can("addToPlaylist") && pid == "" {
		return
	}
	mine := lib.playlists[pid]
	editing := pid != "" && lib == a.library && a.editable(pid) != nil
	track := *tr
	if lib.can("addToPlaylist") {
		m.Separator()
		m.Submenu(T("Add to Playlist"), func(m *ui.Menu) {
			if lib.can("createPlaylist") && lib == a.library {
				m.Item(T("New Playlist…")).OnClick(func() {
					a.newPlaylist(&track)
				})
			}
			var to []*music.Playlist
			for i := range lib.mine {
				if pl := &lib.mine[i]; pl.ID != pid && !pl.Fixed {
					to = append(to, pl)
				}
			}
			if len(to) > 0 {
				m.Separator()
			}
			for _, pl := range to {
				plID := pl.ID
				m.Item(pl.Name).OnClick(func() {
					a.addTo(lib, plID, &track)
				})
			}
		})
	}
	if !editing {
		return
	}
	if lib.can("removeFromPlaylist") {
		m.Item(T("Remove from Playlist")).OnClick(func() {
			a.removeFrom(lib, pid, &track)
		})
	}
	if lib.can("movePlaylistTrack") && mine != nil {
		at := slices.IndexFunc(mine.Tracks, func(t music.Track) bool { return t.ID == tr.ID })
		if at > 0 {
			m.Item(T("Move Up")).OnClick(func() {
				a.moveTrack(lib, pid, &track, -1)
			})
		}
		if at >= 0 && at+1 < len(mine.Tracks) {
			m.Item(T("Move Down")).OnClick(func() {
				a.moveTrack(lib, pid, &track, 1)
			})
		}
	}
}

var dialogTransition = &ui.Transition{Animation: ui.Snappy, Opacity: true, Pose: true}

func (a *app) playlistNameDialog() {
	a.ensureSignals()
	d := &a.naming
	openSig := ui.NewSignal(d.open)
	nameSig := ui.NewSignal(d.name)
	ui.Watch(func() uint64 {
		return a.sigUI.dialogRev.Get() + a.sigUI.rev.Get()
	}, func(_, _ uint64) {
		if openSig.Peek() != d.open {
			openSig.Set(d.open)
		}
		if nameSig.Peek() != d.name {
			nameSig.Set(d.name)
		}
	})
	ui.Watch(openSig.Get, func(open, prev bool) {
		if !open && prev {
			d.open = false
		}
	})
	ui.Watch(nameSig.Get, func(v, _ string) {
		d.name = v
	})
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		p := a.pal
		dl := dialogColors(p)
		backdrop.Style(
			s.Background(dl.scrim),
			s.Enter(s.Opacity(0)),
			s.Exit(s.Opacity(0)),
			ui.Animate(&ui.Transition{Animation: ui.Snappy, Opacity: true}),
		)
		panel.Key("playlist-name").Style(
			s.Width(360), s.Padding(24), s.Radius(18), s.Gap(16),
			s.Background(dl.bg), s.BorderWidth(1), s.BorderColor(dl.border),
			s.Shadow(dl.shadow),
			s.Enter(s.Opacity(0), s.Scale(0.95)),
			s.Exit(s.Opacity(0), s.Scale(0.97)),
			ui.Animate(dialogTransition),
		)
		title := T("New Playlist")
		if d.rename != "" {
			title = T("Rename Playlist")
		}
		ui.Text(title).Style(s.FontSize(17), s.FontWeight(700))
		in := ui.TextInput(nameSig).Placeholder(T("Playlist Name")).OnSubmit(func() {
			d.name = nameSig.Peek()
			a.submitName()
		})
		in.Key("name").Label(T("Playlist Name")).Style(s.FontSize(14)).AutoFocus()
		ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
			pillButton(nil, T("Cancel"), dl.cancelBg, p.text).Key("cancel-name").OnClick(func() {
				d.open = false
				openSig.Set(false)
				a.bumpDialog()
			})
			empty := func() bool { return strings.TrimSpace(nameSig.Get()) == "" }
			ui.Dynamic(func() {
				a.sigUI.dialogRev.Get()
				action := T("Create")
				if d.rename != "" {
					action = T("Save")
				}
				if d.busy {
					action = T("Creating…")
				}
				ok := pillButton(nil, action, p.accent, p.onAccent).Key("submit-name").
					Disabled(empty).
					Style(s.Opacity(func() float32 {
						if empty() {
							return 0.5
						}
						return 1
					}))
				ok.OnClick(func() {
					d.name = nameSig.Peek()
					a.submitName()
				})
			})
		})
	})
}

// deletePlaylistDialog 提醒删除不可撤销。
func (a *app) deletePlaylistDialog() {
	a.ensureSignals()
	d := &a.deleting
	openSig := ui.NewSignal(d.open)
	ui.Watch(func() uint64 {
		return a.sigUI.dialogRev.Get() + a.sigUI.rev.Get()
	}, func(_, _ uint64) {
		if openSig.Peek() != d.open {
			openSig.Set(d.open)
		}
	})
	ui.Watch(openSig.Get, func(open, prev bool) {
		if !open && prev {
			d.open = false
		}
	})
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		p := a.pal
		dl := dialogColors(p)
		backdrop.Style(
			s.Background(dl.scrim),
			s.Enter(s.Opacity(0)),
			s.Exit(s.Opacity(0)),
			ui.Animate(&ui.Transition{Animation: ui.Snappy, Opacity: true}),
		)
		panel.Key("playlist-delete").Style(
			s.Width(360), s.Padding(24), s.Radius(18), s.Gap(8),
			s.Background(dl.bg), s.BorderWidth(1), s.BorderColor(dl.border),
			s.Shadow(dl.shadow),
			s.Enter(s.Opacity(0), s.Scale(0.95)),
			s.Exit(s.Opacity(0), s.Scale(0.97)),
			ui.Animate(dialogTransition),
		)
		ui.Text(T("Delete Playlist")).Style(s.FontSize(17), s.FontWeight(700))
		ui.Text(Tf("Delete the playlist “%s”? This can't be undone.", d.name)).Style(s.FontSize(13), s.TextColor(p.muted), s.LineHeight(1.45))
		ui.Row().Style(s.Gap(10), s.Justify(s.End), s.Margin(8, 0, 0, 0)).Children(func() {
			pillButton(nil, T("Cancel"), dl.cancelBg, p.text).Key("cancel-delete").OnClick(func() {
				d.open = false
				openSig.Set(false)
				a.bumpDialog()
			})
			pillButton(nil, T("Delete"), p.accent, p.onAccent).Key("confirm-delete").OnClick(func() {
				a.deleteChosen()
			})
		})
	})
}
