package qqmusic

import (
	"math"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/pluginapi/artwork"
)

// The cover of Now Playing is a thing to touch. It tilts toward the
// pointer in depth, a glare following the pointer over it as light over a
// card held up. Dragged or swiped across, it swings as it goes, and flung
// far enough it flies off: to the left for the next song, to the right
// for the one before, and the new cover comes in from the other side. A
// fling too weak springs back. Another song played by the buttons, the
// keys or the queue slides in the same way, the cover before sliding off.
// Asked for less motion, it neither tilts nor swings, and a song coming
// fades in over the one going.

// coverState keeps the earlier song's place in the play order until
// the next cover mounts.
type coverState struct {
	track int64
	at    int
	entry float32
	exitX float32
}

// glareSource paints the glare as the shadow of a point, grown by Core
// and blurred by Sigma, would be: the blur of a square Core from Center
// each way. It rounds the cover's corners itself, where a clip would be
// rasterized anew each frame the cover tilts in depth.
const glareSource = `package main

var Center vec2
var Core float
var Sigma float
var Alpha float

// erf approximates the error function, within 0.0002.
func erf(x float) float {
	x2 := x * x
	return sign(x) * sqrt(1.0-exp(-x2*(1.2732395+0.147*x2)/(1.0+0.147*x2)))
}

// spread is how much of a line of length 2*Core around 0, blurred, is at d.
func spread(d float) float {
	k := 0.70710678 / Sigma
	return 0.5 * (erf((d+Core)*k) - erf((d-Core)*k))
}

func Fragment(dst vec4, pos vec2) vec4 {
	d := pos - Center
	a := Alpha * spread(d.x) * spread(d.y)
	return vec4(a, a, a, a)
}
`

var glareShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(glareSource) })

// coverSwing is how the cover goes to rest, or off.
var coverSwing = ui.Animation{Spring: ui.SpringOptions{Duration: 480 * time.Millisecond, Bounce: 0.18}}

// coverSlide is how a cover slides in, or off, as the song changes.
var coverSlide = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.12}}

// swipeRest is how long a swipe is still before it is let go, for a
// trackpad that sends no momentum after it.
const swipeRest = 140 * time.Millisecond

// nowPlayingCover keeps the same parent while tracks change so the departing
// cover can animate beside the new one.
func (h *Home) nowPlayingCover(art func() pluginapi.DecodedArtwork, size func() float32) {
	cs, pl := &h.npCoverState, h.host.Playback()
	slot := ui.Box().Key("now-playing-cover-slot").Style(s.Width(size), s.Height(size), s.AlignSelf(s.Start)).
		ChildExit(s.Dynamic(func() s.Attr {
			return s.Of(s.X(cs.exitX), s.Scale(.92), s.Opacity(0))
		}))
	slot.Children(func() {
		ui.DynamicOn(func() int64 {
			if tr := pl.Current(); tr != nil {
				return tr.ID
			}
			return 0
		}, func(id int64) {
			cs.exitX = 0
			if id != 0 {
				h.npCover(id, art, size)
			}
		})
	})
	ui.OnCleanup(func() { *cs = coverState{} })
}

// npCover shows one cover and owns its pointer and swipe state.
func (h *Home) npCover(id int64, art func() pluginapi.DecodedArtwork, size func() float32) {
	c := ui.Current()
	cs, pl := &h.npCoverState, h.host.Playback()
	far := func() float32 { return size() * 1.5 }
	wrap := ui.Box().Key(id).Style(s.Width(size), s.Height(size), s.AlignSelf(s.Start),
		ui.Animate(&ui.Transition{Animation: coverSlide, Opacity: true, Pose: true}), s.Exit(s.Opacity(0))).
		Label("专辑封面")
	order, at := pl.PlayOrder()
	if cs.track != 0 && cs.track != id {
		from := float32(stepDir(cs.at, at, len(order))) * size() * .5
		if cs.entry != 0 {
			from = cs.entry * far()
		} else {
			// Dynamic builds the arriving cover before it starts the old
			// cover's Exit. Save the direction before updating track and at.
			cs.exitX = -from
		}
		wrap.Style(s.Enter(s.X(from), s.Scale(.92), s.Opacity(0)))
	}
	cs.track, cs.at, cs.entry = id, at, 0

	// Keep the outgoing bitmap distinct from the next song's artwork.
	currentArt := ui.NewSignal(ui.Untrack(art))
	ui.Watch(art, func(cover, _ pluginapi.DecodedArtwork) {
		if tr := pl.Current(); tr != nil && tr.ID == id {
			currentArt.Set(cover)
		}
	})

	// Draggable publishes the actual shown position as it animates, so
	// the fade and tilt don't need to read or redraw the surrounding page.
	offset, shown := ui.NewSignal(ui.Point{}), ui.NewSignal(ui.Point{})
	dragging, over := ui.NewSignal(false), ui.NewSignal(false)
	pointer := ui.NewSignal(ui.Point{})
	flung := 0
	fling := func(dir int) ui.Point {
		flung = dir
		return ui.Point{X: -float32(dir) * far()}
	}
	finish := func() {
		dir := flung
		if dir == 0 {
			return
		}
		flung, cs.entry = 0, float32(dir)
		if dir > 0 {
			pl.Next()
		} else {
			pl.Prev()
		}
	}
	wrap.Draggable(offset, ui.DraggableOptions{
		Axis: s.Horizontal, Animation: coverSwing, Dragging: dragging, Shown: shown,
		Snap: func(p ui.Point) ui.Point {
			switch {
			case p.X < -size()*0.4:
				return fling(1)
			case p.X > size()*0.4:
				return fling(-1)
			}
			flung = 0
			return ui.Point{}
		},
		OnSettle: func(p ui.Point) {
			if math.Abs(float64(p.X)) >= float64(far())*0.97 {
				finish()
			}
		},
	})

	var swipe float32
	var stopSwipe func()
	decided := false
	letGo := func() {
		if stopSwipe != nil {
			stopSwipe()
			stopSwipe = nil
		}
		switch {
		case swipe < -size()*0.3:
			offset.Set(fling(1))
		case swipe > size()*0.3:
			offset.Set(fling(-1))
		default:
			offset.Set(ui.Point{})
		}
		swipe, decided = 0, true
	}
	ui.OnCleanup(func() {
		if stopSwipe != nil {
			stopSwipe()
		}
	})
	wrap.OnScroll(func(ev ui.ScrollEvent) bool {
		if !ev.Precise || flung != 0 {
			return false
		}
		if ev.Momentum {
			if swipe != 0 {
				letGo()
			}
			return decided
		}
		if swipe == 0 && math.Abs(float64(ev.DX)) <= math.Abs(float64(ev.DY)) {
			return false
		}
		decided = false
		swipe -= ev.DX
		offset.Set(ui.Point{X: rubber(swipe, size())})
		if stopSwipe != nil {
			stopSwipe()
		}
		stopSwipe = c.After(swipeRest, letGo)
		return true
	})
	wrap.OnHover(func(in bool) { over.Set(in) }).
		OnPointerMove(func(x, y float32) { pointer.Set(ui.Point{X: x, Y: y}) })

	tilt := ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.2}}
	rx := ui.AnimateTo(func() float32 {
		if c.Preferences().ReduceMotion || !over.Get() || dragging.Get() {
			return 0
		}
		return -clamp1(pointer.Get().Y/size()*2-1) * 7
	}, tilt)
	ry := ui.AnimateTo(func() float32 {
		if c.Preferences().ReduceMotion {
			return 0
		}
		swing := clamp1(shown.Get().X/size()) * 16
		if over.Get() && !dragging.Get() {
			swing += clamp1(pointer.Get().X/size()*2-1) * 7
		}
		return swing
	}, tilt)
	gx := ui.AnimateTo(func() float32 { return pointer.Get().X }, tilt)
	gy := ui.AnimateTo(func() float32 { return pointer.Get().Y }, tilt)
	shine := ui.AnimateTo(func() float32 {
		if over.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 300 * time.Millisecond})
	wrap.Style(s.Cursor(s.CursorGrab))

	wrap.Children(func() {
		scale := ui.AnimateTo(func() float32 {
			v := float32(1)
			if !pl.Playing() {
				v = 0.88
			}
			if over.Get() {
				v *= 1.02
			}
			return v
		}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}})
		bmp := func() *ui.Bitmap { return bitmap(currentArt.Get()) }
		fade := artwork.CoverFade(bmp)
		box := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(16),
			s.Shadow(s.BoxShadow{Y: 30, Blur: 60, Spread: -12, Color: s.RGBA(0, 0, 0, 0.55)}),
			s.Opacity(func() float32 {
				return 1 - 0.85*min(float32(math.Abs(float64(shown.Get().X)))/far(), 1)
			}), s.Scale(scale.Get), s.RotateX(rx.Get), s.RotateY(ry.Get), s.Perspective(func() float32 {
				if math.Abs(float64(rx.Get()))+math.Abs(float64(ry.Get())) > 0.05 {
					return 900
				}
				return 0
			}), s.Background(func() s.Color {
				if fade.Get() < 1 {
					return white.Alpha(0.08)
				}
				return s.Transparent
			}))
		box.Children(func() {
			artwork.CoverImage(bmp, 16, fade)
			ui.Show(func() bool { return shine.Get() > 0.01 }, func() {
				type glare struct{ x, y, light float32 }
				get := func() glare { return glare{gx.Get(), gy.Get(), shine.Get()} }
				g := ui.Untrack(get)
				el := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).PassThrough(true).
					Draw(func(p *ui.Painter, r ui.Rect) {
						glareShader().Draw(p, r, shader.Options{Radius: 16, Uniforms: map[string]any{
							"Center": [2]float32{g.x, g.y}, "Core": r.W * 0.16, "Sigma": r.W * 0.225, "Alpha": 0.26 * g.light,
						}})
					})
				ui.Watch(get, func(v, _ glare) { g = v; el.Repaint() })
			})
		})
	})
}

// stepDir tells which way the play order went from from to to, of n
// songs: 1 on, -1 back, around its end as Next and Prev go.
func stepDir(from, to, n int) int {
	switch {
	case n > 2 && from == n-1 && to == 0:
		return 1
	case n > 2 && from == 0 && to == n-1:
		return -1
	case to < from:
		return -1
	}
	return 1
}

// rubber holds a swipe's travel back past where it would fling, as a
// drag past an edge.
func rubber(d, size float32) float32 {
	return ui.Rubberband(d, -size*0.5, size*0.5, size)
}

func clamp1(v float32) float32 { return max(-1, min(v, 1)) }
