package qqmusic

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/pluginapi/artwork"
	"github.com/waygu-music-plugin/sdk/pluginapi/lyrics"
)

var white = style.RGB(255, 255, 255)

var npSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 450 * time.Millisecond, Bounce: 0.08}}

// npSettle is how long Now Playing takes to come or go, its spring at rest.
const npSettle = 600 * time.Millisecond

// npState tracks Now Playing opening and closing, and reports whether it is
// open and whether it has come to rest, open or closed. Call it once a
// build, before the window's content.
// playingScene keeps the library mounted until Now Playing covers it and
// mounts the library again as soon as Now Playing starts closing.
func (view *Home) playingScene(pl pluginapi.PlaybackControls) (shown, library *ui.Signal[bool]) {
	c := ui.Current()
	isOpen := func() bool { return view.nowPlayingSignal().Get() && pl.Current() != nil }
	open := ui.Untrack(isOpen)
	shown, library = ui.NewSignal(open), ui.NewSignal(!open)
	var stop func()
	sync := func(open bool) {
		view.npOpen = open
		if stop != nil {
			stop()
			stop = nil
		}
		if open {
			shown.Set(true)
			view.host.SetMainWindowButtonsTheme(mygo.ThemeDark)
			stop = c.After(npSettle, func() { library.Set(false) })
		} else {
			view.fullscreen.restore()
			view.host.SetMainWindowButtonsTheme(mygo.ThemeSystem)
			library.Set(true)
			stop = c.After(npSettle, func() { shown.Set(false) })
		}
	}
	if open {
		sync(true)
	}
	ui.Watch(isOpen, func(open, _ bool) { sync(open) })
	ui.OnCleanup(func() {
		if stop != nil {
			stop()
		}
	})
	return shown, library
}

// nowPlayingLayer holds its place above the library during the closing spring.
func (view *Home) nowPlayingLayer(shown *ui.Signal[bool]) {
	pl := view.host.Playback()
	isOpen := func() bool { return view.nowPlayingSignal().Get() && pl.Current() != nil }
	y := ui.AnimateTo(func() float32 {
		if isOpen() {
			return 0
		}
		return 60
	}, npSpring)
	opacity := ui.AnimateTo(func() float32 {
		if isOpen() {
			return 1
		}
		return 0
	}, npSpring)
	layer := ui.Box().Key("now-playing-layer").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), ui.LivePose(ui.AnimatedPose{Y: y}), ui.LiveOpacity(opacity)).
		PassThrough(func() bool { return !isOpen() })
	layer.Children(func() {
		ui.Show(shown, func() {
			ui.Show(func() bool { return pl.Current() != nil }, view.nowPlayingView)
		}, func() {
			view.wallState.track = 0
			view.backdropCache = backdropCache{}
		})
	})
}

// nowPlayingView fills the window with the song, its artwork and the chosen pane.
func (view *Home) nowPlayingView() {
	c := ui.Current()
	pl := view.host.Playback()
	// Keep the scene mounted while tracks change. Only the cover subscription
	// follows the cover URL; the wall keeps its tiles and drag state.
	art := ui.NewSignal[pluginapi.DecodedArtwork](nil)
	shown := ui.NewSignal[pluginapi.DecodedArtwork](nil)
	tint := ui.NewMemo(func() style.Color {
		if cover := shown.Get(); cover != nil && !cover.Failed() {
			return cover.Tint()
		}
		return style.RGB(120, 120, 130)
	})
	accent := func() style.Color { return tint.Get().Mix(white, .45) }

	root := ui.Box().Key("now-playing").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(style.Hex("#0b0b0d")), style.TextColor(white))
	pointerIn := ui.NewSignal(false)
	root.OnHover(pointerIn.Set)
	hidden := c.WindowHidden()
	ui.Watch(hidden.Get, func(hidden, _ bool) {
		if hidden {
			shown.Set(nil)
		}
	})
	root.Children(func() {
		ui.DynamicOn(func() string {
			if tr := pl.Current(); tr != nil {
				return tr.Album.PicURL
			}
			return ""
		}, func(url string) {
			read := pluginapi.DecodedArtworkView(view.host, url, 600, true, root)
			apply := func(cover pluginapi.DecodedArtwork) {
				art.Set(cover)
				if cover != nil || url == "" {
					shown.Set(cover)
				}
			}
			apply(ui.Untrack(read))
			ui.Watch(read, func(cover, _ pluginapi.DecodedArtwork) { apply(cover) })
		})
		view.backdrop(shown.Get, tint.Get)
		ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Children(func() {
			applyTrack := func(tr *pluginapi.Track) {
				if tr != nil {
					view.commentsFor(tr)
				}
			}
			applyTrack(ui.Untrack(pl.Current))
			ui.Watch(pl.Current, func(tr, _ *pluginapi.Track) { applyTrack(tr) })
			view.nowPlayingBody(art.Get, accent, c.Size(), pointerIn.Get)
		})
	})
}

func (view *Home) nowPlayingBody(art func() pluginapi.DecodedArtwork, accent func() style.Color, size ui.Reader[ui.Size], pointerIn func() bool) {
	pl := view.host.Playback()
	width := func() float32 { return size.Get().Width }
	height := func() float32 { return size.Get().Height }
	paneKind := view.playingPane()
	isStage := func() bool { return paneKind.Get() == paneStage }
	ui.Row().Style(style.Height(topBar()), style.Justify(style.Center), style.Align(style.Center)).DragWindow().Children(func() {
		reveal(ui.Box().Key("close-reveal"), pointerIn).Children(func() {
			iconButton(iconDown, 22, white.Alpha(.7), "关闭").OnClick(func() { view.setNowPlaying(false) })
		})
	})
	view.fullscreen.button(width, pointerIn, func() bool { return paneKind.Get() == paneLyrics || isStage() })
	reveal(npTabsRow(width), pointerIn).Children(func() {
		view.paneTabs()
		ui.Show(isStage, view.stageStyleButton)
	})
	ui.DynamicOn(func() int {
		switch paneKind.Get() {
		case paneStage:
			return paneStage
		case paneWall:
			return paneWall
		default:
			return paneLyrics
		}
	}, func(mode int) {
		if mode == paneWall {
			view.wallPane(art, accent, width, height)
			return
		}
		if mode == paneStage {
			ui.DynamicOn(pl.Current, func(tr *pluginapi.Track) {
				if tr != nil {
					view.stage(tr, ui.Untrack(accent))
					view.stageBar(tr, art, accent)
				}
			})
			return
		}
		view.nowPlayingDetails(art, accent, width, height, paneKind.Get)
	})
}

func (view *Home) nowPlayingDetails(art func() pluginapi.DecodedArtwork, accent func() style.Color, width, height func() float32, paneKind func() int) {
	pl := view.host.Playback()
	coverSize := func() float32 { return max(1, min(width()*.36, 440, height()-436)) }
	side := func() float32 { return max(coverSize(), 280) }
	padding := style.Dynamic(func() style.Attr {
		x := npSideX(width())
		return style.Padding(0, x, 44, x)
	})
	position := playbackPosition(pl)
	ui.Row().Style(style.Grow(1), padding, style.Gap(72), style.Align(style.Stretch)).Children(func() {
		var coverColumn ui.Element
		ui.Column().Style(style.Width(side), style.Justify(style.Center)).Children(func() {
			coverColumn = ui.Column()
			coverColumn.Children(func() {
				view.nowPlayingCover(art, coverSize)
				ui.DynamicOn(pl.Current, func(tr *pluginapi.Track) {
					if tr == nil {
						return
					}
					ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(36, 0, 18, 0)).Children(func() {
						ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
							ui.DynamicOn(pl.Radio, func(name string) {
								if name != "" {
									view.radioChip(name)
								}
							})
							ui.Text(tr.Name).Style(style.FontSize(22), style.FontWeight(700), style.LetterSpacing(-.3), style.SingleLine(true))
							view.artistLinks(tr, white.Alpha(.6), white, true).Style(style.FontSize(15), style.SingleLine(true))
						})
						view.likeButton(tr, 22, white.Alpha(.7))
						view.songMenu(tr, 22, white.Alpha(.7)).Style(style.Margin(0, -8, 0, 0))
					})
				})
				view.scrubber(&view.npScrub, white.Alpha(.18), white.Alpha(.9), 16, ui.Untrack(accent).Mix(white, .35))
				ui.Row().Style(style.Height(16), style.Align(style.Center)).Children(func() {
					clockStyle := style.Of(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(white.Alpha(.5)))
					ui.Text(func() string { return clock(position.Get()) }).Style(clockStyle)
					ui.Spacer()
					ui.DynamicOn(func() string {
						if stream := pl.Stream(); stream != nil {
							return stream.Level
						}
						return ""
					}, qualityBadge)
					ui.Spacer()
					ui.Text(func() string {
						if pl.Loading() {
							return "正在缓冲…"
						}
						return "-" + clock(pl.Duration()-position.Get())
					}).Style(clockStyle)
				})
				ui.Box().Style(style.Margin(14, 0, 18, 0)).Children(func() {
					view.transport(white, white.Alpha(.45), ui.Untrack(accent), 28)
				})
				ui.Row().Style(style.Justify(style.Center)).Children(func() {
					view.volumeSlider(white.Alpha(.7), white.Alpha(.18), 180)
				})
			})
		})
		pane := ui.Column().Key("pane").Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
		pane.Children(func() {
			paneSize, coverSize := pane.Size(), coverColumn.Size()
			ui.Box().Style(style.Height(func() float32 {
				return max((paneSize.Get().Height-coverSize.Get().Height)/2, npTabsHeight+8)
			}))
			ui.DynamicOn(pl.Current, func(tr *pluginapi.Track) {
				if tr == nil {
					return
				}
				ui.DynamicOn(paneKind, func(kind int) {
					switch kind {
					case paneLyrics:
						view.lyricsPane(tr, height)
					case paneComments:
						view.commentsPane(tr)
					default:
						view.queuePane()
					}
				})
			})
		})
	})
}

// npSideX keeps the cover and the pane together on wide windows.
func npSideX(w float32) float32 { return max(72, (w-1280)/2) }

const npTabsHeight = 28

func npTabsRow(width func() float32) ui.Element {
	return ui.Row().Key("tabs").Style(style.Position(style.Absolute), style.Top(topBar()),
		style.Left(func() float32 { return npSideX(width()) }), style.Height(npTabsHeight), style.Gap(6), style.Align(style.Center))
}

// reveal fades the chrome without moving other content.
func reveal(el ui.Element, shown func() bool) ui.Element {
	opacity := ui.AnimateTo(func() float32 {
		if shown() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 200 * time.Millisecond})
	return el.Style(style.Opacity(opacity.Get))
}

func (view *Home) lyricsPaneChosen() int {
	if view.settings.LyricsStage {
		return paneStage
	}
	return paneLyrics
}

const (
	paneLyrics = iota
	paneQueue
	paneStage
	paneWall
	paneComments
)

type npTab struct {
	pane  int
	label string
}

func (view *Home) npTabs() []npTab {
	return []npTab{{paneLyrics, "歌词"}, {paneStage, "律动"}, {paneQueue, "待播清单"}, {paneWall, "选歌"}, {paneComments, "评论"}}
}

func (view *Home) playingPane() *ui.Signal[int] {
	if view.npPaneView == nil {
		view.npPaneView = ui.NewSignal(view.npPane)
	}
	return view.npPaneView
}

func (view *Home) choosePane(i int) {
	view.npPane = i
	view.playingPane().Set(i)
	if (i == paneLyrics || i == paneStage) && view.settings.LyricsStage != (i == paneStage) {
		view.settings.LyricsStage = i == paneStage
		view.savePresentation()
	}
}

func (view *Home) paneTabs() {
	for _, t := range view.npTabs() {
		selected := func() bool { return view.playingPane().Get() == t.pane }
		btn := ui.ButtonBase().Key(t.pane).Style(style.Padding(6, 14), style.Radius(999)).FocusRing(false).Label(t.label)
		hover := ui.NewSignal(false)
		btn.OnHover(hover.Set)
		background := ui.AnimateColorTo(func() style.Color {
			if selected() {
				return white.Alpha(.14)
			}
			if hover.Get() {
				return white.Alpha(.06)
			}
			return style.Transparent
		}, ui.Animation{Duration: 120 * time.Millisecond})
		fg := func() style.Color {
			if selected() {
				return white
			}
			return white.Alpha(.55)
		}
		btn.Style(style.Background(background.Get)).Children(func() {
			ui.Text(t.label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(fg))
			if t.pane == paneComments {
				rollCount(view.commentCount, fg)
			}
		})
		btn.OnClick(func() { view.choosePane(t.pane) })
	}
}

func (view *Home) radioChip(name string) {
	icon, exit := iconRadio, "退出私人 FM"
	if name == heartRadio {
		icon, exit = iconHeartFill, "退出心动模式"
	}
	chip := ui.ButtonBase().Key("radio-chip").Style(style.Gap(5), style.Padding(3, 6, 3, 8),
		style.Margin(0, 0, 4, -8), style.Radius(999), style.Align(style.Center), style.AlignSelf(style.Start),
		style.TextColor(white.Alpha(.6)), style.Hover(style.Background(white.Alpha(.12)), style.TextColor(white.Alpha(.85))),
	).FocusRing(false).Label(exit).Tooltip(exit)
	chip.Children(func() {
		ui.Icon(icon).Style(style.Width(12), style.Height(12))
		ui.Text(radioLabel(name)).Style(style.FontSize(11.5), style.FontWeight(700), style.LetterSpacing(.3))
		ui.Icon(iconX).Style(style.Width(11), style.Height(11), style.Opacity(.5), style.GroupHover(style.Opacity(1)))
	})
	chip.OnClick(view.exitRadio)
}

func qualityBadge(level string) {
	var label string
	switch level {
	case "lossless":
		label = "无损"
	case "hires":
		label = "Hi-Res"
	default:
		return
	}
	color := style.Hex("#f5d58a")
	ui.Text(label).Style(style.FontSize(9.5), style.FontWeight(800), style.LetterSpacing(.6),
		style.TextColor(color), style.Padding(1, 6), style.Radius(4), style.BorderWidth(1), style.BorderColor(color.Alpha(.55)))
}

func (view *Home) stageBar(tr *pluginapi.Track, art func() pluginapi.DecodedArtwork, accent func() style.Color) {
	pl := view.host.Playback()
	position := playbackPosition(pl)
	ui.Column().Style(style.Padding(0, 48, 28, 48), style.Gap(10)).Children(func() {
		view.scrubber(&view.npScrub, white.Alpha(.18), white.Alpha(.9), 14, accent().Mix(white, .35))
		ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(12), style.Align(style.Center)).Children(func() {
				bmp := func() *ui.Bitmap { return bitmap(art()) }
				fade := artwork.CoverFade(bmp)
				ui.Show(func() bool { return bmp() != nil }, func() {
					ui.Box().Key(tr.ID).Style(style.Width(44), style.Height(44)).Children(func() {
						artwork.CoverImage(bmp, 8, fade)
					})
				})
				ui.Column().Style(style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(tr.Name).Style(style.FontSize(14), style.FontWeight(700), style.SingleLine(true))
					view.artistLinks(tr, white.Alpha(.55), white).Style(style.FontSize(12), style.SingleLine(true))
				})
				view.likeButton(tr, 17, white.Alpha(.6))
				view.songMenu(tr, 17, white.Alpha(.6)).Style(style.Margin(0, 0, 0, -10))
			})
			view.transport(white, white.Alpha(.45), white, 22)
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.End)).Children(func() {
				ui.Text(func() string { return clock(position.Get()) + " / " + clock(pl.Duration()) }).
					Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(white.Alpha(.5)))
			})
		})
	})
}

func (view *Home) lyricsPane(tr *pluginapi.Track, height func() float32) {
	pl := view.host.Playback()
	type lyricsKey struct {
		first  *lyrics.Line
		count  int
		loaded bool
	}
	ui.DynamicOn(func() lyricsKey {
		lines, loaded := pl.Lyrics()
		key := lyricsKey{count: len(lines), loaded: loaded}
		if len(lines) > 0 {
			key.first = &lines[0]
		}
		return key
	}, func(key lyricsKey) {
		lines, loaded := pl.Lyrics()
		comment, dim := view.quietView(tr, lines, loaded)
		defer view.quietCard(comment, dim, func() float32 { return height() * .18 })

		if key.count == 0 {
			col := quietUnder(ui.Column().Style(style.Grow(1)), dim)
			if key.loaded {
				col.Style(style.Align(style.Center), style.Justify(style.Center))
			}
			col.Children(func() {
				if !key.loaded {
					lyricsSkeleton(npShimmer())
				} else {
					ui.Text("纯音乐，请欣赏").Style(style.FontSize(24), style.FontWeight(700), style.TextColor(white.Alpha(.4)))
				}
			})
			return
		}
		scrollState := ui.NewScrollState()
		scroll := quietUnder(ui.ScrollView().Key("lyrics").Style(style.Grow(1)).TrackScroll(scrollState), dim)
		scroll.Style(style.Dynamic(func() style.Attr { return style.Padding(0, 8, height()*.5, 0) }))
		view.timedLines(scroll, scrollState, lines, linesStyle{size: 30, weight: 800, lineHeight: 1.25})
	})
}

type linesStyle struct {
	size       float32
	weight     int
	lineHeight float32
}

// timedLines keeps each lyric row mounted. Playback advances the active
// row and the highlighted words independently of the scroll layout.
func (view *Home) timedLines(scroll ui.Element, state *ui.ScrollState, lines []lyrics.Line, st linesStyle) {
	c := ui.Current()
	pl := view.host.Playback()
	position := ui.NewSignal(pl.Position())
	active := ui.NewSignal(lyrics.Index(lines, position.Get()))
	var stop func()
	var update func()
	update = func() {
		if stop != nil {
			stop()
			stop = nil
		}
		pos := pl.Position()
		index := lyrics.Index(lines, pos)
		position.Set(pos)
		active.Set(index)
		if !pl.Playing() {
			return
		}
		delay := time.Duration(0)
		if index+1 < len(lines) {
			delay = max(time.Millisecond, lines[index+1].At-pos+20*time.Millisecond)
		}
		if index >= 0 {
			words := lines[index].Words
			if len(words) != 0 && pos < words[len(words)-1].End {
				delay = min(delay, 40*time.Millisecond)
				if delay == 0 {
					delay = 40 * time.Millisecond
				}
			}
		}
		if delay > 0 {
			stop = c.After(delay, update)
		}
	}
	pluginapi.WatchPlaybackPosition(pl, update)
	ui.OnCleanup(func() {
		if stop != nil {
			stop()
		}
	})
	update()

	rows := make([]ui.Element, len(lines))
	scroll.Children(func() {
		ui.Column().Style(style.Gap(6)).Children(func() {
			for i, lyric := range lines {
				on := func() bool { return active.Get() == i }
				line := ui.ButtonBase().Key(i).Style(
					style.Direction(style.Vertical), style.Align(style.Start), style.Padding(10, 12), style.Radius(12), style.Gap(6),
					style.Hover(style.Background(white.Alpha(.06))), style.Origin(0, .5),
				).FocusRing(false).Label(lyric.Text)
				rows[i] = line
				hover := ui.NewSignal(false)
				line.OnHover(hover.Set)
				scale := ui.AnimateTo(func() float32 {
					if on() {
						return 1
					}
					return .94
				}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: .1}})
				opacity := ui.AnimateTo(func() float32 {
					switch {
					case on():
						return 1
					case hover.Get():
						return .55
					default:
						return .28
					}
				}, ui.Animation{Duration: 380 * time.Millisecond})
				line.Style(style.Scale(scale.Get))
				line.Children(func() {
					ui.Column().Style(style.Align(style.Start), style.Gap(6), style.Opacity(opacity.Get)).Children(func() {
						font := style.Of(style.FontSize(st.size), style.FontWeight(style.Weight(st.weight)), style.LineHeight(st.lineHeight), style.LetterSpacing(-.4))
						ui.Show(func() bool { return len(lyric.Words) != 0 && on() }, func() {
							ui.RichText(func() {
								for wi, word := range lyric.Words {
									ui.Text(word.Text).Key(wi).Style(style.TextColor(func() style.Color {
										elapsed := (position.Get() - word.Start).Seconds()
										fraction := clamp01(float32(elapsed / max(.05, (word.End-word.Start).Seconds())))
										return white.Alpha(.38 + .62*fraction)
									}))
								}
							}).Style(font)
						}, func() {
							ui.Text(lyric.Text).Style(font, style.TextColor(white))
						})
						if lyric.Translation != "" {
							ui.Text(lyric.Translation).Style(style.FontSize(17), style.FontWeight(600), style.TextColor(white.Alpha(.7)))
						}
					})
				})
				line.OnClick(func() { pl.Seek(lyric.At) })
			}
		})
	})
	glide := ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond}}
	follow := func(index int) {
		box := scroll.Bounds()
		if box.H <= 0 {
			return
		}
		target := float32(0)
		if index >= 0 && index < len(rows) {
			row := rows[index].LayoutBounds()
			target = row.Y - box.Y + state.Y() - box.H*.3
		}
		state.ScrollTo(0, target, glide)
	}
	ui.Watch(active.Get, func(index, _ int) { follow(index) })
	ui.Watch(func() bool { return scroll.Size().Get().Height > 0 }, func(laidOut, _ bool) {
		if laidOut {
			follow(active.Peek())
		}
	})
}

// queuePane virtualizes the play order and follows the active item.
func (view *Home) queuePane() {
	pl := view.host.Playback()
	type entry struct {
		index int
		track pluginapi.Track
	}
	type key struct {
		index int
		owner string
		id    int64
		ref   string
	}
	at := ui.NewMemo(func() int {
		order, i := pl.PlayOrder()
		if i < 0 || i >= len(order) {
			return -1
		}
		return i
	})
	current := ui.NewMemo(func() int {
		if i := at.Get(); i >= 0 {
			order, _ := pl.PlayOrder()
			return order[i]
		}
		return -1
	})
	items := func() []entry {
		order, _ := pl.PlayOrder()
		tracks := pl.Queue()
		out := make([]entry, 0, len(order))
		for _, i := range order {
			if i >= 0 && i < len(tracks) {
				out = append(out, entry{i, tracks[i]})
			}
		}
		return out
	}
	l := ui.List(items, func(item entry) key {
		return key{item.index, item.track.Source, item.track.ID, item.track.Ref}
	}, func(item entry, _ ui.ListRow) {
		tr := &item.track
		playing := func() bool { return current.Get() == item.index }
		hovered := ui.NewSignal(false)
		row := ui.ButtonBase().Key(item.index).Style(
			style.Height(58), style.Padding(0, 10), style.Gap(14), style.Radius(12), style.Align(style.Center),
			style.Background(func() style.Color {
				if playing() {
					return white.Alpha(.12)
				}
				if hovered.Get() {
					return white.Alpha(.08)
				}
				return style.Transparent
			}),
		).OnHover(hovered.Set).FocusRing(false).Label(tr.Name).ContextMenu(view.songItems(tr, 0))
		if !tr.Playable() {
			row.Style(style.Opacity(.4))
		}
		row.Children(func() {
			view.cover(tr.Album.PicURL, 96, 42, 7)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Text(tr.Name).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
				view.artistLinks(tr, white.Alpha(.55), white).Style(style.FontSize(12.5), style.SingleLine(true))
			})
			ui.Text(clock(tr.Length())).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(white.Alpha(.4)))
		})
		row.OnClick(func() {
			if tr.Playable() && !playing() {
				pl.Jump(item.index)
			}
		})
	})
	l.Key("queue").Style(style.Grow(1), style.Padding(8, 0, 40, 0), style.Gap(2))
	if i := at.Get(); i >= 0 {
		l.ScrollTo(i, style.Start)
	}
	ui.Watch(at.Get, func(i, _ int) {
		if i >= 0 {
			l.Reveal(i, 0, 58)
		}
	})
}
