package qqmusic

import (
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/pluginapi/lyrics"
)

// Through the quiet parts of a song, its intro, an interlude or its outro,
// the lyrics dim, and one of its hot comments (热评) rises in where they
// were, down the lyrics pane or in the middle of the stage, with who wrote
// it and how many liked it, giving way as the singing comes back. A long quiet shows a few, one after another; a song without
// lyrics shows them all along. A click on one opens the comments. The
// listener turns them on (settings.HotComments).

const (
	quietLeast = 8 * time.Second         // the shortest quiet a comment shows in
	quietLead  = 1200 * time.Millisecond // into the quiet before it shows
	quietTail  = 1000 * time.Millisecond // before the singing, it is gone
	quietSlot  = 10 * time.Second        // about how long each shows in a long quiet
	quietRunes = 140                     // the longest comment shown
)

// quietState is the quiet parts of the song Now Playing shows, and the
// comment shown in one, kept as it fades away.
type quietState struct {
	track  int64
	lines  int // how many lines they were found among
	quiets []lyrics.Quiet
	cm     *pluginapi.Comment
}

// quietComment returns the hot comment to show at pos, nil for none, and
// how long until that changes, 0 for never.
func (h *Home) quietComment(tr *pluginapi.Track, lines []lyrics.Line, loaded bool, pos time.Duration) (*pluginapi.Comment, time.Duration) {
	if h.preferences == nil || !h.preferences.HotComments {
		return nil, 0
	}
	qs := &h.quiet
	if qs.track != tr.ID || qs.lines != len(lines) || qs.quiets == nil {
		qs.track, qs.lines = tr.ID, len(lines)
		qs.quiets = lyrics.Quiets(lines, tr.Length(), quietLeast)
		if len(lines) == 0 && loaded && tr.Length() >= quietLeast {
			qs.quiets = []lyrics.Quiet{{From: 0, To: tr.Length()}}
		}
		if qs.quiets == nil {
			qs.quiets = []lyrics.Quiet{}
		}
	}
	var hot []*pluginapi.Comment
	if cs := &h.comments; cs.track == tr.ID {
		for i := range cs.hot {
			if n := utf8.RuneCountInString(cs.hot[i].Content); n > 0 && n <= quietRunes {
				hot = append(hot, &cs.hot[i])
			}
		}
	}
	if len(hot) == 0 {
		return nil, 0
	}
	shown := 0 // the comments the quiets before showed
	for _, q := range qs.quiets {
		from, to := q.From+quietLead, q.To-quietTail
		if pos < from {
			return nil, from - pos
		}
		// As many as fit about a slot each, sharing the quiet evenly.
		slots := max(1, int((to-from+quietSlot/2)/quietSlot))
		each := (to - from) / time.Duration(slots)
		if pos < to {
			slot := min(int((pos-from)/each), slots-1)
			next := to
			if slot+1 < slots {
				next = from + time.Duration(slot+1)*each
			}
			return hot[(shown+slot)%len(hot)], next - pos
		}
		shown += slots
	}
	return nil, 0
}

// quietView follows the next quiet interval while this lyrics pane is shown.
func (h *Home) quietView(tr *pluginapi.Track, lines []lyrics.Line, loaded bool) (func() *pluginapi.Comment, func() float32) {
	c, pl := ui.Current(), h.host.Playback()
	cs := h.commentsFor(tr)
	shown := ui.NewSignal[*pluginapi.Comment](nil)
	kept := ui.NewSignal[*pluginapi.Comment](nil)
	var stop func()
	var update func()
	update = func() {
		if stop != nil {
			stop()
			stop = nil
		}
		cm, next := h.quietComment(tr, lines, loaded, pl.Position())
		if cm != nil {
			kept.Set(cm)
		}
		shown.Set(cm)
		if pl.Playing() && next > 0 {
			stop = c.After(next+20*time.Millisecond, update)
		}
	}
	update()
	ui.Watch(cs.change.Get, func(uint64, uint64) { update() })
	ui.Watch(func() time.Duration {
		if pl.Playing() {
			return -1
		}
		return pl.Position()
	}, func(time.Duration, time.Duration) { update() })
	ui.OnCleanup(func() {
		if stop != nil {
			stop()
		}
	})
	dim := ui.AnimateTo(func() float32 {
		if shown.Get() != nil {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 600 * time.Millisecond})
	return kept.Get, dim.Get
}

const quietFaded = 0.06

func quietUnder(e ui.Element, dim func() float32) ui.Element {
	return e.Style(s.Invisible(func() bool { return dim() > .98 }),
		s.Opacity(func() float32 { return 1 - (1-quietFaded)*dim() }))
}

func (h *Home) quietCard(comment func() *pluginapi.Comment, dim, top func() float32) {
	h.quietCards(comment, dim, 22, func(card ui.Element) {
		card.Style(s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(24))
	})
}

func (h *Home) stageQuiet(comment func() *pluginapi.Comment, dim func() float32, f, w float32) {
	ui.Column().Key("quiet-stage").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).Children(func() {
		h.quietCards(comment, dim, min(34, max(24, f*.55)), func(card ui.Element) { card.Style(s.Width(min(760, w*.6))) })
	})
}

func (h *Home) quietCards(comment func() *pluginapi.Comment, dim func() float32, size float32, place func(ui.Element)) {
	ui.Show(func() bool { return dim() > .01 }, func() {
		ui.DynamicOn(comment, func(cm *pluginapi.Comment) {
			if cm != nil {
				h.hotCard(cm, dim, size, place)
			}
		})
	})
}

// hotCard shows the hot comment kept, its words at size, as far in as dim;
// place puts it where it goes.
func (h *Home) hotCard(cm *pluginapi.Comment, dim func() float32, size float32, place func(ui.Element)) {
	card := ui.ButtonBase().Key(cm.ID).Style(s.Direction(s.Vertical), s.Align(s.Start), s.Padding(16, 12), s.Gap(14), s.Radius(14),
		s.Opacity(dim), s.Hover(s.Background(white.Alpha(.06))), s.Enter(s.Y(16)), s.Exit(s.Y(16)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: .1}}, Pose: true})).FocusRing(false).Label("查看评论")
	place(card)

	card.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(white.Alpha(0.5))).Children(func() {
			ui.Icon(iconComment).Style(s.Width(14), s.Height(14))
			ui.Text("热评").Style(s.FontSize(12.5), s.FontWeight(700), s.LetterSpacing(0.6))
		})
		ui.Text(cm.Content).Style(s.FontSize(size), s.FontWeight(600), s.LineHeight(1.5), s.TextColor(white.Alpha(0.92)), s.MaxLines(6))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			h.avatar(cm.User.AvatarURL, 22, white.Alpha(0.1))
			ui.Text(cm.User.Nickname).Style(s.FontSize(13), s.TextColor(white.Alpha(0.6)), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			if cm.LikedCount > 0 {
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Margin(0, 0, 0, 6), s.TextColor(white.Alpha(0.45))).Children(func() {
					ui.Icon(iconThumb).Style(s.Width(13), s.Height(13))
					ui.Text(count(cm.LikedCount)).Style(s.FontSize(12), s.FontFeatures("tnum"))
				})
			}
		})
	})
	card.OnClick(func() {
		h.choosePane(paneComments)
	})
}
