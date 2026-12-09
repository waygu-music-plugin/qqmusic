package qqmusic

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/waygu-music-plugin/sdk/desktop"

	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/pluginapi/eq"
)

type playbackView struct {
	fullscreen                    playbackFullscreen
	pal                           palette
	settings                      pluginapi.Presentation
	stagePreferences              *ui.Signal[pluginapi.Presentation]
	volumeView                    *ui.Signal[float64]
	volumeOpen                    *ui.Signal[bool]
	mutedFrom                     float64
	barScrub                      scrubState
	npScrub                       scrubState
	nowPlaying                    bool
	npOpen                        bool
	npPane                        int
	npPaneView                    *ui.Signal[int]
	npPaneTop                     float32
	queueAt                       int
	backdropCache                 backdropCache
	npCoverState                  coverState
	wallState                     wallState
	castOpen                      *ui.Signal[bool]
	eqOpen                        *ui.Signal[bool]
	eqUI                          eqUIState
	eqSettings                    eq.Settings
	desktopLyrics                 pluginapi.DesktopLyricsState
	desktopLyricsTrackID          int64
	desktopLyricsShownAt          int
	desktopLyricsPreviousAt       int
	desktopLyricsScrollGeneration int
}

func (h *Home) closePlaybackView() {
	h.fullscreen.restore()
	if h.npOpen {
		h.host.SetMainWindowButtonsTheme(mygo.ThemeSystem)
	}
	h.npOpen = false
	if h.castOpen != nil {
		h.castOpen.Set(false)
	}
	if h.volumeOpen != nil {
		h.volumeOpen.Set(false)
	}
	h.setNowPlaying(false)
	h.resetEqualizerView()
}

func (h *Home) mainWindow() {
	h.ensureBoot()
	c := ui.Current()
	pl := h.host.Playback()
	if pl == nil {
		return
	}
	h.settings = h.host.Presentation()
	volume := h.volumeSignal()
	ui.Watch(h.host.Volume, func(value, _ float64) { volume.Set(value) })
	if h.host.EqualizerAvailable() {
		h.eqSettings = h.host.EqualizerSettings()
	}

	accentTheme := func(base *ui.Theme) *ui.Theme {
		t := *base
		p := paletteFor(base)
		t.Accent, t.AccentText, t.Selection = p.accent, p.onAccent, p.accent.Alpha(.3)
		return &t
	}
	c.SetThemes(accentTheme(ui.LightTheme()), accentTheme(ui.DarkTheme()))
	h.shortcuts(pl)

	if ui.Untrack(func() bool { return c.Vibrancy().Get() }) {
		c.Root().Style(style.Background(style.Transparent))
	}
	ui.Shortcut(0, ui.KeySpace, func() {
		if !h.searchInput.Focused() {
			pl.TogglePlay()
		}
	})
	shown, library := h.playingScene(pl)
	ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Show(library.Get, func() {
			ui.DynamicOn(c.Theme, func(theme *ui.Theme) {
				p := paletteFor(theme)
				h.pal = p
				ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
					ui.Column().Style(style.Width(sidebarWidth), style.Background(func() style.Color {
						if c.Vibrancy().Get() {
							return style.Transparent
						}
						return p.sidebar
					})).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill),
							style.Dynamic(func() style.Attr {
								top := float32(14)
								if c.TitleBar().Get().Left > 0 {
									top = topBar() + 4
								}
								return style.Padding(top, 14, 14, 14)
							})).DragWindow().Children(h.sidebar)
					})
					ui.Box().Key("main").Style(style.Grow(1), style.Background(p.bg), style.BorderColor(p.hairline), style.BorderWidth(0, 0, 0, 1)).
						Children(func() {
							h.content()
							h.pageTop()
							h.playerBar()
						})
				})
			})
		})
		h.nowPlayingLayer(shown)
	})
	desktop.ShowHostToasts(h.host)
}

func (h *Home) shortcuts(pl pluginapi.PlaybackControls) {
	back := func() {
		if h.nowPlaying {
			h.setNowPlaying(false)
			return
		}
		h.Back()
	}
	ui.Shortcut(0, ui.KeyBack, back)
	ui.Shortcut(0, ui.KeyForward, h.Forward)
	ui.Shortcut(ui.Cmd, ui.KeyBracketLeft, back)
	ui.Shortcut(ui.Cmd, ui.KeyBracketRight, h.Forward)
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		h.setNowPlaying(false)
		ui.Current().After(0, func() { h.searchInput.Focus() })
	})
	ui.Show(h.nowPlayingSignal(), func() {
		ui.Shortcut(0, ui.KeyEscape, func() {
			if !h.fullscreen.escape() {
				h.setNowPlaying(false)
			}
		})
		ui.DynamicOn(func() bool { return pl.Current() != nil }, func(hasTrack bool) {
			if hasTrack {
				for i, tab := range h.npTabs() {
					ui.Shortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { h.choosePane(tab.pane) })
				}
			}
		})
	})
}

func (h *Home) pageTop() {
	top, _ := h.insets()
	p := h.pal

	edge := ui.Box().Key("platform-top-edge").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(top)).
		DragWindow().Material(glass.ScrollEdge{Hard: true, Background: p.bg})

	edge.Style(style.Opacity(edgeShown(func() bool { h.edgeSignal().Get(); return h.underTop }).Get))
	ui.Show(func() bool {
		nav := h.navigation.Get()
		return nav.back || nav.forward
	}, func() {
		ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Left(20), style.Height(topBar()), style.Align(style.Center)).Children(func() {
			iconButton(iconBack, 18, p.muted, "返回").Disabled(func() bool { return !h.navigation.Get().back }).
				Style(style.Opacity(func() float32 {
					if h.navigation.Get().back {
						return 1
					}
					return 0.35
				})).OnClick(h.Back)
			ui.Show(func() bool { return h.navigation.Get().forward }, func() {
				iconButton(iconForward, 18, p.muted, "前进").OnClick(h.Forward)
			})
		})
	})
}

func (h *Home) savePresentation() {
	s := h.settings
	h.presentationState().Set(s)
	h.host.SetLyricsPresentation(s.LyricsStage, s.StageStyle, s.StageSparks)
}

func bitmap(art pluginapi.DecodedArtwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.Bitmap()
}

func (h *Home) songMenu(tr *pluginapi.Track, size float32, color style.Color) ui.Element {
	button := iconButton(iconMore, size, color, "更多")
	button.Menu(h.songItems(tr, 0))
	return button
}

func (h *Home) songItems(tr *pluginapi.Track, _ int64) func(*ui.Menu) {
	return func(m *ui.Menu) {
		m.Item("复制歌名").OnClick(func() {
			h.host.CopyText(tr.Name)
		})
		m.Item("复制歌名和歌手").OnClick(func() {
			h.host.CopyText(tr.Name + " - " + tr.ArtistNames())
		})
		m.Separator()
		m.Item("复制链接").OnClick(func() {
			h.host.CopyText("")
		})
		linked := tr.Album.ID != 0
		for _, artist := range tr.Artists {
			linked = linked || artist.ID != 0
		}
		if linked {
			m.Separator()
		}
		for _, artist := range tr.Artists {

			if artist.ID != 0 {
				m.Item("查看歌手：" + artist.Name).OnClick(func() {
					h.showRoute(Route{Page: "artist", Kind: "artist", ID: artist.ID})
				})
			}
		}

		if tr.Album.ID != 0 {
			m.Item("查看专辑：" + tr.Album.Name).OnClick(func() {
				h.showRoute(Route{Page: "album", Kind: "album", ID: tr.Album.ID})
			})
		}
	}
}

const heartRadio = "heart"

func radioLabel(name string) string {
	switch name {
	case heartRadio:
		return "心动模式"
	case "fm:DEFAULT":
		return "私人 FM · 推荐"
	case "fm:FAMILIAR":
		return "私人 FM · 熟悉"
	case "fm:EXPLORE":
		return "私人 FM · 探索"
	default:
		return "私人 FM"
	}
}

func (h *Home) exitRadio() {
	pl := h.host.Playback()
	if name := pl.Radio(); name != "" {
		pl.EndRadio()
		label := "私人 FM"
		if name == heartRadio {
			label = "心动模式"
		}
		h.host.Toast("已退出" + label)
	}
}
