package qqmusic

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/pluginapi/paging"
)

func (h *Home) renderTracks(l *trackList, view TrackView) {
	if l == nil || l.At == nil {
		h.centered("找不到这个列表", nil)
		return
	}
	l.At(0)
	ready := h.watchHero(view.Cover)
	ui.DynamicOn(l.viewStatus, func(status paging.ViewStatus) {
		switch {
		case status.Failed:
			h.centered("加载失败，请稍后重试", l.Retry)
		case status.Total < 0:
			h.platformTrackSkeleton(view)
		case status.Total == 0:
			h.centered("这里还没有歌曲", nil)
		default:
			ui.Show(ready, func() { h.renderTrackRows(l, status.Total, view) }, func() { h.platformTrackSkeleton(view) })
		}
	})
}

func (h *Home) renderTrackRows(l *trackList, total int, view TrackView) {
	play := view.OnPlay
	if play == nil {
		play = func(int) {}
	}
	var footer []func()
	if view.Footer != nil {
		footer = append(footer, view.Footer)
	}
	h.trackRowsProviderOptions(total, l, play, true, trackRowsOptions{
		Menu: view.Menu, Liked: view.Liked, Favorite: view.Favorite, ShowAlbum: view.ShowAlbum,
	}, func() {
		if view.Header != nil {
			view.Header()
		} else {
			h.listHeading(view.Title, view.Sub)
		}
	}, footer...)
}

func (h *Home) watchHero(url string) func() bool {
	if url == "" {
		return func() bool { return true }
	}
	art := pluginapi.ArtworkView(h.host, url, 636)
	fallback := ui.NewSignal(false)
	stop := ui.Current().After(450*time.Millisecond, func() { fallback.Set(true) })
	ui.OnCleanup(stop)
	return func() bool { return fallback.Get() || art() != nil }
}

func (h *Home) trackRow(i int, tr *pluginapi.Track, view TrackView) {
	c := ui.Current()

	wide := func() bool { return c.Size().Get().Width-sidebarWidth > 820 }
	if tr == nil {
		h.pendingTrackRow(i, wide, true, view.ShowAlbum)
		return
	}
	play := view.OnPlay
	if play == nil {
		play = func(int) {}
	}
	h.providerTrackRow(i, tr, 0, wide, true, trackRowsOptions{
		Menu: view.Menu, Liked: view.Liked, Favorite: view.Favorite, ShowAlbum: view.ShowAlbum,
	}, play)
}

func rowIndices(rows int) []int {
	indices := make([]int, rows)
	for i := range indices {
		indices[i] = i
	}
	return indices
}

func (h *Home) pageList(key string, scroll *ui.ScrollState, rows int, row func(int)) *ui.ListElement[int, int] {
	top, bottom := h.insets()
	if scroll == nil {
		scroll = ui.NewScrollState()
	}
	list := ui.List(rowIndices(rows), func(i int) int { return i }, func(i int, _ ui.ListRow) {
		ui.Column().Children(func() { row(i) })
	})
	list.Key(key).Style(s.Grow(1), s.Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12)).
		ScrollbarInsets(s.Pad(top, 0, bottom, 0)).TrackScroll(scroll)
	h.followScrollEdges(scroll)
	return list
}

func (h *Home) trackRowsProviderOptions(total int, pager *trackList, play func(int), covers bool, options trackRowsOptions, header func(), footer ...func()) {
	c := ui.Current()
	// A song's menu can take it out of the playlist it is listed in.
	var pid int64
	if h.route.Page == PagePlaylist {
		pid = h.route.ID
	}

	wide := func() bool { return c.Size().Get().Width-sidebarWidth > 820 }
	top, bottom := h.insets()
	rows := total + 1 + len(footer)

	list := ui.List(rowIndices(rows), func(i int) int { return i }, func(i int, _ ui.ListRow) {
		if i == 0 {
			ui.Column().Children(func() {
				header()
			})
			return
		}
		if i > total {
			footer[i-total-1]()
			return
		}
		i--
		updated := pager.watchPage(i)
		ui.DynamicOn(updated, func(uint64) {
			item := pager.peek(i)
			if item == nil {
				h.pendingTrackRow(i, wide, covers, options.ShowAlbum)
				return
			}
			tr := *item
			h.providerTrackRow(i, &tr, pid, wide, covers, options, play)
		})
	})
	list.Key(h.route).Style(s.Grow(1), s.Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12)).
		ScrollbarInsets(s.Pad(top, 0, bottom, 0)).TrackScroll(h.trackScroll)
	h.followScrollEdges(h.trackScroll)
}

func (h *Home) providerTrackRow(i int, tr *pluginapi.Track, pid int64, wide func() bool, covers bool, options trackRowsOptions, play func(int)) {
	c := ui.Current()
	p := paletteFor(c.Theme())
	playing := func() bool {
		current := h.currentTrack()
		return current != nil && current.ID == tr.ID
	}
	row := ui.ButtonBase().Key(tr.ID).Style(s.Height(54), s.Padding(0, 12, 0, 12), s.Gap(14), s.Radius(10), s.Align(s.Center)).FocusRing(false).Label(tr.Name)
	if options.Menu != nil {
		row.ContextMenu(func(m *ui.Menu) { options.Menu(m, tr, pid) })
	}

	hovered := ui.NewSignal(false)
	row.OnHover(hovered.Set)
	bg := ui.AnimateColorTo(func() s.Color {
		switch {
		case playing():
			return p.accent.Alpha(.09)
		case hovered.Get():
			return p.hover
		default:
			return s.Transparent
		}
	}, ui.Animation{Duration: 100 * time.Millisecond})
	row.Style(s.Background(bg.Get))
	if !tr.Playable() {

		row.Style(ui.LiveOpacity(0.42))
	}
	row.Children(func() {
		ui.Box().Style(s.Width(26), s.Align(s.Center), s.Justify(s.Center)).Children(func() {

			ui.Show(playing, h.nowPlayingBars, func() {
				ui.Show(func() bool { return hovered.Get() && tr.Playable() }, func() {
					ui.Icon(iconPlaySolid).Style(s.Width(13), s.Height(13), s.TextColor(p.text))
				}, func() {
					ui.Textf("%d", i+1).Style(s.FontSize(13), s.FontFeatures("tnum"), s.TextColor(p.faint))
				})
			})
		})
		if covers {
			h.cover(tr.Album.PicURL, 96, 38, 6)
		}
		ui.Column().Style(s.Grow(3), s.Basis(0), s.MinWidth(0), s.Gap(3)).Children(func() {
			name := func() s.Color {
				if playing() {
					return p.accent
				}
				return p.text
			}
			ui.Spans(func() []ui.Span {
				spans := []ui.Span{{Text: tr.Name, Style: s.Of(s.FontWeight(500), s.TextColor(name()))}}
				if len(tr.Alias) > 0 {
					spans = append(spans, ui.Span{Text: "（" + tr.Alias[0] + "）", Style: s.TextColor(p.faint)})
				}
				return spans
			}).Style(s.FontSize(14), s.SingleLine(true))
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {

				if !tr.Playable() {

					ui.Text("VIP").Style(s.FontSize(9), s.FontWeight(800), s.TextColor(p.accent), s.Padding(0, 4), s.Radius(3), s.BorderWidth(1), s.BorderColor(p.accent.Alpha(0.6)))
				}
				h.artistLinks(tr, p.muted, p.text).Style(s.FontSize(12.5), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))

				if tr.Reason != "" {

					ui.Text(tr.Reason).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(p.accent), s.Padding(1, 6), s.Radius(999), s.Background(p.accent.Alpha(0.1)), s.SingleLine(true))
				}
			})
		})
		ui.Show(func() bool { return options.ShowAlbum && wide() }, func() {

			album := ui.RichText(func() {}).Style(s.Grow(2), s.Basis(0), s.MinWidth(0), s.FontSize(12.5), s.TextColor(p.muted), s.SingleLine(true))
			album.Children(func() {

				if tr.Album.ID == 0 {
					ui.Text(tr.Album.Name)
				} else {

					h.link(tr.Album.Name, p.muted, p.text, Route{Page: "album", Kind: "album", ID: tr.Album.ID})
				}
			})
		})
		// A liked song's heart shows; the others' as the pointer is on them.
		ui.Box().Style(s.Width(32), s.Height(32), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			if options.Liked != nil {
				liked := func() bool {
					h.favoritesRevision().Get()
					return h.isFavorite(tr)
				}
				ui.Show(func() bool { return liked() || hovered.Get() }, func() {
					ui.DynamicOn(liked, func(on bool) { h.sharedLikeButton(tr, on, p.muted, options.Favorite) })
				})
			}
		})

		ui.Text(clock(tr.Length())).Style(s.FontSize(12.5), s.FontFeatures("tnum"), s.TextColor(p.faint), s.Width(44), s.TextAlign(s.End))
	})

	row.OnClick(func() {
		if tr.Playable() {
			play(i)
		}
	})
}

func (h *Home) pendingTrackRow(i int, wide func() bool, covers, showAlbum bool) {

	h.platformTrackRowSkeleton(pageShimmer(), i, wide, covers, showAlbum)
}

func (h *Home) sharedLikeButton(tr *pluginapi.Track, liked bool, color s.Color, favorite func(pluginapi.Track, bool)) ui.Element {
	c := ui.Current()
	icon, label := iconHeart, "喜欢"
	if liked {
		icon, label, color = iconHeartFill, "取消喜欢", paletteFor(c.Theme()).like
	}
	b := iconButton(icon, 15, color, label)

	b.OnClick(func() {
		if favorite != nil {
			favorite(*tr, !liked)
		}
	})
	return b
}

type trackRowsOptions struct {
	Menu      func(*ui.Menu, *pluginapi.Track, int64)
	Liked     func(int64) bool
	Favorite  func(pluginapi.Track, bool)
	ShowAlbum bool
}

func (h *Home) artistLinks(tr *pluginapi.Track, color, hover s.Color, album ...bool) ui.Element {
	return ui.RichText(func() {

		for i, artist := range tr.Artists {
			if i > 0 {
				ui.Text(", ")
			}
			if artist.ID == 0 {
				ui.Text(artist.Name)
			} else {

				h.link(artist.Name, color, hover, Route{Page: "artist", Kind: "artist", ID: artist.ID})
			}
		}

		if len(album) > 0 && album[0] && tr.Album.Name != "" {
			ui.Text(" — ")
			if tr.Album.ID == 0 {
				ui.Text(tr.Album.Name)
			} else {

				h.link(tr.Album.Name, color, hover, Route{Page: "album", Kind: "album", ID: tr.Album.ID})
			}
		}
	}).Style(s.TextColor(color))
}

func (h *Home) link(text string, color, hover s.Color, route Route) {
	link := ui.Link(text, "").Style(s.TextColor(color))

	link.Style(s.Hover(s.TextColor(hover)))
	link.OnClick(func() {
		h.showRoute(route)
	})
}

func (h *Home) showRoute(route Route) {
	h.Open(route)
	h.host.ShowMain()
	h.host.Invalidate()
}
