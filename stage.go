package qqmusic

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/pluginapi/lyrics"
)

// The stage shows lyrics as Folia's classic visualizer does: one line at a
// time, its words scattered a little, each springing in as it is sung,
// lighting up with a glow, then settling and drifting. Everything follows
// from where playback is, so seeking shows the same frame playing would.

// wordShape is where a word sits and leans, the same for a line each time;
// last says it ends its line.
type wordShape struct {
	x, y, rotate, scale, drift float32
	margin                     float32
	last                       bool
}

// lineRandom is a small random number generator seeded by a line and a word,
// so a line is laid out the same way every time it shows.
func lineRandom(seed, offset float64) float32 {
	x := math.Sin(seed+offset) * 10000
	return float32(x - math.Floor(x))
}

// springStep is how far a critically-ish damped spring (stiffness 200,
// damping 20, Folia's) has gone towards its target t seconds after it set
// off: it overshoots a little and settles in about half a second.
func springStep(t float32) float32 {
	if t <= 0 {
		return 0
	}
	e := float32(math.Exp(-10 * float64(t)))
	return 1 - e*(float32(math.Cos(10*float64(t)))+float32(math.Sin(10*float64(t))))
}

func clamp01(v float32) float32 { return min(1, max(0, v)) }

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

func easeOutCubic(t float32) float32 {
	t = clamp01(t)
	return 1 - (1-t)*(1-t)*(1-t)
}

// stageShapes lays out the words of a line at font size f.
func stageShapes(l *lyrics.Line, f float32) []wordShape {
	seed := float64(l.At / time.Millisecond)
	shapes := make([]wordShape, len(l.Words))
	widths := make([]float32, len(l.Words))
	for i, w := range l.Words {
		widths[i] = ui.ShapeText(w.Text, style.Of(style.FontSize(f), style.FontWeight(800)), 0).Width
	}
	for i := range l.Words {
		ws := seed + float64(i)
		shapes[i] = wordShape{
			x:      (lineRandom(ws, 1) - 0.5) * 36,
			y:      (lineRandom(ws, 2) - 0.5) * 36,
			rotate: (lineRandom(ws, 3) - 0.5) * 10,
			scale:  1.1 + lineRandom(ws, 4)*0.2,
			drift:  (lineRandom(ws, 5) - 0.5) * 10,
		}
	}
	spaceWords(shapes, widths, f*0.08)
	if len(shapes) > 0 {
		shapes[len(shapes)-1].last = true
	}
	return shapes
}

// spaceWords leaves room after each word, so that a word swelling as it
// is sung does not run into the next: half of each one's growth, and how
// far it is moved towards the next, as Folia spaces them, and gap.
func spaceWords(shapes []wordShape, widths []float32, gap float32) {
	for i := range shapes {
		grow := widths[i] * (shapes[i].scale*1.4 - 1) / 2
		next, toward := float32(0), float32(0)
		if i+1 < len(shapes) {
			next = widths[i+1] * (shapes[i+1].scale*1.4 - 1) / 2
			toward = shapes[i].x - shapes[i+1].x
		}
		shapes[i].margin = max(2*gap, grow+next+toward+gap)
	}
}

// stage shows the lyrics of tr on the whole stage.
func (view *Home) stage(tr *pluginapi.Track, accent style.Color) {
	c := ui.Current()
	pl := view.host.Playback()
	box := ui.Box().Key("stage").Style(style.Grow(1))
	box.Children(func() {
		ui.Dynamic(func() {
			lines, loaded := pl.Lyrics()
			comment, dim := view.quietView(tr, lines, loaded)
			ui.DynamicOn(c.Size().Get, func(size ui.Size) {
				w := size.Width
				view.stageQuiet(comment, dim, min(64, max(36, w*.045)), w)
			})
			quietUnder(ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true), dim).Children(func() {
				if len(lines) == 0 {
					ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
						style.Align(style.Center), style.Justify(style.Center),
					).Children(func() {
						if loaded {
							ui.Text("纯音乐，请欣赏").Style(style.FontSize(28), style.FontWeight(800), style.TextColor(white.Alpha(.4)))
						} else {
							w := c.Size().Get().Width
							stageSkeleton(npShimmer(), min(64, max(36, w*.045)), w)
						}
					})
					return
				}
				position := view.stageClock(lines)
				current := ui.NewMemo(func() int { return lyrics.Index(lines, position.Get()) })
				isBreak := ui.NewMemo(func() bool {
					i := current.Get()
					return i < 0 || (i+1 < len(lines) && position.Get() > lines[i].End+time.Second && lines[i+1].At-lines[i].End > 4*time.Second)
				})
				ui.DynamicOn(func() string { return view.presentationState().Get().StageStyle }, func(st string) {
					ui.DynamicOn(c.Size().Get, func(size ui.Size) {
						w, h := size.Width, size.Height
						f := min(64, max(36, w*.045))
						activeLines := func() []int {
							i := current.Get()
							if i < 0 {
								return nil
							}
							if i > 0 && position.Get()-lines[i].At < 400*time.Millisecond {
								if isBreak.Get() {
									return []int{i - 1}
								}
								return []int{i - 1, i}
							}
							if isBreak.Get() {
								return nil
							}
							return []int{i}
						}
						ui.For(activeLines, func(i int) int { return i }, func(i int) {
							fade := func() float32 {
								if j := current.Get(); j > i {
									return 1 - easeOutCubic(float32((position.Get()-lines[j].At).Seconds())/.4)
								}
								return 1
							}
							view.stageLine(&lines[i], position.Get, f, w, h, fade, accent, st)
						})
						ui.DynamicOn(func() int {
							if isBreak.Get() {
								return current.Get()
							}
							return -2
						}, func(i int) {
							switch {
							case i == -1:
								view.interlude(position.Get, 0, lines[0].At)
							case i >= 0 && i+1 < len(lines):
								view.interlude(position.Get, lines[i].End, lines[i+1].At)
							}
						})
					})
				})
				ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(24), style.Align(style.Center), style.Gap(8)).PassThrough(true).Children(func() {
					translation := func() string {
						if i := current.Get(); i >= 0 {
							return lines[i].Translation
						}
						return ""
					}
					ui.Show(func() bool { return translation() != "" }, func() {
						ui.Text(translation).Key("translation").Style(style.FontSize(18), style.FontWeight(600), style.TextColor(white.Alpha(.72)), style.TextAlign(style.Center))
					})
					next := func() string {
						if i := current.Get() + 1; i < len(lines) {
							return lines[i].Text
						}
						return ""
					}
					ui.Show(func() bool { return next() != "" }, func() {
						ui.Text(next).Key("next").Style(style.FontSize(14), style.TextColor(white.Alpha(.32)), style.TextAlign(style.Center), style.SingleLine(true))
					})
				})
			})
		})
	})
}

func (view *Home) presentationState() *ui.Signal[pluginapi.Presentation] {
	if view.stagePreferences == nil {
		view.stagePreferences = ui.NewSignal(view.settings)
	}
	return view.stagePreferences
}

func (view *Home) stageClock(lines []lyrics.Line) *ui.Signal[time.Duration] {
	c := ui.Current()
	pl := view.host.Playback()
	position := ui.NewSignal(pl.Position())
	var stop func()
	var update func()
	update = func() {
		if stop != nil {
			stop()
			stop = nil
		}
		pos := pl.Position()
		position.Set(pos)
		if pl.Playing() {
			lead := 80 * time.Millisecond
			if view.presentationState().Get().StageStyle == "tilt" {
				lead = tiltLead
			}
			stop = c.After(stageFrameDelay(lines, lyrics.Index(lines, pos), pos, lead), update)
		}
	}
	ui.Watch(func() time.Duration {
		if pl.Playing() {
			return -1
		}
		return pl.Position()
	}, func(_, _ time.Duration) { update() })
	ui.OnCleanup(func() {
		if stop != nil {
			stop()
		}
	})
	update()
	return position
}

// stageFrameDelay asks for the next frame of the stage as soon as it
// changes: at once while a word springs in or its glow changes, a few
// times a second while words only drift, and else when the next word is
// due, lead before it. Most of a song is the slow kind.
func stageFrameDelay(lines []lyrics.Line, cur int, pos, lead time.Duration) time.Duration {
	if cur < 0 {
		if len(lines) > 0 {
			return max(time.Millisecond, min(100*time.Millisecond, lines[0].At-pos))
		}
		return 100 * time.Millisecond
	}
	next, drifting := time.Duration(-1), false
	for i := max(cur-1, 0); i <= min(cur+1, len(lines)-1); i++ {
		for _, w := range lines[i].Words {
			start, end := w.Start-lead, max(w.End, w.Start+150*time.Millisecond)
			switch {
			case pos >= start && pos < max(start+700*time.Millisecond, end+900*time.Millisecond):
				// Springing in, filling, or its glow fading.
				return time.Second / 60
			case pos >= end && pos < end+5*time.Second:
				drifting = true
			case pos < start && (next < 0 || start-pos < next):
				next = start - pos
			}
		}
	}
	wait := 100 * time.Millisecond // the drift, and the breathing of a break
	if !drifting && next > 0 {
		wait = min(next, 250*time.Millisecond)
	}
	return wait
}

// stageLine shows the words of l as they are at pos, the whole line at
// opacity fade.
func (view *Home) stageLine(l *lyrics.Line, pos func() time.Duration, f, w, h float32, fade func() float32, accent style.Color, mode string) {
	switch mode {
	case "partita":
		view.partitaLine(l, pos, f, h, fade, accent)
		return
	case "tilt":
		tiltLine(l, pos, w, fade, accent, func() bool { return view.presentationState().Get().StageSparks })
		return
	}
	seed := float64(l.At / time.Millisecond)
	shapes := stageShapes(l, f)
	// Where the line sits: to one side or the middle, a little up or down.
	justify := []style.Alignment{style.Start, style.Center, style.End}[int(seed)%3]
	lift := []float32{-0.14, 0, 0.12}[int(seed*2)%3] * h

	ui.Row().Key(l.At).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(0, w*0.1), style.Wrap(true), style.Justify(justify), style.AlignContent(style.Center), style.Align(style.Center), style.Opacity(fade), style.Y(lift)).
		PassThrough(true).Children(func() {
		for i, word := range l.Words {
			view.stageWord(word, shapes[i], pos, f, accent)
		}
	})
}

// stageWord shows a word as it is at pos: waiting to be sung, being sung,
// or sung.
func (view *Home) stageWord(word lyrics.Word, s wordShape, position func() time.Duration, f float32, accent style.Color) {
	type wordPaint struct {
		x, y, scale, rotate, opacity, blur, glow float32
		color                                    style.Color
	}
	paint := ui.NewMemo(func() wordPaint {
		const lookahead = 80 * time.Millisecond
		pos := position()
		start := word.Start - lookahead
		end := max(word.End, word.Start+150*time.Millisecond)
		since := float32((pos - start).Seconds())
		after := float32((pos - end).Seconds())
		singing := float32(max(0.08, (end - word.Start).Seconds()))

		// Waiting: small, off to the side, turned and unseen.
		x := s.x + float32(math.Sin(float64(s.y)))*100
		y := s.y + float32(math.Cos(float64(s.x)))*50
		scale, rotate, opacity, blur := float32(0.5), s.rotate+20, float32(0), float32(10)
		color := white.Alpha(0.5)
		glow := float32(0)
		if since > 0 {
			// Sung: springing to its place, larger, sharp, filling with light.
			e := springStep(since)
			x, y = lerp(x, s.x, e), lerp(y, s.y, e)
			scale, rotate = lerp(0.5, s.scale*1.4, e), lerp(s.rotate+20, s.rotate, e)
			opacity = clamp01(since / 0.1)
			blur = 10 * (1 - clamp01(since/0.2))
			color = white.Alpha(lerp(0.5, 1, clamp01(since/singing)))
			glow = clamp01(since / max(0.08, 0.3*singing))
		}
		if after > 0 {
			// Past: back to its size, a little dimmer, drifting as it rests.
			q := easeOutCubic(after / 0.5)
			scale = lerp(s.scale*1.4, s.scale, q)
			opacity = lerp(1, 0.82, q)
			rotate = s.rotate + s.drift*clamp01(after/5)
			color = white.Alpha(lerp(1, 0.5, easeOutCubic(after/0.8)))
			glow = 1 - clamp01(after/0.9)
		}

		return wordPaint{x, y, scale, rotate, opacity, blur, glow, color}
	})
	box := ui.Box().Style(style.MarginEnd(s.margin), style.Dynamic(func() style.Attr {
		v := paint.Get()
		return style.Of(style.X(v.x), style.Y(v.y), style.Rotate(v.rotate), style.Scale(v.scale), style.Opacity(v.opacity))
	}))
	box.Children(func() {
		font := style.Of(style.FontSize(f), style.FontWeight(800), style.NoWrap(true))
		ui.Text(word.Text).Key("body").Style(font, style.Blur(func() float32 { return paint.Get().blur }),
			style.TextColor(func() style.Color { return paint.Get().color }))
		ui.Show(func() bool { return paint.Get().glow > .01 }, func() {
			ui.Text(word.Text).Key("glow").Style(font, style.Position(style.Absolute), style.Top(0), style.Left(0),
				style.TextColor(func() style.Color { return accent.Alpha(.85 * paint.Get().glow) }), style.Blur(f*.2)).PassThrough(true)
		})
	})
	stageSparks(box, func() float32 {
		if !view.presentationState().Get().StageSparks {
			return -1
		}
		return float32((position() - word.Start).Seconds())
	}, float64(word.Start/time.Millisecond), s.last, accent)
}

// interlude shows three dots breathing through a break, filling as the
// next line nears.
func (view *Home) interlude(pos func() time.Duration, from, to time.Duration) {
	c := ui.Current()
	progress := func() float32 { return clamp01(float32((pos() - from).Seconds() / max(.1, (to-from).Seconds()))) }
	breath := func() float32 {
		pos()
		return 1 + .12*float32(math.Sin(float64(c.Now().UnixMilli())/420))
	}
	ui.Row().Key("interlude").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Align(style.Center), style.Justify(style.Center), style.Gap(18),
	).PassThrough(true).Children(func() {
		for i := range 3 {
			ui.Box().Key(i).Style(style.Width(16), style.Height(16), style.Radius(8), style.Scale(breath),
				style.Background(func() style.Color {
					return white.Alpha(.2 + .7*clamp01(progress()*3-float32(i)))
				}))
		}
	})
}
