package qqmusic

import (
	"context"
	"strings"
	"time"

	backend "github.com/waygu-music-plugin/qqmusic/internal/client"
	"github.com/waygu-music-plugin/sdk/pluginapi"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const suggestDelay = 220 * time.Millisecond

type suggestItem struct {
	key, name, detail, kind string
	route                   Route
}

type suggestState struct {
	query   string
	items   []suggestItem
	loading bool
	gen     uint64
	timer   *time.Timer
	cancel  context.CancelFunc
}

func (h *Home) suggestFor(q string) {
	if q == h.suggest.query {
		return
	}
	h.dismissSuggestions()
	h.suggest.query, h.suggest.loading = q, true
	ctx, cancel := context.WithCancel(h.scope)
	h.suggest.cancel = cancel
	gen := h.suggest.gen
	h.suggest.timer = time.AfterFunc(suggestDelay, func() {
		res, err := backend.SearchSuggestContext(ctx, q)
		h.postResult(ctx, func() {
			if gen != h.suggest.gen || q != h.suggest.query {
				return
			}
			h.suggest.loading = false
			if err == nil {
				h.suggest.items = suggestionList(res)
			}
			h.suggestionUpdate.Set(h.suggestionUpdate.Peek() + 1)
		})
	})
}

func (h *Home) dismissSuggestions() {
	if h.suggest.timer != nil {
		h.suggest.timer.Stop()
	}
	if h.suggest.cancel != nil {
		h.suggest.cancel()
	}
	h.suggest = suggestState{gen: h.suggest.gen + 1}
	if h.suggestionUpdate != nil {
		h.suggestionUpdate.Set(h.suggestionUpdate.Peek() + 1)
	}
}

func suggestionList(res backend.Suggestions) []suggestItem {
	byKind := map[string][]suggestItem{}
	for _, t := range res.Songs {
		byKind["songs"] = append(byKind["songs"], suggestItem{
			key: "song:" + t.MID, name: t.Name, detail: t.ArtistNames(), kind: "单曲",
			route: Route{Page: PageSearch, Query: t.Name},
		})
	}
	for _, ar := range res.Artists {
		byKind["artists"] = append(byKind["artists"], suggestItem{
			key: "artist:" + ar.MID, name: ar.Name, kind: "歌手",
			route: Route{Page: PageArtist, ID: ar.ID},
		})
	}
	for _, al := range res.Albums {
		byKind["albums"] = append(byKind["albums"], suggestItem{
			key: "album:" + al.MID, name: al.Name, detail: al.ArtistNames(), kind: "专辑",
			route: Route{Page: PageAlbum, ID: al.ID},
		})
	}
	for _, pl := range res.Playlists {
		byKind["playlists"] = append(byKind["playlists"], suggestItem{
			key: "playlist:" + strconvID(pl.ID), name: pl.Name, detail: pl.Creator.Nickname, kind: "歌单",
			route: Route{Page: PagePlaylist, ID: pl.ID},
		})
	}
	var out []suggestItem
	for _, kind := range append(res.Order, "songs", "artists", "albums", "playlists") {
		out = append(out, byKind[kind]...)
		delete(byKind, kind)
	}
	return out[:min(len(out), 10)]
}

func (h *Home) searchField() {
	field := ui.Row().Style(s.Height(32), s.Padding(0, 10), s.Gap(7), s.Radius(9), s.Align(s.Center), s.Margin(0, 0, 14, 0), s.BorderWidth(1))
	field.Style(s.Dynamic(func() s.Attr {
		if h.searchInput.Focused() {
			return s.Of(s.Background(s.Palette.Background), s.BorderColor(s.Palette.Accent.Alpha(.6)), s.Shadow(s.BoxShadow{Spread: 3, Color: s.Palette.Accent.Alpha(.25)}))
		}
		return s.Of(s.Background(s.Palette.Text.Alpha(.035)), s.BorderColor(s.Palette.Border))
	}))
	field.Children(func() {
		ui.Icon(iconSearch).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
		query := ui.NewSignal(h.query)
		cb := ui.ComboboxBase(query)
		cb.Input.Placeholder("搜索 QQ 音乐").OnSubmit(func() { h.submitSearch(query.Get()) })
		cb.Input.Element.Ref(&h.searchInput).Key("qq-search").Label("搜索").Style(s.FontSize(13), s.Grow(1), s.MinWidth(0))
		ui.Watch(query.Get, func(text, _ string) {
			q := strings.TrimSpace(text)
			if !cb.Input.Element.Focused() {
				return
			}
			if q == "" {
				h.dismissSuggestions()
				return
			}
			h.suggestFor(q)
		})
		ui.OnCleanup(h.dismissSuggestions)
		cb.Popup(func(panel ui.Element) {
			panel.Style(s.Width(360), s.Padding(6), s.Radius(12), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: s.RGBA(0, 0, 0, .2)}))
			option := func(key, label string, choose func()) ui.Element {
				return cb.Item(key).Key(key).Style(s.MinHeight(36), s.Padding(6, 10), s.Gap(10), s.Radius(7), s.Align(s.Center), s.Checked(s.Background(s.Palette.Text.Alpha(.06)))).Label(label).OnClick(func() {
					choose()
					query.Set(h.query)
				})
			}
			queryText := func() string { return strings.TrimSpace(query.Get()) }
			ui.DynamicOn(queryText, func(q string) {
				if q == "" {
					if h.preferences == nil {
						return
					}
					for _, past := range h.preferences.SearchHistory {
						option("history:"+past, past, func() { h.submitSearch(past) }).Children(func() {
							ui.Icon(iconSearch).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
							ui.Text(past).Style(s.FontSize(13), s.SingleLine(true), s.Grow(1))
						})
					}
					return
				}
				option("query", "搜索“"+q+"”", func() { h.submitSearch(q) }).Children(func() {
					ui.Icon(iconSearch).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
					ui.Text("搜索“"+q+"”").Style(s.FontSize(13), s.FontWeight(500), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
				})
				ui.Dynamic(func() {
					h.suggestionUpdate.Get()
					for _, item := range h.suggest.items {
						option(item.key, item.name, func() {
							if item.route.Page == PageSearch {
								h.submitSearch(item.name)
							} else {
								h.navigate(item.route)
							}
						}).Children(func() {
							ui.Text(item.name).Style(s.FontSize(13), s.FontWeight(500), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.Grow(1))
							if item.detail != "" {
								ui.Text(item.detail).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Shrink(1))
							}
							ui.Text(item.kind).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						})
					}
				})
			})
		}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 8})
	})
}

func (h *Home) submitSearch(q string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return
	}
	h.query = q
	if h.preferences != nil {
		h.preferences.SearchHistory = pluginapi.RecordSearch(h.preferences.SearchHistory, q)
		if h.savePreferences != nil {
			h.savePreferences()
		}
	}
	h.dismissSuggestions()
	h.startSearch(q)
	h.Open(Route{Page: PageSearch, Query: q})
	h.navigate(h.route)
}
