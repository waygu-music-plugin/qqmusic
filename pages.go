package qqmusic

import (
	"context"
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"
	"time"

	backend "github.com/waygu-music-plugin/qqmusic/internal/client"
	"github.com/waygu-music-plugin/sdk/desktop"
	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/pluginapi/paging"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (h *Home) columns(min float32) int {
	c := ui.Current()
	w := c.Size().Get().Width
	inner := w - 232 - 80
	return max(2, int((float32(inner)+20)/(min+20)))
}

func (h *Home) homePage() {
	type status struct {
		loading bool
		message string
	}
	ui.DynamicOn(func() status {
		h.homeUpdate.Get()
		if len(h.featured) != 0 || len(h.charts) != 0 {
			return status{}
		}
		if h.homeLoading {
			return status{loading: true}
		}
		if h.homeErr != nil {
			return status{message: backend.LoginErrorMessage(h.homeErr)}
		}
		return status{}
	}, func(state status) {
		switch {
		case state.loading:
			h.platformTrackSkeleton(TrackView{})
		case state.message != "":
			h.message(state.message, h.loadHome)
		default:
			h.homeRecommendations()
		}
	})
}

type homeRow struct {
	kind  homeRowKind
	shelf int
}

type homeRowKind uint8

const (
	homeGreeting homeRowKind = iota
	homeDaily
	homeSignIn
	homeShelfPlaceholder
	homeShelf
	homeRecommended
	homeFeatured
)

func (h *Home) homeRecommendations() {
	rows := func() []homeRow {
		h.homeUpdate.Get()
		h.shelfUpdate.Get()
		list := make([]homeRow, 0, len(h.shelves)+5)
		list = append(list, homeRow{kind: homeGreeting})
		if len(h.daily) > 0 {
			list = append(list, homeRow{kind: homeDaily})
		}
		if h.state.Profile() == nil {
			list = append(list, homeRow{kind: homeSignIn})
		} else if len(h.shelves) == 0 && (h.shelfLoading.Get() || h.homeLoading) {
			list = append(list, homeRow{kind: homeShelfPlaceholder})
		}
		for i := range h.shelves {
			list = append(list, homeRow{kind: homeShelf, shelf: i})
		}
		if len(h.rec) > 0 {
			list = append(list, homeRow{kind: homeRecommended})
		}
		return append(list, homeRow{kind: homeFeatured})
	}
	top, bottom := h.insets()
	scroll := h.listState()
	list := ui.List(rows, func(row homeRow) homeRow { return row }, func(row homeRow, _ ui.ListRow) {
		ui.Column().Children(func() { h.homeRecommendationRow(row) })
	})
	list.Key("qq-home").Style(style.Grow(1), style.Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12)).
		ScrollbarInsets(style.Pad(top, 0, bottom, 0)).TrackScroll(scroll)
	h.followScrollEdges(scroll)
}

func (h *Home) homeRecommendationRow(row homeRow) {
	open := func(id int64) { h.Open(Route{Page: PagePlaylist, ID: id}) }
	switch row.kind {
	case homeGreeting:
		h.homeHeading()
	case homeDaily:
		ui.Dynamic(func() { h.homeUpdate.Get(); h.dailyCard() })
	case homeSignIn:
		ui.Row().Style(style.Margin(28, 0, 0, 0), style.Align(style.Center), style.Gap(12)).Children(func() {
			ui.Text("歌曲推荐").Style(style.FontSize(19), style.FontWeight(700), style.Grow(1))
			actionPill("qq-shelves-login", iconUser, "登录查看推荐", false).OnClick(h.openLogin)
		})
	case homeShelfPlaceholder:
		ui.Dynamic(h.shelfSkeleton)
	case homeShelf:
		ui.Dynamic(func() {
			h.homeUpdate.Get()
			h.shelfUpdate.Get()
			if row.shelf < len(h.shelves) {
				h.shelfSection(h.shelves[row.shelf])
			}
		})
	case homeRecommended:
		ui.Dynamic(func() {
			h.homeUpdate.Get()
			rec := h.rec[:min(len(h.rec), h.columns(168)*2)]
			h.section("今日为你推荐", rec, open)
		})
	case homeFeatured:
		ui.Dynamic(func() { h.homeUpdate.Get(); h.section("精选歌单", h.featured, open) })
	}
}

func (h *Home) homeHeading() {
	now := time.Now()
	hello := func() string {
		h.homeUpdate.Get()
		if p := h.state.Profile(); p != nil {
			return greeting(now) + "，" + p.Nickname
		}
		return greeting(now)
	}
	ui.Row().Style(style.Align(style.Center), style.Gap(16), style.Margin(0, 0, 18, 0)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text(strconv.Itoa(int(now.Month()))+"月"+strconv.Itoa(now.Day())+"日 "+weekday(now)).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			ui.Text(hello).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.SingleLine(true))
		})
		ui.Show(func() bool { h.homeUpdate.Get(); return h.state.Profile() != nil }, func() {
			ui.DynamicOn(h.shelfLoading.Get, func(loading bool) {
				label := "换一批"
				if loading {
					label = "更新中…"
				}
				actionPill("qq-home-refresh", iconReload, label, false).Disabled(loading).OnClick(h.loadShelves)
			})
		})
	})
}

func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return "夜深了"
	case h < 11:
		return "早上好"
	case h < 13:
		return "中午好"
	case h < 18:
		return "下午好"
	default:
		return "晚上好"
	}
}

func weekday(now time.Time) string {
	return [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[now.Weekday()]
}

var loadRecommendedSongShelves = backend.RecommendedSongShelves

// loadShelves replaces the song recommendations, leaving the rest of Home
// as it is.
func (h *Home) loadShelves() {
	ctx := h.scope
	if h.shelfLoading.Peek() || h.state.Profile() == nil {
		return
	}
	h.shelfLoading.Set(true)
	go func() {
		shelves, err := loadRecommendedSongShelves(ctx)
		h.postResult(ctx, func() {
			h.shelfLoading.Set(false)
			if err == nil {
				h.shelves = shelves
				h.shelfPagers = nil
				h.refreshShelves()
			} else {
				h.host.Toast("歌曲推荐加载失败，请稍后再试")
			}
		})
	}()
}

// shelfSkeleton stands in for the song shelves while they load.
func (h *Home) shelfSkeleton() {
	ui.Text("歌曲推荐").Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Margin(28, 0, 0, 12))
	cols := min(3, max(1, h.columns(240)))
	ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(16), style.GapY(4)).Children(func() {
		for i := 0; i < cols*2; i++ {
			ui.Row().Style(style.Height(76), style.Padding(6), style.Gap(10), style.Align(style.Center)).Children(func() {
				bone(6).Style(style.Width(48), style.Height(48))
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(5)).Children(func() {
					bone(4).Style(style.Width(120), style.Height(12))
					bone(4).Style(style.Width(80), style.Height(10))
				})
			})
		}
	})
}

func (h *Home) shelfSection(shelf backend.SongShelf) {
	if h.shelfPagers == nil {
		h.shelfPagers = map[string]*songShelfPager{}
	}
	pager := h.shelfPagers[shelf.Title]
	if pager == nil {
		pager = &songShelfPager{}
		h.shelfPagers[shelf.Title] = pager
	}
	cols := min(3, max(1, h.columns(240)))
	pager.layout(len(shelf.Tracks), cols*2)
	section := ui.Column().Style(style.Gap(0))
	section.OnScroll(pager.scroll)
	if pager.pages() > 1 {
		section.OnShortcut(0, ui.KeyLeft, func() {
			pager.move(-1)
		}).OnShortcut(0, ui.KeyRight, func() {
			pager.move(1)
		})
	}
	section.Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Margin(34, 0, 10, 0), style.Gap(6)).Children(func() {
			ui.Text(shelf.Title).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Grow(1))
			actionPill("qq-shelf-play-"+shelf.Title, iconPlay, "播放", false).OnClick(func() {
				h.play(tracks(shelf.Tracks), pager.start())
			})
			prev := ui.ButtonBase().Key("qq-shelf-prev").Style(style.Width(28), style.Height(28), style.Radius(8), style.Align(style.Center), style.Justify(style.Center)).Label("上一组歌曲").AccessDisabled(func() bool { return pager.readPage() <= 0 })
			prev.Children(func() { ui.Icon(iconBack).Style(style.Width(14), style.Height(14)) })
			prev.OnClick(func() {
				pager.move(-1)
			})
			next := ui.ButtonBase().Key("qq-shelf-next").Style(style.Width(28), style.Height(28), style.Radius(8), style.Align(style.Center), style.Justify(style.Center)).Label("下一组歌曲").AccessDisabled(func() bool { return pager.readPage() >= pager.pages()-1 })
			next.Children(func() { ui.Icon(iconForward).Style(style.Width(14), style.Height(14)) })
			next.OnClick(func() {
				pager.move(1)
			})
		})
		if len(shelf.Tracks) == 0 {
			ui.Text("暂无内容").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			return
		}
		ui.DynamicOn(pager.readPage, func(int) {
			start, end := pager.start(), min(pager.start()+pager.size, len(shelf.Tracks))
			ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(16), style.GapY(4)).Children(func() {
				for i := start; i < end; i++ {
					tr := track(shelf.Tracks[i])
					h.shelfRow(shelf, tr, i)
				}
			})
		})
	})
}

// shelfRow is one song of a shelf: its cover plays it, with the current
// song marked, and a heart collects it.
func (h *Home) shelfRow(shelf backend.SongShelf, tr pluginapi.Track, i int) {
	row := ui.Row().Key("qq-shelf-"+shelf.Title+"-"+strconv.FormatInt(tr.ID, 10)).Style(style.Height(76), style.Padding(6), style.Gap(4), style.Radius(8), style.Align(style.Center))
	row.ContextMenu(func(m *ui.Menu) { h.trackMenu(m, &tr, 0) })
	hovered := ui.NewSignal(false)
	current := func() bool { cur := h.currentTrack(); return cur != nil && cur.ID == tr.ID }
	row.OnHover(hovered.Set).Style(style.Background(func() style.Color {
		if current() {
			return h.pal.accent.Alpha(.10)
		}
		if hovered.Get() {
			return h.pal.text.Alpha(.04)
		}
		return style.Transparent
	}))
	row.Children(func() {
		b := ui.ButtonBase().Key("song").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(10), style.Align(style.Center)).FocusRing(false).Label(tr.Name)
		b.Children(func() {
			ui.Box().Style(style.Width(48), style.Height(48), style.Radius(6)).Children(func() {
				h.coverAtSize(tr.Album.PicURL, 48, 6)
				ui.Show(func() bool { return hovered.Get() || current() }, func() {
					ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), style.Background(style.RGBA(0, 0, 0, 0.32))).PassThrough(true).Children(func() {
						ui.Icon(iconPlay).Style(style.Width(15), style.Height(15), style.TextColor(style.RGBA(1, 1, 1, 1)))
					})
				})
			})
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				name := func() style.Color {
					if current() {
						return h.pal.accent
					}
					return h.pal.text
				}
				ui.Text(tr.Name).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(name), style.SingleLine(true))
				ui.Text(tr.ArtistNames()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			})
		})
		b.OnClick(func() {
			h.play(tracks(shelf.Tracks), i)
		})
		liked := func() bool { h.favoritesRevision().Get(); return h.state.Liked(tr.ID) }
		hb := ui.ButtonBase().Key("like").Style(style.Width(24), style.Height(24), style.Radius(12), style.Align(style.Center), style.Justify(style.Center)).Label("喜欢")
		hb.Children(func() {
			ui.DynamicOn(liked, func(on bool) {
				icon, color := iconHeart, style.Palette.TextMuted
				if on {
					icon, color = iconHeartFill, style.Hex("#e5484d")
				}
				ui.Icon(icon).Style(style.Width(14), style.Height(14), style.TextColor(color))
			})
		})
		hb.OnClick(func() {
			h.favorite(tr, !liked())
		})
	})
}

// currentTrack reports what plays when it belongs to QQ Music.
func (h *Home) currentTrack() *pluginapi.Track {
	p := h.host.Playback()
	if p == nil {
		return nil
	}
	tr := p.Current()
	if tr == nil || tr.Source != Source {
		return nil
	}
	return tr
}

func (h *Home) dailyCard() {
	c := ui.Current()
	if len(h.daily) == 0 {
		return
	}
	songs := h.daily
	now := time.Now()
	url := songs[0].Album.PicURL
	white := style.RGB(255, 255, 255)
	card := ui.ButtonBase().Key("qq-daily").Style(style.Height(212), style.Radius(24), style.TextColor(white)).FocusRing(false).Label("每日推荐")
	art := pluginapi.DecodedArtworkView(h.host, url, 600, true, card)
	fallbackDeep, fallbackRich, fallbackGlow := style.RGB(26, 28, 32), style.RGB(48, 52, 58), style.RGB(126, 168, 146)
	colors := ui.NewMemo(func() [3]style.Color {
		if deep, rich, glow, ok := artworkColors(art()); ok {
			return [3]style.Color{deep, rich, glow}
		}
		return [3]style.Color{fallbackDeep, fallbackRich, fallbackGlow}
	})
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	deep := ui.AnimateColorTo(func() style.Color { return colors.Get()[0] }, fade)
	rich := ui.AnimateColorTo(func() style.Color { return colors.Get()[1] }, fade)
	glow := ui.AnimateColorTo(func() style.Color { return colors.Get()[2] }, fade)
	still := c.Preferences().ReduceMotion
	hovered := ui.NewSignal(false)
	card.OnHover(hovered.Set)
	ours := h.dailyCurrent
	playing := func() bool { return ours() && h.dailyActuallyPlaying() }
	sweep := ui.AnimateTo(func() float32 {
		if hovered.Get() && !still {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 1100 * time.Millisecond, Ease: ui.EaseInOut})
	ui.Watch(hovered.Get, func(inside, _ bool) {
		if !inside {
			sweep.Jump(0)
		}
	})
	out := ui.AnimateTo(func() float32 {
		if playing() {
			return 1
		}
		if hovered.Get() {
			return .6
		}
		return 0
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: .25}})
	spinning := func() bool { return (playing() || hovered.Get()) && !still }
	inner := func() float32 { return c.Size().Get().Width - sidebarWidth - 80 }
	showStack := func() bool { return inner() >= 620 }
	showPicks := func() bool { return inner() >= 1040 }
	showDay := func() bool { return inner() >= 900 }
	card.Style(style.Background(deep.Get))
	ui.Watch(art, func(_, _ pluginapi.DecodedArtwork) { card.Repaint() })
	ui.Watch(sweep.Get, func(_, _ float32) { card.Repaint() })
	ui.Watch(spinning, func(_, _ bool) { card.Repaint() })
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		if !showStack() {
			return
		}
		angle := float32(0)
		if spinning() {
			angle = float32(float64(p.Now().UnixMilli()%360000) * .1)
			p.RepaintNext()
		}
		var blur *ui.Bitmap
		if current := art(); current != nil {
			blur = current.Blurred()
		}
		cx := r.X + r.W - 32 - 300 + 64 + 156/2 + dailyRecordOut(out.Get())
		drawDailyBackdrop(p, r, blur, deep.Get(), rich.Get(), glow.Get(), cx, angle, sweep.Get())
		if showDay() {
			day := ui.Span{Text: strconv.Itoa(now.Day()), Style: style.Of(style.FontSize(240), style.FontWeight(800), style.LetterSpacing(-12), style.FontFeatures("tnum"), style.TextColor(style.RGBA(255, 255, 255, .055)))}
			p.Clip(r, 24, func() { p.RichText(r.X+32+300, r.Y+r.H*.22, 0, day) })
		}
	})
	card.Children(func() {
		ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(0, 32), style.Gap(28), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				ui.Text(strconv.Itoa(int(now.Month()))+"月"+strconv.Itoa(now.Day())+"日 "+weekday(now)+" · "+h.dailyNote()).
					Style(style.FontSize(12), style.FontWeight(600), style.LetterSpacing(0.3), style.TextColor(style.RGBA(255, 255, 255, 0.66)), style.MaxLines(1))
				ui.Text("每日推荐").Style(style.FontSize(32), style.FontWeight(800), style.LetterSpacing(-0.8), style.LineHeight(1.15), style.TextColor(white))
				ui.Text(dailySummary(songs)).Style(style.FontSize(13), style.TextColor(style.RGBA(255, 255, 255, 0.8)), style.MaxLines(1))
				ui.Row().Style(style.Gap(10), style.Margin(12, 0, 0, 0), style.Align(style.Center)).Children(func() {
					h.dailyPlayButton(songs, ours, playing)
					if h.state.Profile() == nil {
						actionPill("qq-home-daily-login", iconUser, "登录", false).OnClick(func() {
							h.openLogin()
						})
					}
				})
			})
			ui.Show(showPicks, func() { h.dailyPicks(songs) })
			ui.Show(showStack, func() { h.dailyStack(songs, hovered.Get, out.Get, spinning) })
		})
	})
	card.OnClick(func() {
		h.Open(Route{Page: PageDaily})
	})
}

// dailySummary names the first artists of the day's songs and how many.
func dailySummary(list []pluginapi.Track) string {
	var names []string
	seen := map[string]bool{}
	for _, tr := range list {
		for _, ar := range tr.Artists {
			if ar.Name == "" || seen[ar.Name] {
				continue
			}
			seen[ar.Name] = true
			names = append(names, ar.Name)
			if len(names) == 3 {
				break
			}
		}
		if len(names) == 3 {
			break
		}
	}
	if len(names) == 0 {
		return strconv.Itoa(len(list)) + " 首"
	}
	return strings.Join(names, "、") + " 等 " + strconv.Itoa(len(list)) + " 首"
}

// dailyNote says, shortly, how the day's songs are picked.
func (h *Home) dailyNote() string {
	if h.state.Profile() == nil {
		return "登录后为你专属生成"
	}
	return "QQ 音乐每日推荐"
}

// dailyCurrent reports whether the song playing belongs to the day's list.
func (h *Home) dailyCurrent() bool {
	cur := h.currentTrack()
	if cur == nil {
		return false
	}
	for _, tr := range h.daily {
		if tr.ID == cur.ID {
			return true
		}
	}
	return false
}

// dailyActuallyPlaying reports whether the day's songs are playing now.
func (h *Home) dailyActuallyPlaying() bool {
	if p := h.host.Player(); p != nil && p.Playing() {
		return h.dailyCurrent()
	}
	return false
}

// dailyPlayButton plays the day's songs, or pauses and resumes them.
func (h *Home) dailyPlayButton(songs []pluginapi.Track, ours, playing func() bool) {
	ink := style.RGBA(24, 30, 28, 1)
	b := ui.ButtonBase().Key("qq-home-play-daily").Style(style.Height(38), style.Padding(0, 20, 0, 20), style.Radius(999), style.Gap(8), style.Align(style.Center), style.TextColor(ink), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: -6, Color: style.RGBA(0, 0, 0, 0.35)}))
	hover := ui.NewSignal(false)
	b.OnHover(hover.Set).Style(style.Background(style.RGB(255, 255, 255)), style.Hover(style.Background(style.RGB(240, 246, 242))),
		style.Pressed(style.Scale(.95)), ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Colors: true}))
	label := func() string {
		switch {
		case playing() && hover.Get():
			return "暂停播放"
		case playing():
			return "正在播放"
		case ours():
			return "继续播放"
		default:
			return "播放"
		}
	}
	b.Label(label)

	b.Children(func() {
		ui.Show(func() bool { return playing() && !hover.Get() }, func() {
			ui.Box().Style(style.Width(14), style.Height(13)).Draw(func(p *ui.Painter, r ui.Rect) {
				p.RepaintNext()
				t := float64(p.Now().UnixMilli()) / 260
				for i := 0; i < 4; i++ {
					hgt := float32(3 + 8*(0.5+0.5*math.Sin(t+float64(i)*1.7)))
					p.Fill(ui.Rect{X: r.X + float32(i)*3.5, Y: r.Y + r.H - hgt, W: 2, H: hgt}, ink, 1)
				}
			})
		}, func() {
			ui.Dynamic(func() {
				icon := iconPlay
				if playing() || ours() {
					icon = iconPause
				}
				ui.Icon(icon).Style(style.Width(14), style.Height(14), style.TextColor(ink))
			})
		})
		ui.Text(label).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(ink))
	})
	b.OnClick(func() {
		if ours() {
			if p := h.host.Player(); p != nil {
				p.TogglePlay()
			}
		} else {
			h.play(songs, 0)
		}
	})
}

// dailyPicks lists the day's first songs beside the words on wide pages.
func (h *Home) dailyPicks(songs []pluginapi.Track) {
	cur := h.currentTrack()
	ui.Column().Key("qq-daily-picks").Style(style.Width(236), style.NoShrink(true), style.Gap(2)).Children(func() {
		for i := range min(3, len(songs)) {
			i := i
			tr := songs[i]
			current := cur != nil && cur.ID == tr.ID
			row := ui.ButtonBase().Key(strconv.FormatInt(tr.ID, 10)).Style(style.Height(46), style.Gap(12), style.Padding(4, 10), style.Radius(12), style.Align(style.Center)).FocusRing(false).Label(tr.Name)
			row.Style(style.Hover(style.Background(style.RGBA(255, 255, 255, 0.10))))
			row.Children(func() {
				ui.Box().Style(style.Width(18), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					if current {
						ui.Icon(iconPause).Style(style.Width(11), style.Height(11), style.TextColor(style.RGBA(255, 255, 255, 0.9)))
					} else {
						ui.Textf("%02d", i+1).Style(style.FontSize(12), style.FontWeight(700), style.TextColor(style.RGBA(255, 255, 255, 0.45)))
					}
				})
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(1)).Children(func() {
					ui.Text(tr.Name).Style(style.FontSize(13), style.FontWeight(600), style.MaxLines(1), style.TextColor(style.RGBA(255, 255, 255, 1)))
					ui.Text(tr.ArtistNames()).Style(style.FontSize(11.5), style.MaxLines(1), style.TextColor(style.RGBA(255, 255, 255, 0.6)))
				})
			})
			row.OnClick(func() {
				if current {
					if p := h.host.Player(); p != nil {
						p.TogglePlay()
					}
				} else {
					h.play(songs, i)
				}
			})
		}
	})
}

// The daily card's measures; the stack of covers is laid out by hand.
const (
	dailySleeveSize = 156
	dailyRecordSize = 146
	dailyStackWidth = 300
	dailySleeveLeft = 64
)

func dailyRecordOut(out float32) float32 { return 30 + 46*out }

// dailyStack is the day's first cover, as a sleeve with its record out as
// far as out, the two covers after it behind, fanned under the pointer.
func (h *Home) dailyStack(songs []pluginapi.Track, fanned func() bool, out func() float32, spinning func() bool) {
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.3}}
	ui.Box().Key("qq-daily-stack").Style(style.Width(dailyStackWidth), style.Height(dailySleeveSize), style.NoShrink(true)).Children(func() {
		for i := min(2, len(songs)-1); i >= 1; i-- {
			size := float32(dailySleeveSize - 18*i)
			pose := func() style.Transform {
				if fanned() {
					return style.Transform{Rotate: -9 * float32(i), X: -10 * float32(i), Y: -2}
				}
				return style.Transform{Rotate: -5 * float32(i), Y: 2}
			}
			cov := ui.Box().Key(strconv.Itoa(i)).Style(style.Position(style.Absolute), style.Left(float32(dailySleeveLeft)-30*float32(i)), style.Top((dailySleeveSize-size)/2), style.Width(size), style.Height(size), style.Radius(10), style.Opacity(1-0.12*float32(i)), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 22, Spread: -6, Color: style.RGBA(0, 0, 0, 0.45)}))
			cov.Style(style.Pose(pose), ui.Animate(&ui.Transition{Animation: spring, Pose: true}))
			cov.Children(func() { h.coverAtSize(songs[i].Album.PicURL, size, 10) })
		}
		mid := float32(dailySleeveLeft + dailySleeveSize/2)
		record := ui.Box().Key("qq-daily-record").Style(style.Position(style.Absolute), style.Left(func() float32 { return mid + dailyRecordOut(out()) - dailyRecordSize/2 }), style.Top((dailySleeveSize-dailyRecordSize)/2), style.Width(dailyRecordSize), style.Height(dailyRecordSize), style.Radius(dailyRecordSize/2), style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 20, Spread: -4, Color: style.RGBA(0, 0, 0, 0.5)}))
		recordArt := pluginapi.ArtworkView(h.host, songs[0].Album.PicURL, 240, record)
		record.Children(func() {
			type vinyl struct {
				cover *ui.Bitmap
				spins bool
			}
			ui.DynamicOn(func() vinyl { return vinyl{recordArt(), spinning()} }, func(state vinyl) {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
					angle := float32(0)
					if state.spins {
						angle = float32(float64(p.Now().UnixMilli()%360000) * 0.1)
						p.RepaintNext()
					}
					drawDailyRecord(p, r, state.cover, angle)
				})
			})
		})
		sleeve := ui.Box().Key("qq-daily-sleeve").Style(style.Position(style.Absolute), style.Left(dailySleeveLeft), style.Top(0), style.Width(dailySleeveSize), style.Height(dailySleeveSize), style.Radius(12), style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 30, Spread: -8, Color: style.RGBA(0, 0, 0, 0.5)}))
		sleevePose := func() style.Transform {
			if fanned() {
				return style.Transform{Rotate: -2, Y: -3}
			}
			return style.Transform{}
		}
		sleeve.Style(style.Pose(sleevePose), ui.Animate(&ui.Transition{Animation: spring, Pose: true}))
		sleeve.Children(func() {
			h.coverAtSize(songs[0].Album.PicURL, dailySleeveSize, 12)
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(12), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, 0.14)), ui.GradientFill(ui.LinearGradient{Angle: 145, Stops: []ui.GradientStop{
				{Color: style.RGBA(255, 255, 255, 0.22), At: 0}, {Color: style.RGBA(255, 255, 255, 0), At: 0.42},
				{Color: style.RGBA(0, 0, 0, 0), At: 0.7}, {Color: style.RGBA(0, 0, 0, 0.18), At: 1},
			}})).PassThrough(true)

		})
	})
}

// drawDailyRecord paints a record, its grooves and label turned to angle.
func drawDailyRecord(p *ui.Painter, r ui.Rect, bmp *ui.Bitmap, angle float32) {
	d := r.W
	cx, cy := r.X+d/2, r.Y+d/2
	p.Fill(r, style.RGBA(16, 17, 19, 1), d/2)
	for i, rr := 0, d*0.21; rr < d*0.48; i, rr = i+1, rr+2.2 {
		a := float32(0.035)
		if i%3 == 0 {
			a = 0.07
		}
		p.Border(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, style.RGBA(255, 255, 255, a), 0.7, rr)
	}
	p.FillConicGradient(r, ui.ConicGradient{Angle: 20, Stops: []ui.GradientStop{
		{Color: style.RGBA(255, 255, 255, 0), At: 0}, {Color: style.RGBA(255, 255, 255, 0.13), At: 0.08}, {Color: style.RGBA(255, 255, 255, 0), At: 0.2},
		{Color: style.RGBA(255, 255, 255, 0), At: 0.5}, {Color: style.RGBA(255, 255, 255, 0.13), At: 0.58}, {Color: style.RGBA(255, 255, 255, 0), At: 0.7},
		{Color: style.RGBA(255, 255, 255, 0), At: 1},
	}}, d/2)
	p.Border(r, style.RGBA(255, 255, 255, 0.1), 1, d/2)
	lr := d * 0.18
	label := ui.Rect{X: cx - lr, Y: cy - lr, W: 2 * lr, H: 2 * lr}
	p.Fill(label, style.Hex("#30a46c"), lr)
	if bmp != nil {
		p.Clip(label, lr, func() {
			p.Transform(ui.Rotation(angle).Around(cx, cy), func() { p.Image(bmp, label, ui.Cover) })
		})
	} else {
		p.Transform(ui.Rotation(angle).Around(cx, cy), func() {
			p.Line(cx-lr*0.7, cy, cx+lr*0.7, cy, 1.5, style.RGBA(255, 255, 255, 0.35))
		})
	}

	p.Border(label, style.RGBA(0, 0, 0, 0.35), 1.5, lr)
	p.Fill(ui.Rect{X: cx - 2.5, Y: cy - 2.5, W: 5, H: 5}, style.RGBA(24, 26, 28, 1), 2.5)
}

// drawDailyBackdrop paints the day's colours, its cover blurred through them,
// and the record turning at cx.
func drawDailyBackdrop(p *ui.Painter, r ui.Rect, blurred *ui.Bitmap, deep, rich, glow style.Color, cx, angle, sweep float32) {
	cy := r.Y + r.H/2
	p.Clip(r, 24, func() {
		p.FillGradient(r, ui.LinearGradient{Angle: 100, Oklab: true, Stops: []ui.GradientStop{
			{Color: deep, At: 0.1}, {Color: rich, At: 0.85}, {Color: rich.Mix(deep, 0.3), At: 1},
		}}, 0)
		if blurred != nil {
			p.ImageRegion(blurred, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: style.RGBA(255, 255, 255, 0.28)})
		}
		p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: deep.Alpha(0.85), At: 0}, {Color: deep.Alpha(0), At: 0.6},
		}}, 0)
		p.Shadow(ui.Rect{X: cx - 60, Y: cy - 60, W: 120, H: 120}, 60, 0, 0, 140, 30, glow.Alpha(0.32))
		p.Shadow(ui.Rect{X: r.X + r.W*0.3, Y: r.Y - 80, W: r.W * 0.4, H: 40}, 20, 0, 0, 120, 0, style.RGBA(255, 255, 255, 0.08))
		const gap = 18
		off := float32(math.Round(float64(angle/360*gap*p.Scale()))) / p.Scale()
		for rr := float32(dailyRecordSize/2+6) + off; rr < r.W; rr += gap {
			a := 0.05 * (1 - (rr-dailyRecordSize/2)/(r.H*1.6))
			if a <= 0.004 {
				break
			}
			a *= min(1, (rr-dailyRecordSize/2-6)/gap)
			p.Border(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, style.RGBA(255, 255, 255, a), 1, rr)
		}
		if sweep > 0 && sweep < 1 {
			at := -0.25 + 1.5*sweep
			p.FillGradient(r, ui.LinearGradient{Angle: 110, Stops: []ui.GradientStop{
				{Color: style.RGBA(255, 255, 255, 0), At: clamp01(at - 0.12)},
				{Color: style.RGBA(255, 255, 255, 0.13*(1-sweep*0.5)), At: clamp01(at)},
				{Color: style.RGBA(255, 255, 255, 0), At: clamp01(at + 0.12)},
			}}, 0)
		}
	})
	p.Border(r, style.RGBA(255, 255, 255, 0.1), 1, 24)
}

func (h *Home) section(title string, cards []pluginapi.Playlist, open func(int64)) {
	c := ui.Current()
	ui.Text(title).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Margin(34, 0, 14, 0))
	if len(cards) == 0 {
		ui.Text("暂无内容").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		return
	}
	cols := h.columns(168)
	n := len(cards)
	w := c.Size().Get().Width
	inner := w - 232 - 80
	cardW := (inner - float32(20*(cols-1))) / float32(cols)
	ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(20), style.GapY(24)).Children(func() {
		for i := 0; i < n; i++ {
			h.playlistCard(cards[i], cardW, open)
		}
	})
}

func (h *Home) dailyPage() {
	if h.homeLoading && len(h.daily) == 0 {
		h.platformTrackSkeleton(TrackView{})
		return
	}
	if len(h.daily) == 0 {
		h.message("暂时没有推荐", h.loadHome)
		return
	}
	h.renderTracks(staticTracks(h.daily), TrackView{
		Title: "每日歌曲推荐", Sub: "每日推荐",
		OnPlay: func(i int) { h.play(h.daily, i) },

		Header: h.dailyHeader,
		Menu:   h.trackMenu, Liked: h.state.Liked, Favorite: h.favorite,
		ShowAlbum: true,
	})
}

func (h *Home) dailyHeader() {
	now := time.Now()
	url := ""
	if len(h.daily) > 0 {
		url = h.daily[0].Album.PicURL
	}
	ui.Row().Style(style.Gap(28), style.Align(style.Center), style.Padding(0, 0, 26, 0)).Children(func() {
		art := ui.Box().Key("qq-daily-art").Style(style.Width(212), style.Height(212), style.Radius(14))
		read := pluginapi.DecodedArtworkView(h.host, url, 240, true, art)
		art.Children(func() {
			ui.DynamicOn(read, func(art pluginapi.DecodedArtwork) {
				deep, rich := style.RGB(26, 28, 32), style.RGB(48, 52, 58)
				var blur *ui.Bitmap
				if art != nil && !art.Failed() {
					deep, rich, _, _ = artworkColors(art)
					blur = art.Blurred()
				}
				ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
					p.Clip(r, 14, func() {
						p.FillGradient(r, ui.LinearGradient{Angle: 160, Oklab: true, Stops: []ui.GradientStop{
							{Color: rich, At: 0}, {Color: deep, At: 1},
						}}, 0)
						if blur != nil {
							p.ImageRegion(blur, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: style.RGBA(255, 255, 255, 0.18)})
						}
						p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
							{Color: deep.Alpha(0), At: 0.3}, {Color: deep.Alpha(0.55), At: 1},
						}}, 0)
					})
				})
			})
			ui.Column().Style(style.Position(style.Absolute), style.Left(18), style.Bottom(14), style.Gap(0)).Children(func() {
				ui.Text(strconv.Itoa(now.Day())).Style(style.FontSize(72), style.FontWeight(300), style.LetterSpacing(-2), style.TextColor(style.RGBA(255, 255, 255, 1)), style.LineHeight(1))
				ui.Text(strconv.Itoa(int(now.Month()))+"月 · "+weekday(now)).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(style.RGBA(255, 255, 255, 0.82)))
			})
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			ui.Text("每日推荐").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.Accent))
			ui.Text("每日歌曲推荐").Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6))
			blurb := "登录 QQ 音乐查看每日推荐"
			if h.state.Profile() != nil {
				blurb = "根据你的音乐口味生成"
			}
			ui.Text(strconv.Itoa(len(h.daily))+" 首 · "+blurb).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			ui.Row().Style(style.Gap(10), style.Margin(8, 0, 0, 0)).Children(func() {
				actionPill("qq-daily-play", iconPlay, "播放全部", true).OnClick(func() {
					h.play(h.daily, 0)
				})
				actionPill("qq-daily-shuffle", iconShuffle, "随机播放", false).OnClick(func() {
					h.shuffle(h.daily)
				})
			})
		})
	})
}

func (h *Home) fmPage() {
	if h.state.Profile() == nil {
		h.loginPrompt()
		return
	}
	h.pageList("qq-fm", h.listState(), 2, func(i int) {
		if i == 0 {
			h.heading("电台", "无尽推荐")
			return
		}
		h.fmCard()
	})
}

const fmRadio = "fm:" + backend.FMDefault

var loadPersonalFM = backend.PersonalFM

// fmCard is the radio: what plays, large, with its own controls.
func (h *Home) fmCard() {
	playback := h.host.Playback()
	track := func() *pluginapi.Track {
		if playback != nil && playback.Radio() == fmRadio {
			return playback.Current()
		}
		return nil
	}
	ui.DynamicOn(track, h.renderFMCard)
}

func (h *Home) renderFMCard(tr *pluginapi.Track) {
	p := h.host.Playback()
	url := ""
	if tr != nil {
		url = tr.Album.PicURL
	}
	white := style.RGBA(255, 255, 255, 1)
	card := ui.Row().Key("qq-fm-card").Style(style.Height(320), style.Radius(24), style.Padding(36, 40), style.Gap(40), style.Align(style.Center), style.TextColor(white))
	read := pluginapi.DecodedArtworkView(h.host, url, 240, true, card)
	card.Children(func() {
		ui.DynamicOn(read, func(art pluginapi.DecodedArtwork) {
			deep, rich := style.Hex("#12352b"), style.Hex("#1e5a45")
			var blur *ui.Bitmap
			if art != nil && !art.Failed() {
				deep, rich, _, _ = artworkColors(art)
				blur = art.Blurred()
			}
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Clip(r, 24, func() {
					p.FillGradient(r, ui.LinearGradient{Angle: 115, Oklab: true, Stops: []ui.GradientStop{
						{Color: deep, At: 0}, {Color: rich, At: 1},
					}}, 0)
					if blur != nil {
						p.ImageRegion(blur, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: style.RGBA(255, 255, 255, 0.22)})
					}
					p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
						{Color: deep.Alpha(0.7), At: 0}, {Color: deep.Alpha(0), At: 0.7},
					}}, 0)
				})
			})
		})
		h.fmCovers(tr)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Icon(iconRadio).Style(style.Width(14), style.Height(14), style.TextColor(style.RGBA(255, 255, 255, 0.75)))
				ui.Text("电台 · 推荐").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.RGBA(255, 255, 255, 0.75)))
			})
			if tr == nil {
				ui.Text("听见更多好音乐").Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.TextColor(white))
				ui.Text("根据你的口味，一首接一首，不停推荐").Style(style.FontSize(13.5), style.TextColor(style.RGBA(255, 255, 255, 0.72)))
				ui.Row().Style(style.Margin(18, 0, 0, 0)).Children(func() {
					label := func() string {
						h.fmStartState().Get()
						if h.fmStarting {
							return "正在调频…"
						}
						return "开始收听"
					}
					b := ui.ButtonBase().Key("qq-fm-start").Style(style.Height(40), style.Padding(0, 20, 0, 20), style.Radius(999), style.Gap(8), style.Align(style.Center), style.Background(white)).FocusRing(false).Label(label).AccessDisabled(h.fmStartState().Get)
					b.Children(func() {
						ui.Icon(iconPlay).Style(style.Width(14), style.Height(14), style.TextColor(style.RGBA(18, 53, 43, 1)))
						ui.Text(label).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(style.RGBA(18, 53, 43, 1)))
					})
					b.OnClick(func() {
						h.startFM()
					})
				})
				return
			}
			ui.Text(tr.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2), style.TextColor(white))
			ui.Text(func() string {
				if p != nil {
					if p.Loading() {
						return "正在缓冲…"
					}
					if err := p.Err(); err != "" {
						return err
					}
				}
				return tr.ArtistNames()
			}).Style(style.FontSize(14), style.SingleLine(true), style.TextColor(func() style.Color {
				if p != nil {
					if p.Loading() {
						return white.Alpha(0.7)
					}
					if p.Err() != "" {
						return white
					}
				}
				return white.Alpha(0.72)
			}))
			ui.Row().Style(style.Gap(14), style.Align(style.Center), style.Margin(20, 0, 0, -8)).Children(func() {
				liked := h.state.Liked(tr.ID)
				likeIcon := iconHeart
				if liked {
					likeIcon = iconHeartFill
				}
				lb := ui.ButtonBase().Key("qq-fm-like").Style(style.Width(28), style.Height(28), style.Radius(999), style.Align(style.Center), style.Justify(style.Center)).Label("喜欢")
				lb.Children(func() {
					color := style.RGBA(255, 255, 255, 0.78)
					if liked {
						color = style.Hex("#e5484d")
					}
					ui.Icon(likeIcon).Style(style.Width(20), style.Height(20), style.TextColor(color))
				})
				lb.OnClick(func() {
					h.favorite(*tr, !liked)
				})
				pb := ui.ButtonBase().Key("qq-fm-play").Style(style.Width(56), style.Height(56), style.Align(style.Center), style.Justify(style.Center), style.Radius(999), style.Background(white)).Label("播放/暂停")
				pb.Children(func() {
					ui.Icon(func() *ui.SVG {
						if p != nil && p.Playing() {
							return iconPause
						}
						return iconPlay
					}).Style(style.Width(22), style.Height(22), style.TextColor(style.RGBA(18, 53, 43, 1)))
				})
				pb.OnClick(func() {
					if p != nil {
						p.TogglePlay()
					}
				})
				nb := ui.ButtonBase().Key("qq-fm-next").Style(style.Width(32), style.Height(32), style.Radius(999), style.Align(style.Center), style.Justify(style.Center)).Label("下一首")
				nb.Children(func() {
					ui.Icon(iconNext).Style(style.Width(20), style.Height(20), style.TextColor(style.RGBA(255, 255, 255, 0.78)))
				})
				nb.OnClick(func() {
					if p != nil {
						p.Next()
					}
				})
			})
		})
	})
}

// fmCovers stacks the cover playing over the next song's, which peeks out
// behind it, tilted, as the radio's own player shows them.
func (h *Home) fmCovers(tr *pluginapi.Track) {
	const size = 232
	ui.Box().Style(style.Width(size+36), style.Height(size), style.NoShrink(true)).Children(func() {
		p := h.host.Player()
		var next *pluginapi.Track
		if tr != nil && p != nil {
			order, at := p.PlayOrder()
			queue := p.Queue()
			if at >= 0 && at+1 < len(order) {
				if j := order[at+1]; j >= 0 && j < len(queue) && queue[j].Source == Source {
					n := queue[j]
					next = &n
				}
			}
		}
		if next != nil {
			back := ui.Box().Key("qq-fm-next-cover").Style(style.Position(style.Absolute), style.Top(16), style.Left(36), style.Width(size-32), style.Height(size-32), style.Radius(14), style.Opacity(0.55), style.Background(style.RGBA(255, 255, 255, 0.12)))
			back.Style(style.Rotate(6), style.X(14), style.Enter(style.Rotate(0), style.X(0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: .2}}, Pose: true}))
			back.Children(func() { h.coverAtSize(next.Album.PicURL, size-32, 14) })
		}
		front := ui.Box().Key("qq-fm-cover").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.Radius(16))
		if tr == nil {
			front.Style(style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(iconRadio).Style(style.Width(64), style.Height(64), style.TextColor(style.RGBA(255, 255, 255, 0.85)))
			})
			return
		}
		front.Children(func() { h.coverAtSize(tr.Album.PicURL, size, 16) })
	})
}

// startFM loads the first songs of the personal radio and starts it; the
// radio then keeps queueing more as it plays.
func (h *Home) fmStartState() *ui.Signal[bool] {
	if h.fmStatus == nil {
		h.fmStatus = ui.NewSignal(h.fmStarting)
	}
	return h.fmStatus
}
func (h *Home) setFMStarting(starting bool) {
	h.fmStarting = starting
	h.fmStartState().Set(starting)
}
func (h *Home) startFM() {
	ctx := h.scope
	p := h.host.Player()
	if p == nil || h.fmStarting {
		return
	}
	h.setFMStarting(true)
	go func() {
		list, err := loadPersonalFM(ctx, backend.FMDefault)
		h.postResult(ctx, func() {
			h.setFMStarting(false)
			if err != nil || len(list) == 0 {
				h.host.Toast("电台暂不可用，请稍后再试")
				return
			}
			first := tracks(list)
			p.PlayRadio(fmRadio, first, func(request context.Context, _ pluginapi.QueueFeedCursor, got func([]pluginapi.Track, error)) {
				go func() {
					more, err := loadPersonalFM(request, backend.FMDefault)
					h.postResult(ctx, func() {
						if request.Err() == nil {
							got(tracks(more), err)
						}
					})
				}()
			})
		})
	}()
}

func (h *Home) chartsPage() {
	if h.homeLoading && len(h.charts) == 0 {
		h.platformCardsSkeleton(CardView{})
		return
	}
	if len(h.charts) == 0 {
		h.message("暂无排行榜", h.loadHome)
		return
	}
	official := h.charts[:min(4, len(h.charts))]
	rest := h.charts[len(official):]
	var rows []func()
	rows = append(rows, func() {
		h.heading("排行榜", "每日更新")
	})
	rows = append(rows, func() {
		cols := min(4, max(2, h.columns(260)))
		ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(20)).Children(func() {
			for _, pl := range official {
				h.chartCard(pl)
			}
		})
	})
	if len(rest) > 0 {
		rows = append(rows, func() {
			h.section("全部榜单", rest, func(id int64) { h.Open(Route{Page: PagePlaylist, ID: id}) })
		})
	}
	h.pageList("qq-charts", h.listState(), len(rows), func(i int) { rows[i]() })
}

// chartCard is a ranking: its cover beside the songs leading it.
func (h *Home) chartCard(pl pluginapi.Playlist) {
	b := ui.ButtonBase().Key("qq-chart-"+strconv.FormatInt(pl.ID, 10)).Style(style.Gap(14), style.Padding(12), style.Radius(14), style.Align(style.Center)).FocusRing(false).Label(pl.Name)
	b.Style(style.Background(h.pal.text.Alpha(.03)), style.Hover(style.Background(h.pal.text.Alpha(.06))))
	b.Children(func() {
		h.coverAtSize(playlistCover(pl), 84, 9)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(5)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Text(pl.Name).Style(style.FontSize(14), style.FontWeight(700), style.SingleLine(true))
				ui.Text(pl.UpdateFreq).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			})
			for i, line := range pl.Preview {
				ui.Row().Style(style.Gap(7)).Children(func() {
					ui.Text(strconv.Itoa(i+1)).Style(style.FontSize(12), style.FontWeight(700), style.Width(10), style.TextColor(style.Palette.TextMuted))
					ui.RichText(func() {
						ui.Text(line.First).Style(style.FontWeight(500))
						ui.Text("  " + line.Second).Style(style.TextColor(style.Palette.TextMuted))
					}).Style(style.FontSize(12), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				})
			}
		})
	})
	b.OnClick(func() {
		h.Open(Route{Page: PagePlaylist, ID: pl.ID})
	})
}

func (h *Home) likedPage() {
	if h.state.Profile() == nil {
		h.loginPrompt()
		return
	}
	if h.route.Page == PageLikedAlbums {
		if !h.likedAlbumsLoaded {
			h.likedEmpty("正在加载收藏专辑…")
			h.loadLikedAlbums()
			return
		}
		if len(h.likedAlbums) == 0 {
			h.likedEmpty("暂无收藏专辑")
			return
		}
		h.renderCards(staticCards(h.likedAlbums), CardView{
			Title: "我喜欢", Count: len(h.likedAlbums), NoPlay: true,
			Header: h.likedHeader,
			OnOpen: func(id int64) { h.Open(Route{Page: PageAlbum, ID: id}) },
			Footer: func() {
				h.moreFooter(h.likedAlbumsMore, h.likedAlbumsBusy, h.moreLikedAlbums)
			},
		})
		return
	}
	if !h.likedLoaded {
		h.likedEmpty("正在加载喜欢的歌曲…")
		h.loadLiked()
		return
	}
	if h.likedErr != "" && len(h.liked) == 0 {
		h.likedRetry(h.likedErr)
		return
	}
	if len(h.liked) == 0 {
		h.likedEmpty("还没有喜欢的歌曲")
		return
	}
	h.renderTracks(staticTracks(h.liked), TrackView{
		Title:  "我喜欢",
		OnPlay: func(i int) { h.play(h.liked, i) },

		Header: h.likedHeader,
		Menu:   h.trackMenu, Liked: h.state.Liked, Favorite: h.favorite,
		ShowAlbum: true,
	})
}

func (h *Home) likedHeader() {
	albums := h.route.Page == PageLikedAlbums
	cover := ""
	if len(h.liked) > 0 {
		cover = h.liked[0].Album.PicURL
	} else if len(h.likedAlbums) > 0 {
		cover = playlistCover(h.likedAlbums[0])
	}
	meta := strconv.Itoa(len(h.liked)) + " 首单曲"
	if albums {
		meta = strconv.Itoa(len(h.likedAlbums)) + " 张专辑"
	}
	ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 8, 0)).Children(func() {
		h.coverFrame(cover, 212, 14)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			ui.Text("收藏").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.Accent))
			ui.Text("我喜欢").Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6))
			ui.Text(meta).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			ui.Row().Style(style.Gap(10), style.Margin(10, 0, 0, 0), style.Align(style.Center)).Children(func() {
				if albums {
					actionPill("qq-liked-refresh", iconReload, "刷新", false).OnClick(func() {
						h.likedAlbumsLoaded = false
						h.refreshPage()
						h.loadLikedAlbums()
					})
					return
				}
				b := actionPill("qq-liked-play", iconPlay, "播放", true)
				if len(h.liked) == 0 {
					b.Disabled(true)
				}
				b.OnClick(func() {
					h.play(h.liked, 0)
				})
				sb := actionPill("qq-liked-shuffle", iconShuffle, "随机播放", false)
				if len(h.liked) == 0 {
					sb.Disabled(true)
				}
				sb.OnClick(func() {
					h.shuffle(h.liked)
				})
			})
		})
	})
	ui.Row().Style(style.Margin(28, 0, 18, 0)).Children(func() {
		at := 0
		if albums {
			at = 1
		}
		selected := ui.NewSignal(at)
		desktop.Segmented(selected, "单曲", "专辑").OnChange(func() {
			at := selected.Get()
			if at == 1 {
				h.Open(Route{Page: PageLikedAlbums})
			} else {
				h.Open(Route{Page: PageLiked})
			}
		})
	})
}

// likedRetry keeps the header and tabs above a failed load, with a retry.
func (h *Home) likedRetry(msg string) {
	h.pageList("qq-liked-empty", h.listState(), 2, func(i int) {
		if i == 0 {
			h.likedHeader()
			return
		}
		ui.Column().Style(style.Justify(style.Center), style.Align(style.Center), style.Margin(40, 0, 40, 0), style.Gap(12)).Children(func() {
			ui.Text(msg).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			actionPill("qq-liked-retry", iconReload, "重试", false).OnClick(func() {
				h.likedErr, h.likedLoaded, h.likedLoading = "", false, false
				h.loadLiked()
			})
		})
	})
}

// likedEmpty keeps the header and tabs above an empty list.
func (h *Home) likedEmpty(msg string) {
	h.pageList("qq-liked-empty", h.listState(), 2, func(i int) {
		if i == 0 {
			h.likedHeader()
			return
		}
		ui.Row().Style(style.Justify(style.Center), style.Margin(64, 0, 64, 0)).Children(func() {
			ui.Text(msg).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		})
	})
}

// coverFrame is a collection's artwork with the shadow the reference gives it.
func (h *Home) coverFrame(url string, size, radius float32) {
	box := ui.Box().Style(style.Width(size), style.Height(size), style.Radius(radius), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: style.RGBA(0, 0, 0, 0.35)}))
	box.Children(func() { h.coverAtSize(url, size, radius) })
}

func (h *Home) purchasedPage() {
	if h.state.Profile() == nil {
		h.loginPrompt()
		return
	}
	empty := len(h.purchasedSongs) == 0 && len(h.purchasedAlbums) == 0
	if h.purchasedLoading && !h.purchasedLoaded && empty {
		h.platformTrackSkeleton(TrackView{})
		return
	}
	if h.purchasedErr != nil && !h.purchasedLoaded && empty {
		h.message("加载失败，请稍后重试", h.loadPurchased)
		return
	}
	// The tabs live in the page header so an empty tab still keeps the way
	// back to the other one.
	if h.purchasedTab == 1 {
		if len(h.purchasedSongs) == 0 {
			h.purchasedEmpty("暂无已购单曲")
			return
		}
		h.renderTracks(staticTracks(h.purchasedSongs), TrackView{
			Title: "已购音乐", Sub: "QQ 音乐",
			OnPlay: func(i int) { h.play(h.purchasedSongs, i) },

			Header: h.purchasedHeader,
			Menu:   h.trackMenu, Liked: h.state.Liked, Favorite: h.favorite,
			ShowAlbum: true,
			Footer: func() {
				h.moreFooter(h.purchasedSongsMore, h.purchasedMoreBusy, func() { h.morePurchased(false) })
			},
		})
		return
	}
	if h.purchasedTab == 0 {
		if len(h.purchasedAlbums) == 0 {
			h.purchasedEmpty("暂无已购专辑")
			return
		}
		h.renderCards(staticCards(h.purchasedAlbums), CardView{
			Title: "已购音乐", Count: len(h.purchasedAlbums), NoPlay: true,
			Header: h.purchasedHeader,
			OnOpen: func(id int64) { h.Open(Route{Page: PageAlbum, ID: id}) },
			Footer: func() {
				h.moreFooter(h.purchasedAlbumsMore, h.purchasedMoreBusy, func() { h.morePurchased(true) })
			},
		})
		return
	}
}

func (h *Home) purchasedHeader() {
	h.heading("已购音乐", "")
	ui.Row().Style(style.Align(style.Center), style.Gap(12), style.Margin(0, 0, 18, 0)).Children(func() {
		at := h.purchasedTab
		selected := ui.NewSignal(at)
		desktop.Segmented(selected, "专辑", "单曲").OnChange(func() {
			at := selected.Get()
			h.purchasedTab = at
			h.refreshPage()
		})
		ui.Box().Style(style.Grow(1))
		if len(h.purchasedSongs) > 0 {
			actionPill("qq-purchased-play", iconPlay, "播放", true).OnClick(func() {
				h.play(h.purchasedSongs, 0)
			})
		}
		actionPill("qq-purchased-refresh", iconReload, "刷新", false).OnClick(func() {
			h.refreshPurchased()
		})
	})
}

// moreFooter is the foot of a page that loads more, or says there is no more.
func (h *Home) moreFooter(more, busy bool, load func()) {
	if !more {
		ui.Text("没有更多了").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		return
	}
	label := "加载更多"
	if busy {
		label = "正在加载…"
	}
	b := actionPill("qq-more", iconReload, label, false)
	if busy {
		b.Disabled(true)
	}
	b.OnClick(func() {
		load()
	})
}

// purchasedEmpty keeps the header and tabs above an empty result instead of
// handing zero rows to the track and card lists.
func (h *Home) purchasedEmpty(msg string) {
	h.pageList("qq-purchased-empty", h.listState(), 2, func(i int) {
		if i == 0 {
			h.purchasedHeader()
			return
		}
		ui.Row().Style(style.Justify(style.Center), style.Margin(64, 0, 64, 0)).Children(func() {
			ui.Text(msg).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		})
	})
}

func (h *Home) playlistPage() {
	h.mu.Lock()
	p := h.playlists[h.route.ID]
	h.mu.Unlock()
	if p == nil || p.loading {
		h.platformTrackSkeleton(TrackView{})
		return
	}
	if p.err != nil {
		h.message("加载失败，请稍后重试", func() {
			h.mu.Lock()
			delete(h.playlists, h.route.ID)
			h.mu.Unlock()
			h.loadPlaylist(h.route.ID)
		})
		return
	}
	pl := p.pl
	h.renderTracks(staticTracks(pl.Tracks), TrackView{
		Title: pl.Name, Sub: "歌单", Cover: pl.Cover(),
		OnPlay: func(i int) { h.play(pl.Tracks, i) },

		Header: func() { h.playlistHeader(pl) },
		Menu:   h.trackMenu, Liked: h.state.Liked, Favorite: h.favorite,
		ShowAlbum: true,
	})
}

func (h *Home) playlistHeader(pl pluginapi.Playlist) {
	ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {
		h.coverAtSize(playlistCover(pl), 212, 14)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			kind := "歌单"
			if pl.UpdateFreq != "" {
				kind = "榜单 · " + pl.UpdateFreq
			}
			ui.Text(kind).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.Accent))
			ui.Text(pl.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
			var meta []string
			if pl.Creator.Nickname != "" {
				meta = append(meta, pl.Creator.Nickname)
			}
			meta = append(meta, strconv.Itoa(len(pl.Tracks))+" 首")
			if pl.PlayCount > 0 {
				meta = append(meta, plays(pl.PlayCount)+" 次播放")
			}
			ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			h.description(pl.Description)
			ui.Row().Style(style.Gap(10), style.Margin(10, 0, 0, 0), style.Align(style.Center)).Children(func() {
				actionPill("qq-list-play", iconPlay, "播放", true).OnClick(func() {
					h.play(pl.Tracks, 0)
				})
				actionPill("qq-list-shuffle", iconShuffle, "随机播放", false).OnClick(func() {
					h.shuffle(pl.Tracks)
				})
				h.playlistMore(pl)
			})
		})
	})
}

// playlistMore offers the actions the account has on this list: renaming or
// deleting the ones it made, unfavouriting the ones it saved.
func (h *Home) playlistMore(pl pluginapi.Playlist) {
	if backend.OwnedPlaylist(pl.ID) {
		h.moreButton("qq-list-more", func(m *ui.Menu) { h.playlistMenu(m, pl) })
		return
	}
	for _, item := range h.state.Playlists() {
		if item.ID == pl.ID {
			h.moreButton("qq-list-more", func(m *ui.Menu) {
				m.Item("取消收藏…").OnClick(func() {
					h.unfavoritePlaylist(pl)
				})
			})
			return
		}
	}
}

func (h *Home) unfavoritePlaylist(pl pluginapi.Playlist) {
	h.confirmRemove(pl, true)
}

// removeFromPlaylist takes a song out of one the account made.
func (h *Home) removeFromPlaylist(pid, trackID int64) {
	ctx := h.scope
	go func() {
		err := backend.RemoveFromPlaylist(ctx, pid, trackID)
		h.postResult(ctx, func() {
			if err != nil {
				h.host.Toast("移出歌单失败，请稍后再试")
				return
			}
			h.mu.Lock()
			if p := h.playlists[pid]; p != nil {
				out := p.pl.Tracks[:0]
				for _, tr := range p.pl.Tracks {
					if tr.ID != trackID {
						out = append(out, tr)
					}
				}
				p.pl.Tracks = out
				p.pl.TrackCount = len(out)
			}
			h.mu.Unlock()
			h.host.Toast("已移出歌单")
			h.refreshPage()
		})
	}()
}

// description shows two lines of prose; prose longer than that opens a
// card with the whole of it after a moment under the pointer.
func (h *Home) description(raw string) {
	c := ui.Current()
	text := cleanDescription(raw)
	if text == "" {
		return
	}
	preview := strings.ReplaceAll(text, "\n", " ")
	const size, leading = 12.5, 1.45
	anchor := ui.Text(preview).Key("qq-description").Style(style.FontSize(size), style.TextColor(style.Palette.TextMuted), style.MaxLines(2), style.LineHeight(leading), style.Margin(2, 0, 0, 0)).Label("简介").Description(text).Focusable()
	open := ui.NewSignal(false)
	hover, focus := false, false
	var stop func()
	shouldExpand := func() bool {
		w := anchor.Size().Get().Width
		return w > 0 && ui.ShapeText(preview, style.Of(style.Font(c.Theme().Font), style.FontSize(size), style.LineHeight(leading)), w).Height > 2*size*leading+.5
	}
	sync := func() {
		if stop != nil {
			stop()
			stop = nil
		}
		if !shouldExpand() || (!hover && !focus) {
			open.Set(false)
			return
		}
		if focus {
			open.Set(true)
			return
		}
		stop = c.After(500*time.Millisecond, func() { open.Set(true) })
	}
	anchor.OnHover(func(in bool) { hover = in; sync() }).OnFocus(func(in bool) { focus = in; sync() })
	ui.OnCleanup(func() {
		if stop != nil {
			stop()
		}
	})
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		panel.Key("qq-description-card").Style(style.Width(440), style.Padding(14, 16), style.Radius(12),
			style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Shadow(style.BoxShadow{Y: 10, Blur: 30, Spread: -8, Color: style.RGBA(0, 0, 0, .3)})).Label("完整简介")
		ui.ScrollView().Key("qq-description-scroll").Style(style.Height(220)).Children(func() {
			ui.Text(text).Style(style.FontSize(size), style.LineHeight(1.55))
		})
	}, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: 8})
}

// cleanDescription turns QQ's HTML prose into the plain lines the page shows.
func cleanDescription(s string) string {
	s = html.UnescapeString(s)
	for _, tag := range []string{"<br>", "<br/>", "<br />", "<BR>", "<BR/>", "<BR />"} {
		s = strings.ReplaceAll(s, tag, "\n")
	}
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		case !inTag:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

func plays(n float64) string {
	switch {
	case n >= 1e8:
		return fmt.Sprintf("%.1f亿", n/1e8)
	case n >= 1e4:
		return fmt.Sprintf("%.0f万", n/1e4)
	default:
		return fmt.Sprintf("%.0f", n)
	}
}

func (h *Home) albumPage() {
	h.mu.Lock()
	p := h.albums[h.route.ID]
	h.mu.Unlock()
	if p == nil || p.loading {
		h.platformTrackSkeleton(TrackView{})
		return
	}
	if p.err != nil {
		h.message("加载失败，请稍后重试", func() { h.retryAlbum(h.route.ID) })
		return
	}
	h.renderTracks(staticTracks(p.tracks), TrackView{
		Title: p.al.Name, Sub: "专辑", Cover: p.al.PicURL,
		OnPlay: func(i int) { h.play(p.tracks, i) },

		Header: func() {
			ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {
				h.coverFrame(p.al.PicURL, 212, 14)
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
					ui.Text("专辑").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.Accent))
					ui.Text(p.al.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))

					ui.RichText(func() {
						for i := range p.al.Artists {
							ar := p.al.Artists[i]
							if i > 0 {
								ui.Text(" / ")
							}
							link := ui.Link(ar.Name, "").Style(style.TextColor(style.Palette.TextMuted))
							link.Style(style.Hover(style.TextColor(h.pal.text)))
							link.OnClick(func() { h.Open(Route{Page: PageArtist, ID: ar.ID}) })
						}
						meta := " · " + strconv.Itoa(len(p.tracks)) + " 首"
						if p.al.PublishTime > 0 {
							meta = " · " + time.UnixMilli(p.al.PublishTime).Format("2006-01-02") + meta
						}
						ui.Text(meta)
					}).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
					h.description(p.al.Description)
					ui.Row().Style(style.Gap(10), style.Margin(10, 0, 0, 0), style.Align(style.Center)).Children(func() {
						actionPill("qq-album-play", iconPlay, "播放", true).OnClick(func() {
							h.play(p.tracks, 0)
						})
						h.albumLike(p)
					})
				})
			})
		},
		Menu: h.trackMenu, Liked: h.state.Liked, Favorite: h.favorite,
		ShowAlbum: false,
	})
}

// retryAlbum drops a failed album so its page loads it again.
func (h *Home) retryAlbum(id int64) {
	h.mu.Lock()
	delete(h.albums, id)
	h.mu.Unlock()
	h.loadAlbum(id)
}

// retryArtist drops a failed artist so its page loads again.
func (h *Home) retryArtist(id int64) {
	h.mu.Lock()
	delete(h.artists, id)
	h.mu.Unlock()
	h.loadArtist(id)
}

// albumLike toggles the album's collection, which QQ keys by album MID.
func (h *Home) albumLike(p *albumPage) {
	ctx := h.scope

	icon, label, color := iconHeart, "收藏专辑", style.Palette.TextMuted
	if p.liked {
		icon, label, color = iconHeartFill, "取消收藏专辑", style.Hex("#e5484d")
	}
	b := ui.ButtonBase().Key("qq-album-like").Style(style.Width(36), style.Height(36), style.Radius(999), style.Align(style.Center), style.Justify(style.Center)).FocusRing(false).Label(label)
	b.Style(style.Hover(style.Background(h.pal.text.Alpha(.06))))
	b.Children(func() { ui.Icon(icon).Style(style.Width(20), style.Height(20), style.TextColor(color)) })
	if p.likeBusy || p.al.MID == "" {
		b.Disabled(true)
	}
	b.OnClick(func() {
		if h.state.Profile() == nil {
			h.openLogin()
			return
		}
		if !p.likeKnown {
			return
		}
		want := !p.liked
		p.likeBusy = true
		go func() {
			err := backend.LikeAlbum(ctx, p.al.MID, want)
			h.postResult(ctx, func() {
				p.likeBusy = false
				if err != nil {
					h.host.Toast("操作失败，请稍后再试")
					return
				}
				p.liked = want
				h.loadLikedAlbums()
				h.refreshPage()
			})
		}()
	})
}

func (h *Home) artistPage() {
	h.mu.Lock()
	p := h.artists[h.route.ID]
	h.mu.Unlock()
	if p == nil || p.loading {
		h.platformTrackSkeleton(TrackView{})
		return
	}
	if p.err != nil {
		h.message("加载失败，请稍后重试", func() { h.retryArtist(h.route.ID) })
		return
	}
	switch h.artistTab {
	case 2:
		if len(p.albums) == 0 {
			h.artistEmpty(p, "暂无专辑")
			return
		}
		h.renderCards(staticCards(p.albums), CardView{
			Title: p.ar.Name, Count: len(p.albums), NoPlay: true,
			Header: func() { h.artistHeader(p) },
			OnOpen: func(id int64) { h.Open(Route{Page: PageAlbum, ID: id}) },
		})
	case 1:
		if len(p.latest) == 0 {
			h.artistEmpty(p, "暂无最新歌曲")
			return
		}
		h.renderTracks(staticTracks(p.latest), TrackView{
			Title: p.ar.Name, Sub: "最新",
			OnPlay: func(i int) { h.play(p.latest, i) },

			Header: func() { h.artistHeader(p) },
			Menu:   h.trackMenu, Liked: h.state.Liked, Favorite: h.favorite,
			ShowAlbum: true,
		})
	default:
		if len(p.tracks) == 0 {
			h.artistEmpty(p, "暂无歌曲")
			return
		}
		h.renderTracks(staticTracks(p.tracks), TrackView{
			Title: p.ar.Name, Sub: "歌手",
			OnPlay: func(i int) { h.play(p.tracks, i) },

			Header: func() { h.artistHeader(p) },
			Menu:   h.trackMenu, Liked: h.state.Liked, Favorite: h.favorite,
			ShowAlbum: false,
		})
	}
}

// artistEmpty keeps the header and tabs above an empty tab.
func (h *Home) artistEmpty(p *artistPage, msg string) {
	h.pageList("qq-artist-empty", h.listState(), 2, func(i int) {
		if i == 0 {
			h.artistHeader(p)
			return
		}
		ui.Row().Style(style.Justify(style.Center), style.Margin(64, 0, 64, 0)).Children(func() {
			ui.Text(msg).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		})
	})
}

func (h *Home) artistHeader(p *artistPage) {
	ar := p.ar
	photo := ar.Avatar
	if photo == "" {
		photo = ar.PicURL
	}
	songs := p.tracks
	if h.artistTab == 1 {
		songs = p.latest
	}
	ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 8, 0)).Children(func() {
		h.coverFrame(photo, 212, 106)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			ui.Text("歌手").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.Accent))
			ui.Text(ar.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
			var meta []string
			if aka := distinctStrings(append([]string{ar.Trans}, ar.Alias...)); len(aka) > 0 {
				meta = append(meta, strings.Join(aka, " / "))
			}
			if ar.MusicSize > 0 {
				meta = append(meta, strconv.Itoa(ar.MusicSize)+" 首歌曲")
			}
			if ar.AlbumSize > 0 {
				meta = append(meta, strconv.Itoa(ar.AlbumSize)+" 张专辑")
			}
			ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			if desc := strings.TrimSpace(ar.BriefDesc); desc != "" {
				ui.Text(strings.ReplaceAll(desc, "\n", " ")).Style(style.FontSize(12.5), style.TextColor(style.Palette.TextMuted), style.MaxLines(2), style.LineHeight(1.45), style.Margin(2, 0, 0, 0))
			}
			ui.Row().Style(style.Gap(10), style.Margin(10, 0, 0, 0)).Children(func() {
				actionPill("qq-artist-play", iconPlay, "播放", true).OnClick(func() {
					h.play(songs, 0)
				})
				actionPill("qq-artist-shuffle", iconShuffle, "随机播放", false).OnClick(func() {
					h.shuffle(songs)
				})
			})
		})
	})
	ui.Row().Style(style.Align(style.Center), style.Gap(12), style.Margin(34, 0, 14, 0)).Children(func() {
		ui.Text([]string{"热门歌曲", "最新歌曲", "专辑"}[h.artistTab]).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3))
		ui.Box().Style(style.Grow(1))
		at := h.artistTab
		selected := ui.NewSignal(at)
		desktop.Segmented(selected, "热门", "最新", "专辑").OnChange(func() {
			at := selected.Get()
			h.artistTab = at
			h.refreshPage()
		})
	})
}

func distinctStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func (h *Home) userPage() {
	prof := h.state.Profile()
	if prof == nil {
		h.loginPrompt()
		return
	}
	h.mu.Lock()
	p := h.users[h.route.ID]
	if p == nil {
		p = &userPage{}
		h.users[h.route.ID] = p
	}
	h.mu.Unlock()
	if p.user == nil && p.loading == 0 {
		h.loadUser(prof.UserID)
	}
	h.pageList("qq-user", h.listState(), 2, func(i int) {
		if i == 0 {
			h.userHeader(prof, p)
			return
		}
		h.userPlaylists(p)
	})
}

func (h *Home) userHeader(prof *backend.Profile, p *userPage) {
	name, avatar, signature := prof.Nickname, prof.AvatarURL, ""
	if p != nil && p.user != nil {
		name, avatar, signature = p.user.Nickname, p.user.AvatarURL, p.user.Signature
	}
	ui.Row().Style(style.Gap(28), style.Align(style.Center), style.Padding(0, 0, 26, 0)).Children(func() {
		h.coverFrame(avatar, 212, 106)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Align(style.Start), style.Gap(8)).Children(func() {
			ui.Text(name).Style(style.MinWidth(0), style.FontSize(30), style.FontWeight(700), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
			if p != nil {
				h.membershipBadge(p)
			}
			if signature != "" {
				ui.Text(signature).Style(style.FontSize(12.5), style.TextColor(style.Palette.TextMuted), style.MaxLines(2), style.LineHeight(1.45))
			}
		})
	})
}

func (h *Home) membershipBadge(p *userPage) {
	label, ink, bg := "会员状态未知", style.Palette.TextMuted, style.Palette.Text.Alpha(0.06)
	switch p.membership {
	case backend.MembershipSuper:
		label, ink, bg = "超级会员", style.Palette.Accent, style.Palette.Accent.Alpha(0.16)
	case backend.MembershipGreen:
		label, ink, bg = "绿钻会员", style.Palette.Accent, style.Palette.Accent.Alpha(0.10)
	case backend.MembershipFree:
		label = "免费账号"
	}
	if p.memberErr != nil {
		label, ink, bg = "会员状态暂不可用", style.Palette.TextMuted, style.Palette.Text.Alpha(0.06)
	} else if p.memberBusy && p.membership == "" {
		label = "正在查询会员状态"
	}
	ui.Box().Style(style.Padding(3, 8), style.Radius(4), style.Background(bg)).Children(func() {
		ui.Text(label).Style(style.FontSize(11), style.FontWeight(500), style.TextColor(ink), style.SingleLine(true))
	})
}

func (h *Home) userPlaylists(p *userPage) {
	c := ui.Current()
	ui.Text("创建的歌单").Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Margin(0, 0, 14, 0))
	if len(p.playlists) == 0 {
		label := "暂无公开歌单"
		if p != nil && p.loading > 0 {
			label = "正在加载歌单…"
		}
		ui.Row().Style(style.Justify(style.Center), style.Margin(24, 0, 48, 0)).Children(func() {
			ui.Text(label).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		})
		return
	}
	cols := h.columns(168)
	w := c.Size().Get().Width
	inner := w - 232 - 80
	cardW := (inner - 20*float32(cols-1)) / float32(cols)
	ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
		for _, pl := range p.playlists {
			h.playlistCard(pl, cardW, func(id int64) { h.Open(Route{Page: PagePlaylist, ID: id}) })
		}
	})
}

// playlistCard is a cover card: its count over the cover, a play button
// under the pointer, and its name below.
func (h *Home) playlistCard(pl pluginapi.Playlist, cardW float32, open func(int64)) {
	b := ui.ButtonBase().Key("qq-card-"+strconv.FormatInt(pl.ID, 10)).Style(style.Direction(style.Vertical), style.Gap(8), style.Align(style.Stretch)).FocusRing(false).Label(pl.Name)
	hovered := ui.NewSignal(false)
	b.OnHover(hovered.Set)
	b.Children(func() {
		art := ui.Box().Style(style.Width(cardW), style.Height(cardW), style.Radius(10))
		h.liftCard(art, hovered.Get)
		art.Children(func() {
			h.coverAtSize(playlistCover(pl), cardW, 10)
			if pl.PlayCount > 0 {
				ui.Row().Style(style.Position(style.Absolute), style.Top(8), style.Right(8), style.Padding(2, 7), style.Radius(999), style.Gap(3), style.Align(style.Center), style.Background(style.RGBA(0, 0, 0, 0.38))).Children(func() {
					ui.Icon(iconHeadset).Style(style.Width(10), style.Height(10), style.TextColor(style.RGBA(255, 255, 255, 0.95)))
					ui.Text(plays(pl.PlayCount)).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(style.RGBA(255, 255, 255, 0.95)))
				})
			}
			ui.Show(hovered, func() {
				pb := ui.ButtonBase().Key("play").Style(style.Position(style.Absolute), style.Right(10), style.Bottom(10), style.Width(36), style.Height(36), style.Radius(18), style.Align(style.Center), style.Justify(style.Center), style.Background(style.RGBA(255, 255, 255, 0.92))).FocusRing(false).Label("播放")
				pb.Children(func() {
					ui.Icon(iconPlay).Style(style.Width(14), style.Height(14), style.TextColor(style.RGBA(20, 20, 22, 1)))
				})
				pb.OnClick(func() {
					h.playPlaylist(pl.ID)
				})
			})
		})
		ui.Text(pl.Name).Style(style.FontSize(13), style.FontWeight(500), style.MaxLines(1))
		if pl.UpdateFreq != "" {
			ui.Text(pl.UpdateFreq).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
		}
	})
	b.OnClick(func() {
		open(pl.ID)
	})
}

const (
	searchSongs = iota
	searchArtists
	searchAlbums
)

func (h *Home) searchPage() {
	if h.search.query == "" {
		h.message("输入关键词搜索 QQ 音乐", nil)
		return
	}
	switch h.searchKind {
	case searchArtists:
		p := h.search.artists
		if p == nil {
			h.platformSearchSkeleton()
			return
		}
		if p.Total() == 0 {
			h.searchEmpty("没有找到相关歌手")
			return
		}
		count := 0
		if p.Total() > 0 {
			count = p.Total()
		}
		h.renderCards(p, CardView{
			Title: "“" + h.search.query + "”", Count: count, Round: true,
			Header: h.searchHeader,
			OnOpen: func(id int64) { h.Open(Route{Page: PageArtist, ID: id}) },
		})
	case searchAlbums:
		p := h.search.albums
		if p == nil {
			h.platformSearchSkeleton()
			return
		}
		if p.Total() == 0 {
			h.searchEmpty("没有找到相关专辑")
			return
		}
		count := 0
		if p.Total() > 0 {
			count = p.Total()
		}
		h.renderCards(p, CardView{
			Title: "“" + h.search.query + "”", Count: count, NoPlay: true,
			Header: h.searchHeader,
			OnOpen: func(id int64) { h.Open(Route{Page: PageAlbum, ID: id}) },
		})
	default:
		p := h.search.songs
		if p == nil {
			h.platformSearchSkeleton()
			return
		}
		if p.Total() == 0 {
			h.searchEmpty("没有找到相关单曲")
			return
		}
		h.renderTracks(lazyTracks(p), TrackView{
			Title:  "“" + h.search.query + "”",
			OnPlay: h.playSearch,

			Header: h.searchHeader,
			Menu:   h.trackMenu, Liked: h.state.Liked, Favorite: h.favorite,
			ShowAlbum: true,
		})
	}
}

// searchHeader shows what was searched for, how many it found, and the tabs
// of the kinds it may look for instead.
func (h *Home) searchHeader() {
	sub := "搜索"
	switch h.searchKind {
	case searchArtists:
		sub = "搜索 · 找到 " + strconv.Itoa(pagerTotal(h.search.artists)) + " 位歌手"
	case searchAlbums:
		sub = "搜索 · 找到 " + strconv.Itoa(pagerTotal(h.search.albums)) + " 张专辑"
	default:
		n := 0
		if p := h.search.songs; p != nil && p.Total() > 0 {
			n = p.Total()
		}
		sub = "搜索 · 找到 " + strconv.Itoa(n) + " 首单曲"
	}
	h.heading("“"+h.search.query+"”", sub)
	ui.Row().Style(style.Margin(0, 0, 18, 0)).Children(func() {
		at := h.searchKind
		selected := ui.NewSignal(at)
		desktop.Segmented(selected, "单曲", "歌手", "专辑").OnChange(func() {
			at := selected.Get()
			h.searchKind = at
			h.refreshPage()
		})
	})
}

func pagerTotal[T any](p *paging.Pager[T]) int {
	if p == nil || p.Total() < 0 {
		return 0
	}
	return p.Total()
}

// searchEmpty keeps the header and tabs above an empty kind instead of
// handing zero rows to the track or card lists.
func (h *Home) searchEmpty(msg string) {
	h.pageList("qq-search-empty", h.listState(), 2, func(i int) {
		if i == 0 {
			h.searchHeader()
			return
		}
		ui.Row().Style(style.Justify(style.Center), style.Margin(64, 0, 64, 0)).Children(func() {
			ui.Text(msg).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		})
	})
}

func (h *Home) startSearch(q string) {
	p := paging.NewScoped[pluginapi.Track](h.scope, 20, 0, h.host.Post, func(ctx context.Context, page int) ([]pluginapi.Track, int, error) {
		res, err := backend.SearchPageContext(ctx, q, backend.SearchSongs, 20, (page-1)*20, backend.SearchAuto)
		if err != nil {
			return nil, 0, err
		}
		return tracks(res.Songs), res.Total, nil
	})
	artists := paging.NewScoped[pluginapi.Playlist](h.scope, 20, 0, h.host.Post, func(ctx context.Context, page int) ([]pluginapi.Playlist, int, error) {
		res, err := backend.SearchPageContext(ctx, q, backend.SearchArtists, 20, (page-1)*20, backend.SearchAuto)
		if err != nil {
			return nil, 0, err
		}
		return artistCards(res.Artists), res.Total, nil
	})
	albums := paging.NewScoped[pluginapi.Playlist](h.scope, 20, 0, h.host.Post, func(ctx context.Context, page int) ([]pluginapi.Playlist, int, error) {
		res, err := backend.SearchPageContext(ctx, q, backend.SearchAlbums, 20, (page-1)*20, backend.SearchAuto)
		if err != nil {
			return nil, 0, err
		}
		return albumCards(res.Albums), res.Total, nil
	})
	h.search = searchPage{query: q, songs: p, albums: albums, artists: artists}
	_ = p.At(0)
	_ = albums.At(0)
	_ = artists.At(0)
}

// playSearch plays the loaded pages from at, then keeps queueing the pages
// that come after them.
func (h *Home) playSearch(at int) {
	pluginapi.PlayPagedList(h.host.Player(), h.search.songs, at)
}

func (h *Home) shuffleSearch() {
	ctx := h.scope
	q := h.search.query
	go func() {
		var all []pluginapi.Track
		for page := 1; page <= 3; page++ {
			res, err := backend.SearchPageContext(ctx, q, backend.SearchSongs, 20, (page-1)*20, backend.SearchAuto)
			if err != nil {
				break
			}
			all = append(all, tracks(res.Songs)...)
			if len(res.Songs) < 20 {
				break
			}
		}
		h.postResult(ctx, func() {
			if len(all) > 0 {
				h.shuffle(all)
			}
		})
	}()
}

func (h *Home) trackPage(title, sub string, list []pluginapi.Track) {
	h.renderTracks(staticTracks(list), TrackView{
		Title: title, Sub: sub,
		OnPlay: func(i int) { h.play(list, i) },

		Header: func() { h.heading(title, sub) },
		Menu:   h.trackMenu, Liked: h.state.Liked, Favorite: h.favorite,
		ShowAlbum: true,
	})
}

func (h *Home) heading(title, sub string) {
	ui.Column().Style(style.Gap(4), style.Margin(0, 0, 18, 0)).Children(func() {
		if sub != "" {
			ui.Text(sub).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.LetterSpacing(0.4))
		}
		ui.Text(title).Style(style.FontSize(30), style.FontWeight(700), style.LetterSpacing(-0.6))
	})
}

func (h *Home) cardsPage(title string, cards []pluginapi.Playlist, open, play func(int64)) {
	if len(cards) == 0 {
		h.message("暂无内容", nil)
		return
	}
	header := func() { h.heading(title, "QQ 音乐") }
	h.renderCards(staticCards(cards), CardView{
		Title: title, Count: len(cards), Header: header,
		OnOpen: open,
		OnPlay: play,
	})
}

func (h *Home) message(msg string, retry func()) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {
		ui.Text(msg).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		if retry != nil {
			actionPill("qq-retry", iconReload, "重试", false).OnClick(func() {
				retry()
			})
		}
	})
}

func (h *Home) loginPrompt() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {
		ui.Text("登录 QQ 音乐").Style(style.FontSize(20), style.FontWeight(700))
		ui.Text("登录后可查看我喜欢、收藏专辑、已购音乐和个人歌单").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		actionPill("qq-login-prompt", iconUser, "登录 QQ 音乐", true).OnClick(func() {
			h.openLogin()
		})
	})
}

func (h *Home) favorite(tr pluginapi.Track, liked bool) {
	ctx := h.scope
	go func() {
		err := h.state.SetFavorite(ctx, &tr, liked)
		h.postResult(ctx, func() {
			h.favoriteChanged()
			if err != nil {
				h.host.Toast("操作失败，请稍后再试")
				h.refreshPage()
				return
			}
			h.mu.Lock()
			if liked {
				found := false
				for _, item := range h.liked {
					if item.ID == tr.ID {
						found = true
						break
					}
				}
				if !found {
					h.liked = append([]pluginapi.Track{tr}, h.liked...)
				}
			} else {
				out := h.liked[:0]
				for _, item := range h.liked {
					if item.ID != tr.ID {
						out = append(out, item)
					}
				}
				h.liked = out
			}
			h.mu.Unlock()
			h.refreshPage()
		})
	}()
}

func (h *Home) trackMenu(m *ui.Menu, tr *pluginapi.Track, _ int64) {
	if tr == nil {
		return
	}
	m.Item("复制歌名").OnClick(func() {
		h.host.CopyText(tr.Name)
	})
	m.Item("复制歌名和歌手").OnClick(func() {
		h.host.CopyText(tr.Name + " - " + tr.ArtistNames())
	})
	m.Separator()
	m.Item("复制链接").OnClick(func() {
		h.host.CopyText("https://y.qq.com/n/ryqq/songDetail/" + tr.Ref)
	})
	for _, ar := range tr.Artists {
		if ar.ID != 0 {
			m.Item("查看歌手：" + ar.Name).OnClick(func() {
				h.Open(Route{Page: PageArtist, ID: ar.ID})
			})
		}
	}
	if tr.Album.ID != 0 {
		m.Item("查看专辑：" + tr.Album.Name).OnClick(func() {
			h.Open(Route{Page: PageAlbum, ID: tr.Album.ID})
		})
	}
	if h.state.Profile() == nil {
		return
	}
	m.Separator()
	m.Submenu("添加到歌单", func(sub *ui.Menu) {
		sub.Item("新建歌单…").OnClick(func() {
			h.name, h.editing, h.pending, h.nameErr = "", nil, []pluginapi.Track{*tr}, ""
			h.refreshPlaylistDialog()
			h.nameOpen.Set(true)
		})
		for _, pl := range h.state.Playlists() {
			pl := pl
			if pl.SpecialType == 5 || h.route.Page == PagePlaylist && h.route.ID == pl.ID {
				continue
			}
			sub.Item(pl.Name).OnClick(func() {
				h.requestAddToPlaylist(pl.ID, *tr)
			})
		}
	})
	if h.route.Page == PagePlaylist && backend.OwnedPlaylist(h.route.ID) {
		m.Separator()
		m.Item("从歌单中删除").OnClick(func() {
			h.removeFromPlaylist(h.route.ID, tr.ID)
		})
	}
}

func (h *Home) Started(tr *pluginapi.Track) { h.started(tr) }

func (h *Home) Settings() {
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24, 28, 32, 28), style.Gap(8)).Children(func() {
		ui.Text("QQ 音乐").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.Margin(14, 4, 4, 4))
		ui.Column().Style(style.Radius(12), style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Padding(12, 16), style.Gap(8)).Children(func() {
			name := "未登录"
			if p := h.state.Profile(); p != nil {
				name = p.Nickname
			}
			ui.Text(name).Style(style.FontSize(13.5), style.FontWeight(500))
			if h.state.Profile() == nil {
				actionPill("qq-settings-login", iconUser, "登录 QQ 音乐", true).OnClick(func() {
					h.openLogin()
				})
			} else {
				actionPill("qq-settings-logout", iconSignOut, "退出登录", false).OnClick(func() {
					backend.Logout()
					h.signedIn(nil)
				})
			}
		})
		h.desktopSettings()
	})
}
