package qqmusic

import (
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/sdk/pluginapi"
)

// scrubState is a progress bar's own: the value dragged, while it is, and
// the levels of the music its smoke follows.
type scrubState struct {
	level barState
}

func secs(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// scrubber shows how far the track is, and seeks where it is dragged or
// clicked: the bar thickens under the pointer, and its knob shows. With a
// smoke color, the bar is a comet while music plays: what has played is a
// streak brightening to the playhead, which glows and trails smoke that
// rises and fades, thicker as the music is louder.
func (h *Home) scrubber(st *scrubState, track, fill style.Color, height float32, smoke style.Color) ui.Element {
	return h.scrubberWithSmoke(st, track, fill, height, func() style.Color { return smoke })
}

func (h *Home) scrubberWithSmoke(st *scrubState, track, fill style.Color, height float32, smokeColor func() style.Color) ui.Element {
	c := ui.Current()
	pl := h.host.Playback()
	position := ui.NewSignal(pl.Position().Seconds())
	held, hovered := ui.NewSignal(false), ui.NewSignal(false)
	duration := func() float64 { return max(pl.Duration().Seconds(), 1) }
	s := ui.SliderBase(position, 0, duration).Style(style.Height(height), style.Cursor(style.CursorPointer)).
		FocusRing(false).Label("播放进度")
	seek := func() { pl.Seek(secs(min(position.Peek(), max(0, pl.Duration().Seconds()-1)))) }
	s.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			held.Set(true)
		case ui.PointerRelease:
			if held.Peek() {
				held.Set(false)
				seek()
			}
		case ui.PointerCancel:
			held.Set(false)
			position.Set(pl.Position().Seconds())
		}
	}).OnChange(func() {
		if !held.Peek() {
			seek()
		}
	}).OnHover(func(in bool) { hovered.Set(in) })

	// Keep the value used by keyboard and accessibility in step while the
	// paint callback follows the audio clock at the rate the fill needs.
	var timer func()
	var syncPosition func()
	syncPosition = func() {
		if timer != nil {
			timer()
			timer = nil
		}
		if !held.Peek() {
			position.Set(pl.Position().Seconds())
		}
		if pl.Playing() {
			timer = c.After(time.Second, syncPosition)
		}
	}
	syncPosition()
	ui.Watch(pl.Playing, func(_, _ bool) { syncPosition() })
	ui.Watch(pl.Current, func(_, _ *pluginapi.Track) { syncPosition() })
	ui.OnCleanup(func() {
		if timer != nil {
			timer()
		}
	})
	hot := ui.AnimateTo(func() float32 {
		if hovered.Get() || held.Get() {
			return 1
		}
		return 0
	}, ui.Snappy)
	smokeLevel := ui.AnimateTo(func() float32 {
		smoke := smokeColor()
		if smoke.A > 0 && h.settings.Smoke && pl.Playing() && !pl.Loading() && !held.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 600 * time.Millisecond})
	ui.Effect(func() {
		hot.Get()
		smokeLevel.Get()
		smokeColor()
		position.Get()
		held.Get()
		pl.Playing()
		pl.Current()
		s.Repaint()
	})
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		dur := pl.Duration().Seconds()
		at := position.Peek()
		if !held.Peek() && pl.Playing() {
			at = pl.Position().Seconds()
		}
		knob := hot.Peek()
		thick := 4 + 2*knob
		smoking := smokeLevel.Peek()
		frac := float32(0)
		if dur > 0 {
			frac = float32(min(1, max(0, at/dur)))
		}
		y := r.Y + (r.H-thick)/2
		head, cy := r.X+r.W*frac, r.Y+r.H/2
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
		// What has downloaded, a shade lighter.
		if got, ok := pl.Downloaded(); ok && float32(got) < 1 {
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * float32(got), H: thick}, track, thick/2)
		}
		played := ui.Rect{X: r.X, Y: y, W: max(thick, head-r.X), H: thick}
		if smoking > 0.01 {
			smoke := smokeColor()
			// A streak of light, brightest at the head.
			p.FillGradient(played, ui.LinearGradient{Angle: 90, Oklab: true,
				From: fill.Mix(smoke, smoking).Alpha(0.3), To: fill.Mix(smoke, 0.8*smoking)}, thick/2)
			lv, live := pl.Levels()
			st.level.step(p.Now(), lv, live)
			bass := st.level.group(0, 6)
			drawSmoke(p, head, cy, p.Now(), bass, smoke, smoking)
			// The glow of the head, swelling with the bass, and its core.
			glow := 9 + 8*bass
			p.Shadow(ui.Rect{X: head, Y: cy}, 0, 0, 0, glow, 2.5+2.5*bass, smoke.Alpha(0.95*smoking))
			core := thick * (1 + 0.25*bass)
			p.Fill(ui.Rect{X: head - core/2, Y: cy - core/2, W: core, H: core}, white.Mix(smoke, 0.15).Alpha(smoking), core/2)
		} else {
			p.Fill(played, fill, thick/2)
		}
		if knob > 0.01 {
			k := 12 * knob
			p.Shadow(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, k/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.3))
			p.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, fill, k/2)
		}
		switch {
		case smoking > 0.01 && (pl.Playing() || smoking < 1):
			// The smoke drifts slowly, under a point a frame at 30 frames
			// a second, which show it smooth for a quarter of what a 120 Hz
			// display would draw.
			p.RepaintAfter(time.Second / 30)
		case pl.Playing() && !held.Peek() && dur > 0 && r.W > 0:
			// Again when the fill has moved a pixel of the screen, which
			// takes a good part of a second, rather than every frame.
			perPixel := dur / float64(r.W*p.Scale())
			p.RepaintAfter(max(16*time.Millisecond, secs(perPixel)))
		}
	})
	return s
}

// Smoke from the playhead: wisps shed one after another, each drifting
// back along the bar and rising, growing and fading over its life. Where a
// wisp is follows from the time alone, so nothing is kept between frames.
const (
	smokeLife  = 1.4 // seconds
	smokeWisps = 36  // alive at once, at most
)

// drawSmoke draws the smoke of a playhead at (x, y) at now, thicker as
// loud (0 to 1) is higher, at opacity shown.
func drawSmoke(p *ui.Painter, x, y float32, now time.Time, loud float32, color style.Color, shown float32) {
	t := float64(now.UnixMilli()) / 1000
	interval := smokeLife / smokeWisps
	first := math.Floor(t / interval)
	for j := range smokeWisps {
		k := first - float64(j)
		age := float32(t - k*interval)
		if age < 0 || age > smokeLife {
			continue
		}
		// A wisp of its own: how fast it drifts and rises, how it curls,
		// how large it grows. Quiet music sheds fewer of them.
		r := func(o float64) float32 { return lineRandom(k, o) }
		if r(5) > 0.6+0.4*loud {
			continue
		}
		f := age / smokeLife
		wx := x - age*(12+22*r(1))
		wy := y - age*(12+18*r(2)) + float32(math.Sin(float64(age)*(2.5+2*float64(r(3)))+float64(r(4))*2*math.Pi))*6*f
		size := 3 + f*(12+10*r(4))
		alpha := 0.5 * float32(math.Pow(float64(1-f), 1.4)) * shown * (0.75 + 0.5*loud)
		p.Shadow(ui.Rect{X: wx, Y: wy}, 0, 0, 0, size, size*0.45, color.Alpha(alpha))
	}
}

// playbackPosition updates the time labels without rebuilding playback controls.
func playbackPosition(pl pluginapi.PlaybackControls) *ui.Signal[time.Duration] {
	c := ui.Current()
	value := ui.NewSignal(pl.Position())
	var stop func()
	var update func()
	update = func() {
		if stop != nil {
			stop()
			stop = nil
		}
		pos := pl.Position()
		value.Set(pos)
		if pl.Playing() {
			// clock rounds to the nearest second.
			next := time.Second - (pos+time.Second/2)%time.Second
			stop = c.After(next+10*time.Millisecond, update)
		}
	}
	update()
	pluginapi.WatchPlaybackPosition(pl, update)
	ui.Watch(pl.Current, func(_, _ *pluginapi.Track) { update() })
	ui.OnCleanup(func() {
		if stop != nil {
			stop()
		}
	})
	return value
}

func (h *Home) volumeSignal() *ui.Signal[float64] {
	if h.volumeView == nil {
		h.volumeView = ui.NewSignal(h.host.Volume())
		h.volumeOpen = ui.NewSignal(false)
	}
	return h.volumeView
}

func (h *Home) setVolume(v float64) {
	h.volumeSignal().Set(v)
	h.host.SetVolume(v)
}

// volumeButton shows the current volume and opens the vertical slider.
func (h *Home) volumeButton(color style.Color) {
	volume := h.volumeSignal()
	b := roundButton(16, color, "音量")
	b.Children(func() {
		ui.Icon(func() *ui.SVG { return volumeIcon(volume.Get()) }).Style(style.Width(16), style.Height(16))
	})
	b.OnClick(func() { h.volumeOpen.Set(!h.volumeOpen.Peek()) }).OnScroll(h.scrollVolume)
	pop := popoverColors(h.pal.dark)
	const arrow = 7
	ui.PopoverBase(b, h.volumeOpen, func(panel ui.Element) {
		panel.Key("volume-popover").Label("音量").Style(style.Width(52), style.Padding(11, 0, 12, 0),
			style.Radius(12), style.Background(pop.fill), style.BorderWidth(0.5), style.BorderColor(pop.edge),
			style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: style.RGBA(0, 0, 0, 0.2)}),
			style.Align(style.Center), style.Gap(8))
		panel.Draw(func(p *ui.Painter, r ui.Rect) {
			// The arrow pointing at the speaker, its sides edged as the
			// panel is, over the panel's border.
			cx, foot := r.X+r.W/2, r.Y+r.H
			tip := (&ui.Path{}).MoveTo(cx-arrow-1, foot-0.75).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot-0.75).Close()
			p.FillPath(tip, pop.fill)
			edge := (&ui.Path{}).MoveTo(cx-arrow-1, foot).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot)
			p.StrokePath(edge, 0.5, pop.edge)
		})
		ui.Text(func() string { return strconv.Itoa(int(volume.Get()*100+0.5)) + "%" }).
			Style(style.FontSize(11), style.FontWeight(500), style.FontFeatures("tnum"), style.TextColor(h.pal.muted))
		h.nativeVolumeSlider(pop)
	}, ui.Placement{Side: ui.SideTop, Align: style.Center, Offset: arrow + 3})
}

// nativeVolumeSlider is a vertical slider as AppKit draws one.
func (h *Home) nativeVolumeSlider(pop popover) {
	const knob, track = 20, 4
	volume := h.volumeSignal()
	pressed := ui.NewSignal(false)
	s := ui.SliderBase(volume, 0, 1, ui.SliderOptions{Orientation: ui.Vertical, Step: 0.01}).
		Key("volume").Style(style.Width(knob+8), style.Height(124), style.Padding(knob/2, 0, knob/2, 0)).
		AutoFocus().FocusRing(false).Label("音量").
		OnChange(func() { h.host.SetVolume(volume.Peek()) }).OnScroll(h.scrollVolume).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Button == 0 {
				switch ev.Kind {
				case ui.PointerPress:
					pressed.Set(true)
				case ui.PointerRelease, ui.PointerCancel:
					pressed.Set(false)
				}
			}
		})
	accent := h.pal.accent
	ui.Effect(func() { volume.Get(); pressed.Get(); s.Repaint() })
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		top, foot := r.Y+knob/2, r.Y+r.H-knob/2
		x := r.X + (r.W-track)/2
		y := foot - (foot-top)*float32(volume.Peek())
		p.Fill(ui.Rect{X: x, Y: top - track/2, W: track, H: foot - top + track}, pop.track, track/2)
		p.Fill(ui.Rect{X: x, Y: y, W: track, H: foot - y + track/2}, accent, track/2)
		k := ui.Rect{X: r.X + (r.W-knob)/2, Y: y - knob/2, W: knob, H: knob}
		p.Shadow(k, knob/2, 0, 0.5, 1.5, 0, style.RGBA(0, 0, 0, 0.3))
		p.Shadow(k, knob/2, 0, 1, 4, 0, style.RGBA(0, 0, 0, 0.12))
		fill := pop.knob
		if pressed.Peek() {
			fill = fill.Mix(style.RGB(0, 0, 0), 0.06)
		}
		p.Fill(k, fill, knob/2)
		p.Border(k, style.RGBA(0, 0, 0, 0.08), 0.5, knob/2)
	})
}

// scrollVolume turns the volume up as the wheel or the fingers scroll up.
func (h *Home) scrollVolume(ev ui.ScrollEvent) bool {
	h.setVolume(min(1, max(0, h.volumeSignal().Peek()-float64(ev.DY)/400)))
	return true
}

// volumeIcon is the speaker for volume v: silent, or with one or two waves.
func volumeIcon(v float64) *ui.SVG {
	switch {
	case v == 0:
		return iconMute
	case v < 0.4:
		return iconVolumeLow
	default:
		return iconVolume
	}
}

// muteButton toggles mute and restores the previous volume.
func (h *Home) muteButton(color style.Color) {
	volume := h.volumeSignal()
	b := roundButton(16, color, "静音")
	b.Children(func() {
		ui.Icon(func() *ui.SVG {
			if volume.Get() == 0 {
				return iconMute
			}
			return iconVolume
		}).Style(style.Width(16), style.Height(16))
	})
	b.OnClick(func() {
		if current := volume.Peek(); current > 0 {
			h.mutedFrom = current
			h.setVolume(0)
		} else {
			h.setVolume(max(h.mutedFrom, 0.5))
		}
	})
}

// volumeSlider is a slim slider with the speaker before it, which mutes.
func (h *Home) volumeSlider(color, track style.Color, width float32) {
	volume := h.volumeSignal()
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		h.muteButton(color)
		hovered, pressed := ui.NewSignal(false), ui.NewSignal(false)
		s := ui.SliderBase(volume, 0, 1).Key("volume").Style(style.Width(width), style.Height(16)).
			FocusRing(false).Label("音量").OnChange(func() { h.host.SetVolume(volume.Peek()) }).
			OnHover(func(on bool) { hovered.Set(on) }).OnPointer(func(ev ui.PointerEvent) {
			if ev.Button == 0 {
				switch ev.Kind {
				case ui.PointerPress:
					pressed.Set(true)
				case ui.PointerRelease, ui.PointerCancel:
					pressed.Set(false)
				}
			}
		})
		thickness := ui.AnimateTo(func() float32 {
			if hovered.Get() || pressed.Get() {
				return 5
			}
			return 4
		}, ui.Snappy)
		ui.Effect(func() { volume.Get(); thickness.Get(); s.Repaint() })
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			thick := thickness.Peek()
			y := r.Y + (r.H-thick)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(thick, r.W*float32(volume.Peek())), H: thick}, color, thick/2)
		})
	})
}

// transport is the row of controls: shuffle, previous, play, next, repeat.
func (h *Home) transport(color, dim, on style.Color, size float32) {
	pl := h.host.Playback()
	ui.Row().Style(style.Gap(size*0.5), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		iconButton(iconShuffle, size*0.62, dim, "随机播放").Style(style.TextColor(func() style.Color {
			if pl.Shuffle() {
				return on
			}
			return dim
		})).OnClick(pl.ToggleShuffle)

		iconButton(iconPrev, size*0.85, color, "上一首").OnClick(func() {
			pl.Prev()
		})

		playButton(pl.Playing, size*1.25, color).OnClick(func() {
			pl.TogglePlay()
		})

		iconButton(iconNext, size*0.85, color, "下一首").OnClick(func() {
			pl.Next()
		})
		repeatSize := size * 0.62
		roundButton(repeatSize, dim, "循环").Style(style.TextColor(func() style.Color {
			if pl.Repeat() != pluginapi.RepeatOff {
				return on
			}
			return dim
		})).OnClick(pl.CycleRepeat).Children(func() {
			ui.Icon(func() *ui.SVG {
				if pl.Repeat() == pluginapi.RepeatOne {
					return iconRepeat1
				}
				return iconRepeat
			}).Style(style.Width(repeatSize), style.Height(repeatSize))
		})
	})
}

// playerBar runs along the foot of the content: what plays, its controls
// and its progress, and the volume.
func (h *Home) playerBar() {
	p := h.pal
	pl := h.host.Playback()
	position := playbackPosition(pl)

	// Over the foot of the page: while content is under it, its edge frosts
	// it, with a hairline along the top.
	edge := ui.Box().Key("bottom-edge").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(playerBarHeight)).
		Material(glass.ScrollEdge{Hard: true, Bottom: true, Background: p.bg})

	edge.Style(style.Opacity(edgeShown(func() bool { h.edgeSignal().Get(); return h.underBottom }).Get))
	// The controls keep the middle, between sides that share what is left:
	// narrower, the middle gives up to 140 DIPs, and what plays keeps room
	// for its cover, some of its title and its heart.
	const controls = 4*32 + 3*4 // desktop lyrics, lyrics, queue and speaker
	ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(playerBarHeight), style.Padding(0, 20, 0, 20), style.Gap(20), style.Align(style.Center)).Children(func() {
		// What plays.
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(150)).Children(func() {
			ui.DynamicOn(pl.Current, func(tr *pluginapi.Track) {

				if tr == nil {
					ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {

						ui.Box().Style(style.Width(48), style.Height(48), style.Radius(8), style.Background(p.hover), style.Align(style.Center), style.Justify(style.Center)).Children(func() {

							ui.Icon(iconNote).Style(style.Width(18), style.Height(18), style.TextColor(p.faint))
						})

						ui.Text("未在播放").Style(style.FontSize(13), style.TextColor(p.muted))
					})
					return
				}
				info := ui.ButtonBase().Key("info").Style(style.Gap(12), style.Align(style.Center), style.Shrink(1), style.MinWidth(0)).FocusRing(false).Label("打开正在播放")

				hovered := ui.NewSignal(false)
				info.OnHover(func(in bool) { hovered.Set(in) })
				info.Children(func() {
					ui.Box().Style(style.Width(48), style.Height(48), style.NoShrink(true)).Children(func() {

						h.cover(tr.Album.PicURL, 120, 48, 8).Style(style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: p.cardShade}))

						ui.Show(hovered, func() {
							ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), style.Background(style.RGBA(0, 0, 0, 0.35)), style.TextColor(style.RGB(255, 255, 255))).Children(func() {

								ui.Icon(iconDown).Style(style.Width(18), style.Height(18), style.Rotate(180))
							})
						})
					})
					ui.Column().Style(style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
						ui.Text(tr.Name).Style(style.FontSize(13.5), style.FontWeight(600), style.SingleLine(true))
						// Follow buffering and errors without rebuilding the track's cover.
						ui.Show(func() bool { return !pl.Loading() && pl.Err() == "" }, func() {
							h.artistLinks(tr, p.muted, p.text).Style(style.FontSize(12), style.SingleLine(true))
						}, func() {
							ui.Text(func() string {
								if pl.Loading() {
									return pluginapi.PlaybackLoadingText(pl)
								}
								return pl.Err()
							}).Style(style.FontSize(12), style.SingleLine(true), style.TextColor(func() style.Color {
								if pl.Loading() {
									return p.muted
								}
								return p.accent
							}))
						})
					})
				})

				info.OnClick(func() {
					h.setNowPlaying(true)
				})

				h.likeButton(tr, 16, p.muted).Style(style.Margin(0, 0, 0, 4), style.NoShrink(true))
			})
		})

		// Controls over the progress.
		ui.Column().Style(style.Width(440), style.Shrink(1), style.MinWidth(300), style.Gap(0), style.Align(style.Stretch)).Children(func() {
			h.transport(p.text, p.muted, p.accent, 18)
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Margin(-4, 0, 0, 0)).Children(func() {

				ui.Text(func() string { return clock(position.Get()) }).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(p.faint), style.Width(34), style.TextAlign(style.End))

				h.scrubber(&h.barScrub, p.press, p.text.Alpha(0.75), 14, p.accent).Style(style.Grow(1))

				ui.Text(func() string { return clock(pl.Duration()) }).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(p.faint), style.Width(34))
			})
		})

		// Lyrics and volume.
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(controls), style.Justify(style.End), style.Align(style.Center), style.Gap(4)).Children(func() {
			iconButton(iconDesktopLyrics, 16, p.muted, "桌面歌词").Style(style.TextColor(func() style.Color {
				if h.host.DesktopLyricsVisible() {
					return p.accent
				}
				return p.muted
			})).OnClick(h.host.ToggleDesktopLyrics)
			ui.DynamicOn(func() bool { tr := pl.Current(); return tr != nil && tr.ProgramID != 0 }, func(episode bool) {
				label := "歌词"
				if episode {
					label = "节目简介"
				}
				iconButton(iconLyrics, 16, p.muted, label).Style(style.TextColor(func() style.Color {
					if h.nowPlayingSignal().Get() {
						return p.accent
					}
					return p.muted
				})).OnClick(func() {
					if pl.Current() != nil {
						h.choosePane(h.lyricsPaneChosen())
						h.setNowPlaying(true)
					}
				})
			})
			iconButton(iconQueue, 16, p.muted, "播放队列").OnClick(func() {
				if pl.Current() != nil {
					h.choosePane(paneQueue)
					h.setNowPlaying(true)
				}
			})
			h.eqButton(p)
			h.castButton(p)
			h.volumeButton(p.text.Alpha(0.75))
		})
	})
}
