package qqmusic

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/sdk/pluginapi"
)

// likeButton is a heart that likes tr: filled in red once liked. Liking
// pops it in on a spring while a ring swells around it and confetti flies
// out; unliking lets it give a little.
func (h *Home) likeButton(tr *pluginapi.Track, size float32, color s.Color) ui.Element {
	c := ui.Current()
	wrap := ui.Box().Style(s.Align(s.Center), s.Justify(s.Center))
	state := func() bool {
		h.favoritesRevision().Get()
		return h.isFavorite(tr)
	}
	liked := ui.NewSignal(state())
	ui.Watch(h.favoritesRevision().Get, func(_, _ uint64) { liked.Set(state()) })
	scale := ui.NewAnimated(1, ui.Animation{Spring: ui.SpringOptions{Duration: 550 * time.Millisecond, Bounce: .55}})
	burst := time.Time{}
	wrap.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !burst.IsZero() && drawBurst(p, r, size, p.Now().Sub(burst), h.pal.accent) {
			p.RepaintNext()
		}
	})
	wrap.Children(func() {
		ui.DynamicOn(liked.Get, func(liked bool) {
			icon, label, tint := iconHeart, "喜欢", color
			if liked {
				icon, label, tint = iconHeartFill, "取消喜欢", h.pal.like
			}
			iconButton(icon, size, tint, label).Style(s.Scale(scale.Get)).OnClick(func() {
				pressed := !liked
				if pressed {
					scale.Jump(.2)
					burst = c.Now()
					wrap.Repaint()
				} else {
					scale.Jump(.8)
				}
				scale.Set(1)
				h.setFavoriteTrack(*tr, pressed)
			})
		})
	})
	return wrap
}

func (h *Home) favoritesRevision() *ui.Signal[uint64] {
	if h.favoriteView == nil {
		h.favoriteView = ui.NewSignal(uint64(0))
	}
	return h.favoriteView
}

func (h *Home) favoriteChanged() {
	if h.favoriteView != nil {
		h.favoriteView.Update(func(v uint64) uint64 { return v + 1 })
	}
}

// burstColors are the confetti's colors, around the heart's red.
var burstColors = []s.Color{
	s.Hex("#ff4d6d"), s.Hex("#ff9f1c"), s.Hex("#ffd166"),
	s.Hex("#c77dff"), s.Hex("#4cc9f0"), s.Hex("#ff70a6"),
}

const burstTime = 750 * time.Millisecond

// drawBurst draws the burst of a heart of size in r, at elapsed since the
// like, and reports whether it goes on.
func drawBurst(p *ui.Painter, r ui.Rect, size float32, elapsed time.Duration, accent s.Color) bool {
	t := float32(elapsed) / float32(burstTime)
	if t >= 1 || t < 0 {
		return false
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	out := func(x float32) float32 { return 1 - (1-x)*(1-x)*(1-x) } // ease out

	// The ring swells from the heart and thins away, in the first half.
	if rt := t * 2; rt < 1 {
		radius := size * (0.35 + 0.65*out(rt))
		width := size * 0.22 * (1 - rt)
		ring := (&ui.Path{}).Circle(cx, cy, radius)
		p.StrokePath(ring, width, accent.Alpha(0.9*(1-rt)))
	}

	// Two rings of confetti fly out, slowing, shrinking and fading; the
	// inner one a little behind and turned, as if thrown at once.
	for ring := range 2 {
		lag := float32(ring) * 0.08
		pt := (t - 0.12 - lag) / (0.88 - lag)
		if pt <= 0 {
			continue
		}
		pt = min(pt, 1)
		const n = 7
		dist := size * (0.55 + (1.15-0.25*float32(ring))*out(pt))
		dot := size * (0.16 - 0.04*float32(ring)) * (1 - pt*pt)
		alpha := 1 - pt*pt
		for i := range n {
			angle := (float64(i)/n + float64(ring)*0.5/n - 0.25) * 2 * math.Pi
			x := cx + dist*float32(math.Cos(angle))
			y := cy + dist*float32(math.Sin(angle))
			color := burstColors[(i+ring*3)%len(burstColors)].Alpha(alpha)
			p.Fill(ui.Rect{X: x - dot, Y: y - dot, W: 2 * dot, H: 2 * dot}, color, dot)
		}
	}
	return true
}

func (h *Home) isFavorite(tr *pluginapi.Track) bool { return h.state.Liked(tr.ID) }

func (h *Home) setFavoriteTrack(tr pluginapi.Track, liked bool) { h.favorite(tr, liked) }
