package qqmusic

import (
	"math"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/pluginapi/artwork"
	"github.com/waygu-music-plugin/sdk/pluginapi/lyrics"
)

// The wall lays the queue out as a wall of its covers, under the song
// playing: dragged, it moves every way and, thrown, glides on; swiped
// across the trackpad, it follows the fingers; a click on a cover plays
// it. Where the wall meets the song above, its covers fade into a frost
// as they go under it.

// The wall's covers, the gaps between them, and how far one is from the
// next.
const (
	wallTile  = 112
	wallGap   = 14
	wallPitch = wallTile + wallGap
)

// wallGlide is how the wall glides on once thrown, and to the song
// playing.
var wallGlide = ui.Animation{Spring: ui.SpringOptions{Duration: 800 * time.Millisecond}}

// wallState is the wall as the pointer and the trackpad move it.
type wallState struct {
	off ui.Point
	// The song the wall last brought into view, 0 until it shows.
	track int64
}

// wallLayout is how the wall lays out its covers in an area: as many
// columns as rows, and the offsets it rests at, within bounds.
type wallLayout struct {
	cols, rows int
	bounds     ui.Rect
}

// layWall lays n covers out in an area w×h, keeping the first row top
// down from the area's top, out of the frost, and the last foot up from
// its foot, above the controls. A long queue makes a wall wider than tall,
// and wider than the area, which the pointer then moves along both axes;
// a short one is centered, as wide as it needs.
func layWall(n int, w, h, top, foot float32) wallLayout {
	const pad = 48
	fit := max(1, int((w-2*pad+wallGap)/wallPitch))
	cols := max(min(n, fit), int(math.Ceil(math.Sqrt(float64(n)*2.5))))
	cols = max(1, min(cols, n))
	rows := (n + cols - 1) / cols
	cw, ch := float32(cols)*wallPitch-wallGap, float32(rows)*wallPitch-wallGap
	b := ui.Rect{X: w - pad - cw, W: cw + 2*pad - w, Y: h - foot - ch, H: ch + top + foot - h}
	if b.W < 0 {
		b.X, b.W = (w-cw)/2, 0
	}
	if b.H < 0 {
		b.Y, b.H = top, 0
	}
	return wallLayout{cols, rows, b}
}

// clamp returns p held within the offsets the wall rests at.
func (l wallLayout) clamp(p ui.Point) ui.Point {
	b := l.bounds
	return ui.Point{X: max(b.X, min(p.X, b.X+b.W)), Y: max(b.Y, min(p.Y, b.Y+b.H))}
}

// cell returns where the cover of the i-th song is on the wall.
func (l wallLayout) cell(i int) ui.Point {
	return ui.Point{X: float32(i%l.cols) * wallPitch, Y: float32(i/l.cols) * wallPitch}
}

// centre returns the offset that brings the i-th song's cover to the
// middle of the area w×h between top and foot, as near as the wall goes.
func (l wallLayout) centre(i int, w, h, top, foot float32) ui.Point {
	at := l.cell(i)
	return l.clamp(ui.Point{X: w/2 - at.X - wallTile/2, Y: (top+h-foot)/2 - at.Y - wallTile/2})
}

// shows reports whether the i-th song's cover is wholly in the area w×h
// between top and foot, with the wall at off.
func (l wallLayout) shows(i int, off ui.Point, w, h, top, foot float32) bool {
	at := l.cell(i)
	x, y := off.X+at.X, off.Y+at.Y
	return x >= 0 && x+wallTile <= w && y >= top && y+wallTile <= h-foot
}

// wallPane fills Now Playing with the wall, the song playing over it and
// the controls along its foot.
func (view *Home) wallPane(art func() pluginapi.DecodedArtwork, accent func() s.Color, w, h func() float32) {
	pl := view.host.Playback()
	// The song starts under the tabs, which are over its left.
	top := topBar() + npTabsHeight
	songH := func() float32 { return min(max(h()*.36, 200), 320) }
	// The wall goes on under the foot of the song, into the frost; at
	// rest, its first row is clear of the frost and its last of the
	// controls' blur, which only covers going by pass under.
	const frost, foot = 72, 112
	wallY := func() float32 { return top + songH() - frost/2 }
	view.wall(wallY, w, func() float32 { return max(0, h()-wallY()) }, frost, foot, frost)
	// Up into the frost, covers blur more and more and fade into the
	// backdrop, painted again over them, opaque by the frost's top: there
	// it shows what shows above it, so that no edge does.
	ui.Box().Key("wall-frost").Style(s.Position(s.Absolute), s.Top(wallY), s.Left(0), s.Right(0), s.Height(frost)).PassThrough(true).
		Material(glass.Blur{Radius: 16, Mask: &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 180}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			view.backdropOver(p, ui.Rect{W: w(), H: h()}, r, func(t float32) float32 {
				return 1 - smoothstep(0.1, 0.85, t)
			})
		})
	// Down under the controls, they blur and fade most of the way, for
	// the controls to read over them.
	ui.Box().Key("wall-foot").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(foot)).PassThrough(true).
		Material(glass.Blur{Radius: 14, Mask: &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 0}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			view.backdropOver(p, ui.Rect{W: w(), H: h()}, r, func(t float32) float32 { return 0.7 * smoothstep(0, 0.9, t) })
		})
	ui.DynamicOn(pl.Current, func(tr *pluginapi.Track) {
		if tr != nil {
			view.wallSong(tr, art, top, songH)
		}
	})
	view.wallBar(accent)
}

// wallSong is the song playing, over the wall: its cover, which breathes
// as Now Playing's does, its name, and the line of its lyrics sung, with
// the next.
func (view *Home) wallSong(tr *pluginapi.Track, art func() pluginapi.DecodedArtwork, top float32, h func() float32) {
	pl := view.host.Playback()
	ui.Row().Key("wall-song").Style(s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(0), s.Height(h), s.Padding(0, 72), s.Gap(36), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
		// Not Now Playing's cover, which the pointer tilts and flings: here
		// the wall is what the pointer moves.
		size := func() float32 { return h() - 48 }
		scale := ui.AnimateTo(func() float32 {
			if pl.Playing() {
				return 1
			}
			return .92
		}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: .25}})
		bmp := func() *ui.Bitmap { return bitmap(art()) }
		fade := artwork.CoverFade(bmp)
		ui.Box().Key(tr.ID).Style(s.Width(size), s.Height(size), s.Radius(16), s.Scale(scale.Get),
			s.Shadow(s.BoxShadow{Y: 24, Blur: 50, Spread: -12, Color: s.RGBA(0, 0, 0, .55)}),
			s.Background(func() s.Color {
				if fade.Get() < 1 {
					return white.Alpha(.08)
				}
				return s.Transparent
			}),
		).Children(func() { artwork.CoverImage(bmp, 16, fade) })
		ui.Column().Style(s.Width(440), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			if r := pl.Radio(); r != "" {
				view.radioChip(r)
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(tr.Name).Style(s.FontSize(26), s.FontWeight(800), s.LetterSpacing(-0.4), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
				view.likeButton(tr, 20, white.Alpha(0.7))
				view.songMenu(tr, 20, white.Alpha(0.7)).Style(s.Margin(0, -8, 0, 0))
			})
			view.artistLinks(tr, white.Alpha(0.6), white, true).Style(s.FontSize(14), s.SingleLine(true))
			position := playbackPosition(pl)
			ui.Show(func() bool { lines, _ := pl.Lyrics(); return len(lines) > 0 }, func() {
				lines := func(next bool) string {
					l, _ := pl.Lyrics()
					at := lyrics.Index(l, position.Get())
					if next {
						at++
					}
					if at >= 0 && at < len(l) {
						return l[at].Text
					}
					return ""
				}
				ui.Text(func() string { return lines(false) }).Style(s.FontSize(17), s.FontWeight(700), s.TextColor(white.Alpha(.85)), s.MaxLines(2), s.Margin(14, 0, 0, 0))
				ui.Show(func() bool { return lines(true) != "" }, func() {
					ui.Text(func() string { return lines(true) }).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(white.Alpha(.38)), s.SingleLine(true))
				})
			})
		})
	})
}

// wall mounts only rows and tiles near its viewport. The plane moves in
// the compositor between row or column boundary crossings.
func (view *Home) wall(y, width, height func() float32, top, foot, frost float32) {
	c := ui.Current()
	pl, ws := view.host.Playback(), &view.wallState
	layout := ui.NewMemo(func() wallLayout { return layWall(len(pl.Queue()), width(), height(), top, foot) })
	current := ui.NewMemo(func() int {
		order, at := pl.PlayOrder()
		if at >= 0 && at < len(order) {
			return order[at]
		}
		return -1
	})
	l := layout.Get()
	p := ws.off
	if i := current.Get(); i >= 0 && (ws.track == 0 || !l.shows(i, p, width(), height(), top, foot)) {
		p = l.centre(i, width(), height(), top, foot)
	}
	if tr := pl.Current(); tr != nil {
		ws.track = tr.ID
	}
	bounds := l.bounds
	offset, shown := ui.NewSignal(p), ui.NewSignal(p)
	// A wheel event already carries a scroll delta. Apply it directly,
	// leaving the draggable's spring for pointer flings.
	wheel := ui.NewSignal(ui.Point{})
	position := func() ui.Point {
		at, delta := shown.Get(), wheel.Get()
		return ui.Point{X: at.X + delta.X, Y: at.Y + delta.Y}
	}
	rebase := func(l wallLayout, delta ui.Point) {
		bounds = l.bounds
		bounds.X -= delta.X
		bounds.Y -= delta.Y
		wheel.Set(delta)
	}
	dragging, pressed, over := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	pointer := ui.NewSignal(ui.Point{})
	ui.OnCleanup(func() {
		at, delta := offset.Peek(), wheel.Peek()
		at = boundsClamp(bounds, at)
		ws.off = ui.Point{X: at.X + delta.X, Y: at.Y + delta.Y}
	})
	ui.Watch(layout.Get, func(l, _ wallLayout) {
		at, delta := offset.Peek(), wheel.Peek()
		if height() > 0 {
			p := l.clamp(ui.Point{X: at.X + delta.X, Y: at.Y + delta.Y})
			delta = ui.Point{X: p.X - at.X, Y: p.Y - at.Y}
		}
		rebase(l, delta)
	})

	// Follow a new song if it is outside the viewport, while preserving rows
	// already mounted at the current position.
	ui.Watch(current.Get, func(i, _ int) {
		if i < 0 || height() <= 0 {
			return
		}
		l, at, p := layout.Get(), shown.Peek(), position()
		if !l.shows(i, p, width(), height(), top, foot) {
			p = l.centre(i, width(), height(), top, foot)
			rebase(l, ui.Point{X: p.X - at.X, Y: p.Y - at.Y})
		}
	})

	swaying := func() bool { return pl.Playing() && !c.Preferences().ReduceMotion }
	turn := ui.NewSignal(float32(0))
	var cancelTurn func()
	var sway func()
	sway = func() {
		if cancelTurn != nil {
			cancelTurn()
			cancelTurn = nil
		}
		if swaying() {
			x, wait := rowSwayTarget(0, c.Now())
			turn.Set(x)
			cancelTurn = c.After(wait, sway)
		} else {
			turn.Set(0)
		}
	}
	ui.Watch(swaying, func(_, _ bool) { sway() })
	ui.OnCleanup(func() {
		if cancelTurn != nil {
			cancelTurn()
		}
	})
	sway()
	swayX := ui.AnimateTo(turn.Get, ui.Animation{Duration: wallSwayHalf, Ease: ui.EaseInOut})

	hit := func(p ui.Point) int {
		if p.Y < 0 || p.Y+position().Y <= frost/2 || p.Y+position().Y >= height()-foot {
			return -1
		}
		row := int(p.Y / wallPitch)
		if p.Y-float32(row)*wallPitch >= wallTile {
			return -1
		}
		x := p.X - wallRowOffset(row, swayX.Get())
		if x < 0 {
			return -1
		}
		col := int(x / wallPitch)
		l := layout.Get()
		index := row*l.cols + col
		if row >= l.rows || col >= l.cols || index >= len(pl.Queue()) || x-float32(col)*wallPitch >= wallTile {
			return -1
		}
		return index
	}
	var area ui.Element
	local := func(p ui.Point) ui.Point {
		r := area.Bounds()
		o := position()
		return ui.Point{X: p.X - r.X - o.X, Y: p.Y - r.Y - o.Y}
	}
	hover := ui.NewMemo(func() int {
		if !over.Get() || dragging.Get() {
			return -1
		}
		return hit(local(pointer.Get()))
	})
	area = ui.Box().Key("wall").Style(s.Position(s.Absolute), s.Top(y), s.Left(0), s.Right(0), s.Bottom(0), s.Overflow(s.Clip))
	area.OnScroll(func(ev ui.ScrollEvent) bool {
		if dragging.Peek() {
			return true
		}
		l, at, p := layout.Get(), shown.Peek(), position()
		p = l.clamp(ui.Point{X: p.X - ev.DX, Y: p.Y - ev.DY})
		rebase(l, ui.Point{X: p.X - at.X, Y: p.Y - at.Y})
		return true
	})
	area.Children(func() {
		plane := ui.Box().Key("wall-plane").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(func() float32 {
			return float32(layout.Get().cols) * wallPitch
		}), s.Height(func() float32 { return float32(layout.Get().rows) * wallPitch }),
			s.X(func() float32 { return wheel.Get().X }),
			s.Y(func() float32 { return wheel.Get().Y }),
			s.Cursor(func() s.CursorShape {
				if hover.Get() >= 0 {
					return s.CursorPointer
				}
				return s.CursorGrab
			}),
		)
		plane.Draggable(offset, ui.DraggableOptions{
			Bounds: &bounds, Snap: func(p ui.Point) ui.Point { return boundsClamp(bounds, p) },
			Animation: wallGlide, Dragging: dragging, Shown: shown,
		})
		area.OnHover(over.Set).OnPointerMove(func(x, y float32) {
			r := area.Bounds()
			pointer.Set(ui.Point{X: r.X + x, Y: r.Y + y})
		})
		clicked := -1
		plane.OnPointer(func(ev ui.PointerEvent) {
			if ev.Button != 0 {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				pointer.Set(ev.Window)
				clicked = hit(local(ev.Window))
				pressed.Set(true)
			case ui.PointerRelease:
				pointer.Set(ev.Window)
				if clicked != hit(local(ev.Window)) {
					clicked = -1
				}
				pressed.Set(false)
			case ui.PointerCancel:
				clicked = -1
				pressed.Set(false)
			}
		})
		plane.OnClick(func() {
			i := clicked
			clicked = -1
			queue := pl.Queue()
			if i >= 0 && i < len(queue) && i != current.Get() && queue[i].Playable() {
				pl.Jump(i)
			}
		})
		plane.Children(func() {
			rowRange := wallVisibleRange(func() (float32, float32, int) {
				at := position().Y
				return frost*.1 - at - wallTile, height() - at, layout.Get().rows
			}, 1)
			columnRange := wallVisibleRange(func() (float32, float32, int) {
				at := position().X
				return -at - wallSway, width() - at + wallSway, layout.Get().cols
			}, 0)
			ui.For(func() []int { return wallIndices(rowRange.Get()) }, func(row int) int { return row }, func(row int) {
				ui.Box().Key(wallRow(row)).Style(s.Position(s.Absolute), s.Top(float32(row)*wallPitch), s.Left(0),
					s.Width(func() float32 { return float32(layout.Get().cols) * wallPitch }), s.Height(wallTile),
					s.X(func() float32 { return wallRowOffset(row, swayX.Get()) }),
				).Children(func() {
					ui.For(func() []int { return wallIndices(columnRange.Get()) }, func(col int) int { return col }, func(col int) {
						index := func() int { return row*layout.Get().cols + col }
						type tileKey struct {
							index              int
							source, ref, cover string
							id                 int64
						}
						ui.DynamicOn(func() tileKey {
							i, queue := index(), pl.Queue()
							if i >= len(queue) {
								return tileKey{index: -1}
							}
							tr := queue[i]
							return tileKey{index: i, source: tr.Source, ref: tr.Ref, cover: tr.Album.PicURL, id: tr.ID}
						}, func(k tileKey) {
							if k.index < 0 {
								return
							}
							tr := pl.Queue()[k.index]
							view.wallTile(&tr, k.index, float32(col)*wallPitch,
								func() bool { return current.Get() == k.index },
								func() bool { return hover.Get() == k.index }, pressed.Get)
						})
					})
				})
			})
		})
	})
}

func boundsClamp(bounds ui.Rect, p ui.Point) ui.Point { return (wallLayout{bounds: bounds}).clamp(p) }

func wallRowOffset(row int, x float32) float32 {
	if row%2 != 0 {
		return -x
	}
	return x
}

// wallVisibleRange retains the previous edge tiles across small reversals
// of the pointer. A tile still has to enter the viewport to mount.
func wallVisibleRange(edges func() (float32, float32, int), firstBias int) *ui.Memo[[2]int] {
	const keep = 20
	previous := [2]int{0, -1}
	index := func(x float32) int { return int(math.Floor(float64(x / wallPitch))) }
	return ui.NewMemo(func() [2]int {
		leading, trailing, count := edges()
		first, last := index(leading)+firstBias, index(trailing)
		if previous[0] <= previous[1] {
			first = min(first, max(previous[0], index(leading-keep)+firstBias))
			last = max(last, min(previous[1], index(trailing+keep)))
		}
		previous = [2]int{max(0, first), min(count-1, last)}
		return previous
	})
}

func wallIndices(r [2]int) []int {
	out := make([]int, max(0, r[1]-r[0]+1))
	for i := range out {
		out[i] = r[0] + i
	}
	return out
}

// wallRow keys a row of the wall.
type wallRow int

// How far the rows sway across, either way, and how long one takes to
// sway from one side to the other.
const (
	wallSway     = 36
	wallSwayHalf = 7 * time.Second
)

// rowSwayTarget returns the side row r sways to at now, rows next to each
// other going opposite ways, and when it turns for the other.
func rowSwayTarget(r int, now time.Time) (float32, time.Duration) {
	half := int64(wallSwayHalf)
	k := now.UnixNano() / half
	to := float32(wallSway)
	if (k+int64(r))%2 != 0 {
		to = -to
	}
	return to, time.Duration(half - now.UnixNano()%half)
}

// wallTile is the cover of the i-th song of the queue, tr, x along its
// row, scaled to lift: the song playing stands out,
// ringed, and the one under the pointer says what it is.
func (view *Home) wallTile(tr *pluginapi.Track, i int, x float32, playing, hovered, pressed func() bool) {
	tile := ui.Box().Key(i).Style(s.Position(s.Absolute), s.Left(x), s.Top(0), s.Width(wallTile), s.Height(wallTile), s.Radius(12)).
		Label(tr.Name).ContextMenu(view.songItems(tr, 0))
	lift := ui.AnimateTo(func() float32 {
		switch {
		case playing():
			return 1.08
		case hovered() && pressed():
			return .96
		case hovered():
			return 1.04
		default:
			return 1
		}
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: .2}})
	tile.Style(s.Scale(lift.Get))
	if !tr.Playable() {
		tile.Style(ui.LiveOpacity(0.4))
	}
	tile.Style(s.Dynamic(func() s.Attr {
		if playing() {
			return s.Shadow(s.BoxShadow{Y: 14, Blur: 30, Spread: -8, Color: s.RGBA(0, 0, 0, .6)})
		}
		return s.Attr{}
	}))
	tile.Children(func() {
		view.cover(tr.Album.PicURL, 240, wallTile, 12)
		ui.Show(hovered, func() {
			// Its name and artists over a shade along its foot, on the
			// cover, so that they move with it.
			ui.Column().Key("caption").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(12), s.Padding(8), s.Gap(1), s.Justify(s.End), s.TextColor(white), ui.GradientFill(ui.LinearGradient{From: s.RGBA(0, 0, 0, 0.78), To: s.Transparent, Angle: 0})).PassThrough(true).
				Children(func() {
					ui.Text(tr.Name).Style(s.FontSize(12), s.FontWeight(700), s.SingleLine(true))
					if names := tr.ArtistNames(); names != "" {
						ui.Text(names).Style(s.FontSize(10.5), s.TextColor(white.Alpha(0.7)), s.SingleLine(true))
					}
				})
		})
		ui.Show(playing, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(12), s.BorderWidth(2), s.BorderColor(white.Alpha(0.9))).PassThrough(true)
		})
	})
}

// wallBar is the controls along the foot of the wall: where the song is,
// and the transport between how far it has gone and how far it has left.
func (view *Home) wallBar(accent func() s.Color) {
	pl := view.host.Playback()
	position := playbackPosition(pl)
	ui.Column().Key("wall-bar").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Padding(0, 48, 24, 48), s.Gap(10)).Children(func() {
		view.scrubberWithSmoke(&view.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, func() s.Color { return accent().Mix(white, 0.35) })
		ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				ui.Text(func() string { return clock(position.Get()) }).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
			view.transport(white, white.Alpha(0.45), white, 22)
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Justify(s.End)).Children(func() {
				ui.Text(func() string { return "-" + clock(pl.Duration()-position.Get()) }).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
		})
	})
}

func addPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X + q.X, Y: p.Y + q.Y} }

func subPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X - q.X, Y: p.Y - q.Y} }

// smoothstep goes from 0 at a to 1 at b, easing in and out.
func smoothstep(a, b, t float32) float32 {
	t = clamp01((t - a) / (b - a))
	return t * t * (3 - 2*t)
}
