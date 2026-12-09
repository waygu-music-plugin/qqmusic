package qqmusic

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/pluginapi/artwork"
)

// actionPill uses the same palette as the Songloft window and settings.
func actionPill(key string, icon *ui.SVG, label string, primary bool) ui.Element {
	c := ui.Current()
	p := paletteFor(c.Theme())
	if primary {

		return pillButton(icon, label, p.accent, p.onAccent).Key(key)
	}

	return pillButton(icon, label, p.hover.Over(p.bg), p.text).Key(key)
}

func bone(radius float32) ui.Element {
	return pageShimmer().bone(radius)
}

func textBone(size, lineHeight float32) ui.Element {
	return pageShimmer().text(size, lineHeight)
}

// pillButton is a rounded button with an icon and a label.
func pillButton(icon *ui.SVG, label string, bg, fg style.Color) ui.Element {
	b := ui.ButtonBase().Style(style.Height(36), style.Padding(0, 18, 0, 18), style.Gap(8),
		style.Radius(999), style.Align(style.Center), style.TextColor(fg), style.Background(bg),
		style.Hover(style.Background(bg.Mix(style.RGB(255, 255, 255), 0.12))),
		style.Pressed(style.Scale(0.96)), buttonTransition())
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Width(14), style.Height(14))
		}
		ui.Text(label).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
	})
	return b
}

func buttonTransition() style.Attr {
	return ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Colors: true})
}

// shimmer is how the blocks of a skeleton look.
type shimmer struct {
	base, sheen style.Color
	span        float32 // the width the band crosses: the window's
	still       bool    // the desktop asks for less motion: no band
}

const (
	shimmerPeriod = 1600 * time.Millisecond
	shimmerSweep  = 1100 * time.Millisecond // of the period, the band crossing; then it rests
	shimmerBand   = 260                     // DIPs
)

// pageShimmer is the shimmer of the pages, on their background.
func pageShimmer() shimmer {
	c := ui.Current()
	s := shimmer{base: style.RGBA(0, 0, 0, 0.06), sheen: style.RGBA(0, 0, 0, 0.022)}
	if c.Theme().Dark {
		s.base, s.sheen = style.RGBA(255, 255, 255, 0.07), style.RGBA(255, 255, 255, 0.13)
	}
	return s.in()
}

func (s shimmer) in() shimmer {
	c := ui.Current()

	s.span = c.Size().Get().Width
	s.still = c.Preferences().ReduceMotion
	return s
}

// paint fills r, its corners rounded by radius, as a block of the skeleton.
func (s shimmer) paint(p *ui.Painter, r ui.Rect, radius float32) {
	if s.still || r.W <= 0 {
		p.Fill(r, s.base, radius)
		return
	}
	at := time.Duration(p.Now().UnixNano() % int64(shimmerPeriod))
	if at >= shimmerSweep {
		p.Fill(r, s.base, radius)
		p.RepaintAfter(shimmerPeriod - at)
		return
	}
	p.AnimationFrameRate(60)
	t := float32(at) / float32(shimmerSweep)
	x := -shimmerBand/2 + t*(s.span+shimmerBand)
	if x+shimmerBand/2 < r.X || x-shimmerBand/2 > r.X+r.W {
		p.Fill(r, s.base, radius)
		return
	}
	// The band's place along the block, which it may lie partly beyond.
	along := func(x float32) float32 { return (x - r.X) / r.W }
	p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: s.base, At: along(x - shimmerBand/2)},
		{Color: s.sheen, At: along(x)},
		{Color: s.base, At: along(x + shimmerBand/2)},
	}}, radius)
}

// bone is a block of the skeleton, as big as it is laid out.
func (s shimmer) bone(radius float32) ui.Element {
	return ui.Box().Style(style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) { s.paint(p, r, radius) })
}

// text is a line of text at size, as tall as the line and as wide as it
// is laid out, its block the height of the letters.
func (s shimmer) text(size, lineHeight float32) ui.Element {
	return ui.Box().Style(style.NoShrink(true), style.Height(size*lineHeight)).Draw(func(p *ui.Painter, r ui.Rect) {
		h := size * 0.78
		s.paint(p, ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: r.W, H: h}, h*0.32)
	})
}

type palette struct {
	dark      bool
	bg        style.Color // the content's background
	sidebar   style.Color // under the sidebar where no material shows
	text      style.Color
	muted     style.Color
	faint     style.Color
	hairline  style.Color
	hover     style.Color
	press     style.Color
	accent    style.Color
	like      style.Color // hearts, which stay red on a platform with another accent
	onAccent  style.Color
	cardShade style.Color
}

func paletteFor(t *ui.Theme) palette {
	if t.Dark {
		return palette{
			dark:      true,
			bg:        style.Hex("#141416"),
			sidebar:   style.Hex("#1c1c1f"),
			text:      style.Hex("#f5f5f7"),
			muted:     style.RGBA(235, 235, 245, 0.56),
			faint:     style.RGBA(235, 235, 245, 0.3),
			hairline:  style.RGBA(255, 255, 255, 0.07),
			hover:     style.RGBA(255, 255, 255, 0.06),
			press:     style.RGBA(255, 255, 255, 0.1),
			accent:    style.Hex("#30a46c"),
			like:      style.Oklch(0.66, 0.2, 22),
			onAccent:  style.Hex("#ffffff"),
			cardShade: style.RGBA(0, 0, 0, 0.45),
		}
	}
	return palette{
		bg:        style.Hex("#ffffff"),
		sidebar:   style.Hex("#f4f4f6"),
		text:      style.Hex("#1d1d1f"),
		muted:     style.RGBA(60, 60, 67, 0.62),
		faint:     style.RGBA(60, 60, 67, 0.32),
		hairline:  style.RGBA(0, 0, 0, 0.07),
		hover:     style.RGBA(0, 0, 0, 0.04),
		press:     style.RGBA(0, 0, 0, 0.08),
		accent:    style.Hex("#30a46c"),
		like:      style.Oklch(0.6, 0.21, 24),
		onAccent:  style.Hex("#ffffff"),
		cardShade: style.RGBA(0, 0, 0, 0.16),
	}
}

func iconButton(icon *ui.SVG, size float32, color style.Color, label string) ui.Element {
	b := roundButton(size, color, label)
	b.Children(func() { ui.Icon(icon).Style(style.Width(size), style.Height(size)) })
	return b
}

func roundButton(size float32, color style.Color, label string) ui.Element {
	return ui.ButtonBase().Style(style.Width(size+16), style.Height(size+16), style.Align(style.Center),
		style.Justify(style.Center), style.Radius(999), style.TextColor(color),
		style.Hover(style.Background(style.RGBA(128, 128, 128, 0.14))),
		style.Pressed(style.Scale(0.88)), buttonTransition()).Label(label)
}

func (h *Home) cover(url string, px int, size, radius float32) ui.Element {
	c := ui.Current()
	p := paletteFor(c.Theme())
	box := ui.Box().Style(style.Width(size), style.Height(size), style.Radius(radius), style.Align(style.Center), style.Justify(style.Center))
	bitmap := pluginapi.ArtworkView(h.host, url, px, box)
	fade := artwork.CoverFade(bitmap)
	box.Style(style.Background(func() style.Color {
		if fade.Get() < 1 {
			return p.hover
		}
		return style.Transparent
	}))
	box.Children(func() {
		ui.Icon(iconNote).Style(style.Width(size*0.3), style.Height(size*0.3),
			style.TextColor(p.faint), style.Opacity(func() float32 { return 1 - fade.Get() }))
		artwork.CoverImage(bitmap, radius, fade)
	})
	return box
}

func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func (h *Home) coverAtSize(url string, size, radius float32) ui.Element {
	px := int(size * 3)
	if size <= 40 {
		px = 80
	}
	return h.cover(url, px, size, radius)
}

func playButton(playing func() bool, size float32, color style.Color) ui.Element {
	b := roundButton(size, color, "播放/暂停")
	value := ui.AnimateTo(func() float32 {
		if playing() {
			return 1
		}
		return 0
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	b.Children(func() {
		ui.Box().Style(style.Width(size), style.Height(size)).Children(func() {
			for _, icon := range []struct {
				svg   *ui.SVG
				pause bool
			}{{iconPlaySolid, false}, {iconPause, true}} {
				opacity := func() float32 {
					v := value.Get()
					if !icon.pause {
						v = 1 - v
					}
					return max(0, min(v, 1))
				}
				ui.Icon(icon.svg).Style(style.Position(style.Absolute), style.Top(0), style.Left(0),
					style.Width(size), style.Height(size), style.Opacity(opacity),
					style.Scale(func() float32 { return 0.4 + 0.6*opacity() }))
			}
		})
	})
	return b
}

func npShimmer() shimmer {
	return shimmer{base: white.Alpha(0.1), sheen: white.Alpha(0.2)}.in()
}

func lyricsSkeleton(s shimmer) {
	ui.Column().Style(style.Gap(6), style.Padding(0, 8, 0, 0)).Children(func() {
		for i := range 7 {
			ui.Box().Key(i).Style(style.Padding(10, 12)).Children(func() {

				s.text(30, 1.25).Style(style.Width(style.Percent(boneWidth(i+1) * 0.9)))
			})
		}
	})
}

func stageSkeleton(s shimmer, f, w float32) {
	ui.Row().Style(style.Wrap(true), style.Justify(style.Center), style.Align(style.Center), style.Padding(0, w*0.1), style.Gap(f*0.35)).Children(func() {
		for _, n := range []float32{2.2, 1.3, 3.1, 1.8} {

			s.bone(f*0.22).Style(style.Width(f*n), style.Height(f*0.85))
		}
	})
}

func edgeShown(under func() bool) *ui.Animated {
	return ui.AnimateTo(func() float32 {
		if under() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 180 * time.Millisecond})
}

func (h *Home) moreButton(key string, menu func(*ui.Menu)) ui.Element {
	c := ui.Current()

	b := iconButton(iconMore, 18, paletteFor(c.Theme()).muted, "更多").Key(key)
	b.Menu(menu)
	return b
}
