package qqmusic

import (
	"strings"

	backend "github.com/waygu-music-plugin/qqmusic/internal/client"
	"github.com/waygu-music-plugin/sdk/pluginapi"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (h *Home) openNewPlaylist() {
	h.name, h.editing, h.pending, h.nameErr = "", nil, nil, ""
	h.refreshPlaylistDialog()
	h.nameOpen.Set(true)
}

func (h *Home) requestAddToPlaylist(plID int64, tr pluginapi.Track) {
	ctx := h.scope
	go func() {
		err := backend.AddToPlaylist(ctx, plID, tr.ID)
		h.postResult(ctx, func() {
			defer h.refreshPlaylistDialog()
			defer h.refreshAccount()
			if err != nil {
				h.host.Toast("加入歌单失败，请稍后再试")
				return
			}
			// The list's cached songs are now one short of what it has.
			h.mu.Lock()
			delete(h.playlists, plID)
			h.mu.Unlock()
			if h.route.Page == PagePlaylist && h.route.ID == plID {
				h.loadPlaylist(plID)
			}
			h.host.Toast("已加入歌单")
			h.host.Invalidate()
		})
	}()
}

func (h *Home) playlistMenu(m *ui.Menu, pl pluginapi.Playlist) {
	m.Item("重命名…").OnClick(func() {
		h.name, h.editing, h.pending, h.nameErr = pl.Name, &pl, nil, ""
		h.refreshPlaylistDialog()
		h.nameOpen.Set(true)
		return
	})
	m.Item("删除歌单…").OnClick(func() {
		h.confirmRemove(pl, false)
	})
}

// confirmRemove asks before deleting a made playlist or unfavouriting a
// saved one, as the reference does.
func (h *Home) confirmRemove(pl pluginapi.Playlist, saved bool) {
	h.removing, h.removeSaved = &pl, saved
	h.removeErr, h.removeBusy = "", false
	h.refreshPlaylistDialog()
	h.removeOpen.Set(true)
}

type playlistDialogStatus struct {
	nameError, removeError string
	removing               bool
}

func (h *Home) refreshPlaylistDialog() {
	if h.playlistDialogStatus != nil {
		h.playlistDialogStatus.Set(playlistDialogStatus{h.nameErr, h.removeErr, h.removeBusy})
	}
}

func playlistDialogFrame(backdrop, panel ui.Element, key string, width float32) {
	backdrop.Style(s.Background(s.RGBA(0, 0, 0, .35)))
	panel.Key(key).Style(s.Width(width), s.Padding(24), s.Radius(18), s.Gap(14),
		s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: 24, Blur: 60, Spread: -12, Color: s.RGBA(0, 0, 0, .4)}))
}

func (h *Home) removeDialog() {
	ui.DialogBase(h.removeOpen, func(backdrop, panel ui.Element) {
		if h.removing == nil {
			return
		}
		pl := *h.removing
		saved := h.removeSaved
		title, action, desc := "删除歌单", "删除", "删除后无法恢复，歌单里的歌曲不会被删除。"
		if saved {
			title, action, desc = "取消收藏", "取消收藏", "取消后，这个歌单会从「收藏的歌单」里移除。"
		}
		playlistDialogFrame(backdrop, panel, "qq-remove-playlist", 360)
		ui.Text(title).Style(s.FontSize(17), s.FontWeight(700))
		ui.Text("「" + pl.Name + "」").Style(s.FontSize(13.5))
		ui.Text(desc).Style(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.45))
		busy := func() bool { return h.playlistDialogStatus.Get().removing }
		ui.Show(busy, func() {
			ui.Text("正在处理…").Style(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted))
			bone(2).Style(s.Width(312), s.Height(4))
		})
		failure := func() string { return h.playlistDialogStatus.Get().removeError }
		ui.Show(func() bool { return failure() != "" }, func() {
			ui.Text(failure).Style(s.FontSize(12.5), s.TextColor(s.Palette.Accent))
		})
		ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
			actionPill("qq-remove-cancel", nil, "取消", false).OnClick(func() { h.removeOpen.Set(false) })
			actionPill("qq-remove-confirm", nil, action, true).AccessDisabled(busy).OnClick(func() { h.finishRemove(pl, saved) })
		})
	})
}

func (h *Home) finishRemove(pl pluginapi.Playlist, saved bool) {
	defer h.refreshPlaylistDialog()
	ctx := h.scope
	if h.removeBusy {
		return
	}
	h.removeBusy, h.removeErr = true, ""
	go func() {
		var err error
		if saved {
			err = backend.UnfavoritePlaylist(ctx, pl.ID)
		} else {
			err = backend.DeletePlaylist(ctx, pl.ID)
		}
		h.postResult(ctx, func() {
			defer h.refreshPlaylistDialog()
			defer h.refreshAccount()
			h.removeBusy = false
			if err != nil {
				h.removeErr = "操作失败，请稍后再试"
				h.host.Invalidate()
				return
			}
			h.removeOpen.Set(false)
			lists := h.state.Playlists()
			out := lists[:0]
			for _, item := range lists {
				if item.ID != pl.ID {
					out = append(out, item)
				}
			}
			h.state.SetPlaylists(out)
			h.mu.Lock()
			delete(h.playlists, pl.ID)
			h.mu.Unlock()
			if h.route.Page == PagePlaylist && h.route.ID == pl.ID {
				h.Open(Route{Page: PageHome})
			}
			if saved {
				h.host.Toast("已取消收藏")
			} else {
				h.host.Toast("已删除歌单")
			}
			h.host.Invalidate()
		})
	}()
}

func (h *Home) playlistDialog() {
	ui.DialogBase(h.nameOpen, func(backdrop, panel ui.Element) {
		playlistDialogFrame(backdrop, panel, "qq-playlist-name", 340)
		title := "新建歌单"
		if h.editing != nil {
			title = "重命名歌单"
		}
		ui.Text(title).Style(s.FontSize(17), s.FontWeight(700))
		name := ui.NewSignal(h.name)
		submit := func() { h.name = name.Get(); h.savePlaylistName() }
		input := ui.TextInput(name).Placeholder("歌单名称").OnSubmit(submit)
		input.Element.Key("qq-playlist-name-input").Label("歌单名称").Style(s.FontSize(14)).AutoFocus()
		failure := func() string { return h.playlistDialogStatus.Get().nameError }
		ui.Show(func() bool { return failure() != "" }, func() {
			ui.Text(failure).Style(s.FontSize(12.5), s.TextColor(s.Palette.Accent))
		})
		ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
			actionPill("qq-playlist-name-cancel", nil, "取消", false).OnClick(func() { h.nameOpen.Set(false) })
			actionPill("qq-playlist-name-save", nil, "保存", true).OnClick(submit)
		})
	})
}

func (h *Home) savePlaylistName() {
	defer h.refreshPlaylistDialog()
	ctx := h.scope
	name := strings.TrimSpace(h.name)
	if name == "" {
		h.nameErr = "请输入歌单名称"
		return
	}
	h.nameErr = ""
	if h.editing != nil {
		pl := *h.editing
		go func() {
			err := backend.RenamePlaylist(ctx, pl.ID, name)
			h.postResult(ctx, func() {
				defer h.refreshPlaylistDialog()
				defer h.refreshAccount()
				if err != nil {
					h.nameErr = "重命名失败，请稍后再试"
					h.host.Invalidate()
					return
				}
				lists := h.state.Playlists()
				for i := range lists {
					if lists[i].ID == pl.ID {
						lists[i].Name = name
					}
				}
				h.state.SetPlaylists(lists)
				h.nameOpen.Set(false)
				h.host.Invalidate()
			})
		}()
		return
	}
	pending := h.pending
	go func() {
		pl, err := backend.CreatePlaylist(ctx, name)
		if err == nil && len(pending) > 0 {
			ids := make([]int64, len(pending))
			for i := range pending {
				ids[i] = pending[i].ID
			}
			err = backend.AddToPlaylist(ctx, pl.ID, ids...)
		}
		h.postResult(ctx, func() {
			defer h.refreshPlaylistDialog()
			defer h.refreshAccount()
			if err != nil || pl == nil {
				h.nameErr = "新建歌单失败，请稍后再试"
				h.host.Invalidate()
				return
			}
			lists := h.state.Playlists()
			h.state.SetPlaylists(append([]pluginapi.Playlist{playlist(*pl)}, lists...))
			h.nameOpen.Set(false)
			h.host.Invalidate()
		})
	}()
}
