package qqmusic

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/sdk/desktop"
	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/pluginapi/lyrics"
)

const (
	desktopLyricsWidth  = 900
	desktopLyricsHeight = 160
)

func (view *Home) desktopLyricsView() {
	ui.Current().Root().Style(s.Background(s.Transparent))
	read := pluginapi.DesktopLyricsView(view.host)
	ui.Box().Style(s.Width(desktopLyricsWidth), s.Height(desktopLyricsHeight)).Children(func() {
		ui.DynamicOn(func() pluginapi.DesktopLyricsState {
			state := read()
			state.Locked, state.PointerInside = false, false
			return state
		}, func(state pluginapi.DesktopLyricsState) {
			view.desktopLyricsLyrics(state)
		})
		ui.Show(func() bool { return !read().Locked }, func() {
			// The toolbar is above the native drag area and remains clickable.
			ui.Box().Key("drag").Style(s.Position(s.Absolute), s.Top(46), s.Left(0), s.Right(0), s.Bottom(0)).DragWindow()
			ui.Show(func() bool { return read().PointerInside }, func() {
				view.desktopLyricsControls(read)
			})
		})
	})
}

func (view *Home) desktopLyricsLyrics(state pluginapi.DesktopLyricsState) {
	pl := view.host.Playback()
	ui.Column().Key("lyrics").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(desktopLyricsWidth), s.Height(desktopLyricsHeight), s.Justify(s.End), s.Align(s.Center), s.Padding(0, 0, 2, 0), s.Gap(4)).PassThrough(true).Children(func() {
		ui.DynamicOn(pl.Current, func(tr *pluginapi.Track) {
			if tr == nil {
				return
			}
			ui.Dynamic(func() {
				lines, loaded := pl.Lyrics()
				switch {
				case !loaded:
					desktopLyricsMessage(tr.Name, 28, 800, desktopLyricsForeground(state), state.FontFamily)
				case len(lines) == 0:
					desktopLyricsMessage(desktopLyricsTrackLabel(tr), 26, 700, desktopLyricsForeground(state), state.FontFamily)
				default:
					view.desktopLyricsLines(state, lines, desktopLyricsPosition(pl, lines))
				}
			})
		})
	})
}

type desktopLyricsProgress struct {
	line, words int
}

func desktopLyricsPosition(pl pluginapi.PlaybackControls, lines []lyrics.Line) func() desktopLyricsProgress {
	c := ui.Current()
	progress := ui.NewSignal(desktopLyricsProgress{})
	var stop func()
	var tick func()
	tick = func() {
		if stop != nil {
			stop()
			stop = nil
		}
		pos := pl.Position()
		at := lyrics.Index(lines, pos)
		next := desktopLyricsProgress{line: at}
		if at >= 0 {
			for _, word := range lines[at].Words {
				if pos >= word.End {
					next.words++
				}
			}
		}
		progress.Set(next)
		if pl.Playing() {
			stop = c.After(33*time.Millisecond, tick)
		}
	}
	tick()
	pluginapi.WatchPlaybackPosition(pl, tick)
	ui.OnCleanup(func() {
		if stop != nil {
			stop()
		}
	})
	return progress.Get
}

func (view *Home) desktopLyricsControls(read func() pluginapi.DesktopLyricsState) {
	fill := s.RGBA(24, 24, 28, 0.82)
	fg := s.RGBA(255, 255, 255, 0.9)
	muted := s.RGBA(255, 255, 255, 0.68)
	ui.Row().Key("toolbar").Style(s.Position(s.Absolute), s.Top(8), s.Left((desktopLyricsWidth-360)/2), s.Height(38), s.Padding(0, 8, 0, 8), s.Gap(1), s.Align(s.Center), s.Radius(19), s.Background(fill), s.BorderWidth(0.5), s.BorderColor(s.RGBA(255, 255, 255, 0.12))).Children(func() {
		iconButton(iconUnlock, 17, fg, "锁定桌面歌词").OnClick(func() {
			view.host.ToggleDesktopLyricsLock()
		})
		iconButton(iconPrev, 17, fg, "上一首").OnClick(func() {
			view.host.Playback().Prev()
		})
		playButton(view.host.Playback().Playing, 17, fg).OnClick(func() {
			view.host.Playback().TogglePlay()
		})
		iconButton(iconNext, 17, fg, "下一首").OnClick(func() {
			view.host.Playback().Next()
		})
		update := func(change func(*pluginapi.DesktopLyricsState)) {
			prefs := read()
			change(&prefs)
			view.host.SetDesktopLyricsStyle(prefs.ShowTranslation, prefs.FontSize, prefs.Color)
		}
		desktopLyricsTextButton("译", func() s.Color {
			if read().ShowTranslation {
				return fg
			}
			return muted
		}, "切换翻译").OnClick(func() {
			update(func(p *pluginapi.DesktopLyricsState) { p.ShowTranslation = !p.ShowTranslation })
		})
		desktopLyricsTextButton("A-", func() s.Color { return fg }, "减小字号").OnClick(func() {
			update(func(p *pluginapi.DesktopLyricsState) { p.FontSize = max(22, p.FontSize-2) })
		})
		desktopLyricsTextButton("A+", func() s.Color { return fg }, "增大字号").OnClick(func() {
			update(func(p *pluginapi.DesktopLyricsState) { p.FontSize = min(40, p.FontSize+2) })
		})
		desktopLyricsColorButton(func() s.Color { return view.desktopLyricsAccent(read()) }, "切换歌词颜色").OnClick(func() {
			update(func(p *pluginapi.DesktopLyricsState) { p.Color = (p.Color + 1) % len(desktopLyricsColors) })
			if settings, ok := view.host.(pluginapi.LyricsSettingsServices); ok {
				settings.SetDesktopLyricsColor("")
			}
		})
		iconButton(iconX, 17, muted, "关闭桌面歌词").OnClick(func() {
			view.host.HideDesktopLyrics()
		})
	})
}

func desktopLyricsMessage(text string, fontSize float32, weight int, color s.Color, font string) {
	lineHeight := fontSize * 1.2
	ui.Box().Style(s.Width(desktopLyricsWidth), s.Height(lineHeight+4)).Children(func() {
		ui.Text(text).Style(s.Position(s.Absolute), s.Top(2), s.Left(0), s.Width(desktopLyricsWidth), s.Font(font), s.FontSize(fontSize), s.FontWeight(s.Weight(weight)), s.FixedLineHeight(lineHeight), s.TextColor(s.RGBA(0, 0, 0, 0.72)), s.TextAlign(s.Center), s.SingleLine(true)).Label("桌面歌词提示阴影")
		ui.Text(text).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(desktopLyricsWidth), s.Font(font), s.FontSize(fontSize), s.FontWeight(s.Weight(weight)), s.FixedLineHeight(lineHeight), s.TextColor(color), s.TextAlign(s.Center), s.SingleLine(true)).Label("桌面歌词提示")
	})
}

func desktopLyricsTextButton(text string, color func() s.Color, label string) ui.Element {
	b := ui.ButtonBase().Style(s.Width(32), s.Height(32), s.Align(s.Center), s.Justify(s.Center), s.Radius(999), s.TextColor(color)).Label(label)
	b.Style(s.Hover(s.Background(s.RGBA(128, 128, 128, 0.14))))
	b.Children(func() { ui.Text(text).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true)) })
	return b
}

func desktopLyricsColorButton(color func() s.Color, label string) ui.Element {
	b := ui.ButtonBase().Style(s.Width(32), s.Height(32), s.Align(s.Center), s.Justify(s.Center), s.Radius(999)).Label(label)
	b.Style(s.Hover(s.Background(s.RGBA(128, 128, 128, 0.14))))
	b.Children(func() { ui.Box().Style(s.Width(12), s.Height(12), s.Radius(999), s.Background(color)) })
	return b
}

func desktopLyricsForeground(state pluginapi.DesktopLyricsState) s.Color {
	return desktop.LyricsColor(state.CustomColor, s.RGBA(255, 255, 255, 0.96))
}

func (view *Home) desktopLyricsAccent(state pluginapi.DesktopLyricsState) s.Color {
	if color, ok := desktop.ParseLyricsColor(state.CustomColor); ok {
		return color
	}
	return view.desktopLyricsPreset(state.Color)
}

func (view *Home) desktopLyricsPreset(preset int) s.Color {
	if preset == 0 {
		if view.pal.accent.A != 0 {
			return view.pal.accent
		}
		return s.RGB(255, 116, 80)
	}
	return desktopLyricsColors[preset%len(desktopLyricsColors)]
}

var desktopLyricsColors = []s.Color{
	s.RGB(53, 197, 240),
	s.RGB(255, 209, 102),
	s.RGB(255, 107, 157),
	s.RGB(95, 215, 135),
	s.RGB(120, 170, 255),
	s.RGB(180, 120, 255),
	s.RGB(255, 145, 85),
	s.RGB(245, 245, 245),
}

func desktopLyricsTrackLabel(tr *pluginapi.Track) string {
	if artists := tr.ArtistNames(); artists != "" {
		return tr.Name + " - " + artists
	}
	return tr.Name
}

func (view *Home) desktopLyricsLines(state pluginapi.DesktopLyricsState, lines []lyrics.Line, progress func() desktopLyricsProgress) {
	fontSize := state.FontSize
	if fontSize <= 0 {
		fontSize = 30
	}
	textLineHeight := fontSize * 1.2
	rowHeight := textLineHeight + 4
	pairHeight := rowHeight*2 + 4
	previous, shifted := -1, false
	ui.DynamicOn(func() int { return progress().line }, func(at int) {
		if at < 0 {
			previous = -1
			desktopLyricsMessage(lines[0].Text, 28, 800, desktopLyricsForeground(state), state.FontFamily)
		}
	})
	ui.Show(func() bool { return progress().line >= 0 }, func() {
		ui.Box().Style(s.Width(desktopLyricsWidth), s.Height(pairHeight), s.Overflow(s.Clip)).Children(func() {
			ui.DynamicOn(func() int { return progress().line }, func(at int) {
				if at < 0 {
					return
				}
				shifted = previous >= 0
				previous = at
				pair := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0))
				if shifted {
					pair.Style(s.Enter(s.Y(pairHeight)))
				}
				pair.Style(s.Exit(s.Y(-pairHeight)), ui.Animate(&ui.Transition{
					Animation: ui.Animation{Duration: 260 * time.Millisecond}, Pose: true,
				})).Children(func() {
					view.desktopLyricsPair(state, lines[at], func() int { return progress().words }, fontSize, textLineHeight, rowHeight)
				})
			})
		})
	})
}

func (view *Home) desktopLyricsPair(state pluginapi.DesktopLyricsState, l lyrics.Line, words func() int, fontSize, textLineHeight, rowHeight float32) {
	ui.Column().Style(s.Width(desktopLyricsWidth), s.Height(rowHeight*2+4), s.Gap(4), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(desktopLyricsWidth), s.Height(rowHeight)).Children(func() {
			// Keep the shadow inside the original-line box. An absolute
			// translation shadow here would be positioned against the whole pair
			// and cover the original lyric.
			if len(l.Words) == 0 {
				ui.Text(l.Text).Style(s.Position(s.Absolute), s.Top(2), s.Left(0), s.Width(desktopLyricsWidth), s.Font(state.FontFamily), s.FontSize(fontSize), s.FontWeight(800), s.FixedLineHeight(textLineHeight), s.TextColor(s.RGBA(0, 0, 0, 0.72)), s.TextAlign(s.Center), s.SingleLine(true)).Label("桌面歌词原文阴影")
				ui.Text(l.Text).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(desktopLyricsWidth), s.Font(state.FontFamily), s.FontSize(fontSize), s.FontWeight(800), s.FixedLineHeight(textLineHeight), s.TextColor(desktopLyricsForeground(state)), s.TextAlign(s.Center), s.SingleLine(true)).Label("桌面歌词原文")
				return
			}
			spans := func() []ui.Span { return view.desktopLyricsWordSpans(state, l.Words, words(), fontSize) }
			// Derive the shadow from the already-built foreground spans. Keeping
			// the exact same runs is important: a space belongs to the preceding
			// word in YRC, and rebuilding the runs independently can move only the
			// shadow when the lyric contains spaces.
			shadowSpans := desktopLyricsShadowSpans(spans())
			ui.Spans(shadowSpans).Style(s.Position(s.Absolute), s.Top(2), s.Left(0), s.Width(desktopLyricsWidth), s.Font(state.FontFamily), s.FontSize(fontSize), s.FontWeight(800), s.FixedLineHeight(textLineHeight), s.TextAlign(s.Center), s.SingleLine(true)).Label("桌面歌词原文阴影")
			ui.Spans(spans).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(desktopLyricsWidth), s.Font(state.FontFamily), s.FontSize(fontSize), s.FontWeight(800), s.FixedLineHeight(textLineHeight), s.TextAlign(s.Center), s.SingleLine(true)).Label("桌面歌词原文")
		})
		if state.ShowTranslation && l.Translation != "" {
			ui.Box().Style(s.Width(desktopLyricsWidth), s.Height(rowHeight)).Children(func() {
				accent := view.desktopLyricsAccent(state)
				ui.Text(l.Translation).Style(s.Position(s.Absolute), s.Top(2), s.Left(0), s.Width(desktopLyricsWidth), s.Font(state.FontFamily), s.FontSize(fontSize), s.FontWeight(600), s.FixedLineHeight(textLineHeight), s.TextColor(s.RGBA(0, 0, 0, 0.72)), s.TextAlign(s.Center), s.SingleLine(true)).Label("桌面歌词译文阴影")
				ui.Text(l.Translation).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(desktopLyricsWidth), s.Font(state.FontFamily), s.FontSize(fontSize), s.FontWeight(600), s.FixedLineHeight(textLineHeight), s.TextColor(accent.Alpha(0.96)), s.TextAlign(s.Center), s.SingleLine(true)).Label("桌面歌词译文")
			})
		} else {
			ui.Box().Style(s.Width(desktopLyricsWidth), s.Height(rowHeight))
		}
	})
}

func (view *Home) desktopLyricsWordSpans(state pluginapi.DesktopLyricsState, words []lyrics.Word, filled int, fontSize float32) []ui.Span {
	accent := view.desktopLyricsAccent(state)
	spans := make([]ui.Span, 0, len(words))
	for i, w := range words {
		color := s.RGBA(255, 255, 255, 0.96)
		if i < filled {
			color = accent
		}
		spans = append(spans, ui.Span{Text: w.Text, Style: s.Of(s.FontSize(fontSize), s.FontWeight(800), s.TextColor(color))})
	}
	return spans
}

func desktopLyricsShadowSpans(foreground []ui.Span) []ui.Span {
	shadow := make([]ui.Span, len(foreground))
	for i, span := range foreground {
		span.Style = s.Of(span.Style, s.TextColor(s.RGBA(0, 0, 0, 0.72)))
		shadow[i] = span
	}
	return shadow
}
