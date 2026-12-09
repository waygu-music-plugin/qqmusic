package qqmusic

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	backend "github.com/waygu-music-plugin/qqmusic/internal/client"
	"github.com/waygu-music-plugin/sdk/pluginapi"
)

// commentState is the comments of the song or episode Now Playing shows:
// the hot ones, and the latest, loaded a page at a time as they scroll.
type commentState struct {
	track   int64
	thread  string // whose comments they are, as NetEase names it
	hot     []pluginapi.Comment
	latest  []pluginapi.Comment
	total   int
	more    bool
	loaded  bool
	loading bool
	err     string
	scroll  *ui.ScrollState
	change  *ui.Signal[uint64]
}

// commentPage is how many comments a page loads.
const commentPage = 30

// The current track has its own pagination and scroll position.
func (h *Home) commentsFor(tr *pluginapi.Track) *commentState {
	cs := &h.comments
	if cs.track != tr.ID {
		h.commentsGeneration++
		*cs = commentState{track: tr.ID, thread: strconv.FormatInt(tr.ID, 10), scroll: ui.NewScrollState(), change: ui.NewSignal(uint64(0))}
		h.loadComments()
	}
	return cs
}

var loadQQCommentPage = backend.ThreadComments

func (h *Home) loadComments() {
	ctx := h.scope
	cs := &h.comments
	if cs.loading {
		return
	}
	thread, offset, generation := cs.thread, len(cs.latest), h.commentsGeneration
	cs.loading, cs.err = true, ""
	cs.publish()
	go func() {
		raw, err := loadQQCommentPage(ctx, thread, offset, commentPage)
		h.postResult(ctx, func() {
			if h.commentsGeneration != generation {
				return
			}
			defer cs.publish()
			cs.loading = false
			if err != nil {
				cs.err = "评论加载失败"
				return
			}
			page := qqComments(raw)
			cs.loaded = true
			if offset == 0 {
				cs.hot = page.Hot
			}
			seen := make(map[int64]bool, len(cs.latest))
			for _, cm := range cs.latest {
				seen[cm.ID] = true
			}
			for _, cm := range page.Latest {
				if !seen[cm.ID] {
					cs.latest = append(cs.latest, cm)
				}
			}
			cs.total, cs.more = page.Total, page.More && len(page.Latest) > 0
		})
	}()
}

// commentsTab names the comments' pane, with how many there are.
func (h *Home) commentsTab() string {
	if n := h.commentCount(); n > 0 {
		return "评论 " + count(n)
	}
	return "评论"
}

// commentCount is the count the comments' tab shows: the last song's
// while the next one's loads, so that it rolls from one to the other.
func (h *Home) commentCount() int {
	if signal := h.comments.change; signal != nil {
		signal.Get()
	}
	switch cs := &h.comments; {
	case cs.loaded:
		h.tabCount.n = cs.total
		return cs.total
	case cs.err != "":
		return 0
	}
	return h.tabCount.n
}

// rollState is a count as it rolls from one value to another.
func (cs *commentState) publish() {
	if cs.change != nil {
		cs.change.Set(cs.change.Peek() + 1)
	}
}

type rollState struct{ n int }

const rollLine = 16

func rollCount(countValue func() int, fg func() style.Color) {
	type digit struct {
		at   int
		text rune
	}
	digits := ui.NewMemoFunc(func() []rune {
		n := countValue()
		if n <= 0 {
			return nil
		}
		return []rune(" " + count(n))
	}, slices.Equal[[]rune])
	ui.Row().Style(style.Overflow(style.ClipY)).Children(func() {
		items := func() []digit {
			chars := digits.Get()
			out := make([]digit, len(chars))
			for i, ch := range chars {
				out[i] = digit{len(chars) - 1 - i, ch}
			}
			return out
		}
		ui.For(items, func(d digit) int { return d.at }, func(d digit) {
			ui.DynamicOn(func() rune {
				chars := digits.Get()
				i := len(chars) - d.at - 1
				if i < 0 {
					return ' '
				}
				return chars[i]
			}, func(ch rune) {
				roll := ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: .15}, Delay: time.Duration(d.at) * 30 * time.Millisecond}
				ui.Text(string(ch)).Style(style.FontSize(13), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(fg),
					ui.Animate(&ui.Transition{Animation: roll, Pose: true}), style.Enter(style.Y(rollLine)), style.Exit(style.Y(-rollLine)))
			})
		})
	})
}

// count formats a count as people in China read it, to a tenth of a 万.
func count(n int) string {
	if n >= 1e4 && n < 1e6 {
		return fmt.Sprintf("%.1f万", float64(n)/1e4)
	}
	return plays(float64(n))
}

type commentKey struct {
	hot bool
	id  int64
}

// commentsPane lists the comments of tr: the hot ones, then the latest,
// which load on as they scroll into view.
func (h *Home) commentsPane(tr *pluginapi.Track) {
	cs := h.commentsFor(tr)
	ui.Dynamic(func() {
		cs.change.Get()
		h.renderComments(cs)
	})
}

func (h *Home) renderComments(cs *commentState) {
	c := ui.Current()
	if len(cs.hot) == 0 && len(cs.latest) == 0 {
		if cs.loading || !cs.loaded && cs.err == "" {
			ui.Column().Style(style.Grow(1), style.Padding(4, 8, 0, 0), style.Gap(2)).Children(func() {
				s := npShimmer()
				s.text(13, 1.3).Style(style.Width(56), style.Margin(18, 12, 6, 12))
				commentSkeleton(s, 6)
			})
			return
		}
		ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(14)).Children(func() {
			switch {
			case cs.err != "":
				ui.Text(cs.err).Style(style.FontSize(15), style.TextColor(white.Alpha(0.5)))
				pillButton(iconComment, "重试", white.Alpha(0.14), white).OnClick(func() {
					h.loadComments()
				})
			default:
				ui.Icon(iconComment).Style(style.Width(40), style.Height(40), style.TextColor(white.Alpha(0.3)))
				ui.Text("还没有评论，快来抢沙发").Style(style.FontSize(17), style.FontWeight(600), style.TextColor(white.Alpha(0.45)))
			}
		})
		return
	}
	now := c.Now()
	scroll := ui.ScrollView().Key("comments").Style(style.Grow(1), style.Padding(4, 8, 48, 0)).TrackScroll(cs.scroll)
	scroll.Children(func() {
		ui.Column().Style(style.Gap(2)).Children(func() {
			if len(cs.hot) > 0 {
				commentHeading("精彩评论")
				for i := range cs.hot {
					h.commentRow(&cs.hot[i], now)
				}
			}
			commentHeading("最新评论 " + count(cs.total))
			for i := range cs.latest {
				h.commentRow(&cs.latest[i], now)
			}
			if cs.loading {
				commentSkeleton(npShimmer(), 2)
			}
			ui.Row().Key("foot").Style(style.Height(56), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				switch {
				case cs.loading:
				case cs.err != "":
					retry := ui.ButtonBase().Key("retry").Style(style.Padding(6, 14), style.Radius(999), style.Background(white.Alpha(0.1))).Label("重试")
					retry.Children(func() {
						ui.Text("加载失败，点按重试").Style(style.FontSize(12.5), style.TextColor(white.Alpha(0.7)))
					})
					retry.OnClick(func() {
						h.loadComments()
					})
				case !cs.more:
					ui.Text("没有更多评论了").Style(style.FontSize(12), style.TextColor(white.Alpha(0.35)))
				}
			})
			ui.Box().Key("end").Style(style.Height(0))
		})
	})
	if cs.more && !cs.loading && cs.err == "" {
		ui.Watch(func() bool {
			return cs.scroll.Y() > 0 && cs.scroll.MaxY()-cs.scroll.Y() < 480
		}, func(near, _ bool) {
			if near {
				h.loadComments()
			}
		})
	}
}

func commentHeading(title string) {
	ui.Text(title).Style(style.FontSize(13), style.FontWeight(700), style.TextColor(white.Alpha(0.55)), style.LetterSpacing(0.2), style.Padding(18, 12, 6, 12))
}

// commentRow is a comment: who wrote it, what, and what it replies to,
// when, from where, and how many liked it, with a thumb to like it too.
func (h *Home) commentRow(cm *pluginapi.Comment, now time.Time) {
	ui.Row().Style(style.Padding(12), style.Gap(12), style.Radius(12), style.Align(style.Start)).Children(func() {
		h.avatar(cm.User.AvatarURL, 34, white.Alpha(0.1))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(cm.User.Nickname).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(white.Alpha(0.6)), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				ui.Spacer()
				if cm.LikedCount > 0 {
					ui.Text(count(cm.LikedCount)+" 赞").Style(style.FontSize(12), style.TextColor(white.Alpha(0.6)))
				}
			})
			ui.Text(cm.Content).Style(style.FontSize(15), style.LineHeight(1.55), style.TextColor(white.Alpha(0.92)))
			if len(cm.BeReplied) > 0 {
				r := cm.BeReplied[0]
				ui.Box().Style(style.Padding(8, 12), style.Radius(10), style.Background(white.Alpha(0.07))).Children(func() {
					ui.RichText(func() {
						ui.Text("@"+r.User.Nickname+"：").Style(style.TextColor(white.Alpha(0.75)), style.FontWeight(600))
						ui.Text(r.Content).Style(style.TextColor(white.Alpha(0.6)))
					}).Style(style.FontSize(13), style.LineHeight(1.5), style.MaxLines(3))
				})
			}
			meta := commentTime(time.UnixMilli(cm.Time), now)
			if loc := cm.IPLocation.Location; loc != "" {
				meta += " · " + loc
			}
			ui.Text(meta).Style(style.FontSize(11.5), style.TextColor(white.Alpha(0.38)))
		})
	})
}

// avatar shows a listener's picture, round, over empty while it loads.

func commentTime(t, now time.Time) string {
	d := now.Sub(t)
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d分钟前", int(d/time.Minute))
	case y1 == y2 && m1 == m2 && d1 == d2:
		return t.Format("15:04")
	case now.AddDate(0, 0, -1).Format("20060102") == t.Format("20060102"):
		return "昨天 " + t.Format("15:04")
	case y1 == y2:
		return fmt.Sprintf("%d月%d日", m1, d1)
	default:
		return fmt.Sprintf("%d年%d月%d日", y1, m1, d1)
	}
}

// commentSkeleton is n of commentRow's comments.
func commentSkeleton(s shimmer, n int) {
	for i := range n {
		ui.Row().Key(i).Style(style.Padding(12), style.Gap(12), style.Align(style.Start)).Children(func() {
			s.bone(17).Style(style.Width(34), style.Height(34))
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				s.text(13, 1.3).Style(style.Width(60 + boneWidth(i)))
				ui.Column().Children(func() {
					s.text(15, 1.55).Style(style.Width(style.Percent(94)))
					if i%3 != 2 {
						s.text(15, 1.55).Style(style.Width(style.Percent(boneWidth(i + 2))))
					}
				})
				s.text(11.5, 1.3).Style(style.Width(96))
			})
		})
	}
}
