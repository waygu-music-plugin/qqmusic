package qqmusic

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/waygu-music-plugin/sdk/pluginapi"
)

const (
	sidebarWidth    = 232
	playerBarHeight = 84
	pagePad         = 40
	pageGap         = 12
	topEdgePad      = 6
	topBarHeight    = 40
	buttonsHeight   = topBarHeight + topEdgePad
)

func (h *Home) insets() (top, bottom float32) {
	top = topBar()
	if runtime.GOOS == "darwin" {
		// The edge reaches a little below the traffic lights' strip.
		top += topEdgePad
	}
	return top, playerBarHeight
}

func topBar() float32 {
	c := ui.Current()
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(c.TitleBar().Get().Height, topBarHeight)
}

func (h *Home) followScrollEdges(scroll *ui.ScrollState) {
	if scroll == nil {
		return
	}
	type edges struct{ top, bottom bool }
	read := func() edges {
		y := scroll.Y()
		return edges{y > .5, y < scroll.MaxY()-.5}
	}
	apply := func(e edges) { h.setEdges(e.top, e.bottom) }
	apply(ui.Untrack(read))
	ui.Watch(read, func(value, _ edges) { apply(value) })
}

func (h *Home) centered(err string, retry func()) {
	h.setEdges(false, false)
	c := ui.Current()
	top, bottom := h.insets()

	ui.Column().Style(style.Grow(1), style.Padding(top, 0, bottom, 0), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {

		ui.Text(err).Style(style.TextColor(paletteFor(c.Theme()).muted), style.FontSize(13))

		if retry != nil {
			ui.Button("重试").OnClick(func() {
				retry()
			})
		}
	})
}

func (h *Home) listHeading(title, sub string) {
	c := ui.Current()
	ui.Column().Style(style.Gap(4), style.Margin(0, 0, 18, 0)).Children(func() {
		if sub != "" {

			ui.Text(sub).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(paletteFor(c.Theme()).muted), style.LetterSpacing(0.4))
		}
		ui.Text(title).Style(style.FontSize(30), style.FontWeight(700), style.LetterSpacing(-0.6))
	})
}

func (h *Home) nowPlayingBars() {
	c := ui.Current()
	color := paletteFor(c.Theme()).accent
	ui.Box().Style(style.Width(16), style.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := h.host.PlaybackLevels()
		h.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &h.rowBars, 4, color, 2.5)
		if live || h.rowBars.group(0, pluginapi.SpectrumBands) > 0.01 {
			p.RepaintNext()
		}
	})
}

func (h *Home) cardWidth() (int, float32) {
	c := ui.Current()
	const gap = 20

	w := c.Size().Get().Width
	cols := h.columns(168)
	inner := w - sidebarWidth - 2*pagePad
	return cols, (inner - gap*float32(cols-1)) / float32(cols)
}

type barState struct {
	h    [pluginapi.SpectrumBands]float32
	last time.Time
}

func (st *barState) step(now time.Time, target [pluginapi.SpectrumBands]float32, live bool) {
	dt := float32(now.Sub(st.last).Seconds())
	if st.last.IsZero() || dt > 0.2 {
		dt = 0.016
	}
	st.last = now
	for i := range st.h {
		tg := target[i]
		if !live {
			tg = 0
		}
		k := float32(18) // rises fast
		if tg < st.h[i] {
			k = 6 // falls slowly
		}
		st.h[i] += (tg - st.h[i]) * min(1, k*dt)
	}
}

// group returns the mean of bands [from, to).
func (st *barState) group(from, to int) float32 {
	var s float32
	for i := from; i < to; i++ {
		s += st.h[i]
	}
	return s / float32(to-from)
}

func drawBars(p *ui.Painter, r ui.Rect, st *barState, n int, color style.Color, minH float32) {
	gap := r.W / float32(n) * 0.38
	w := (r.W - gap*float32(n-1)) / float32(n)
	per := pluginapi.SpectrumBands / n
	for i := range n {
		// Shape the response: low bands are loud already.
		v := st.group(i*per, (i+1)*per)
		v = v * v * 1.15
		h := max(minH, min(r.H, r.H*v))
		x := r.X + float32(i)*(w+gap)
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
	}
}

func (h *Home) resetPageLayout() {

	h.trackScroll, h.cardScroll = ui.NewScrollState(), ui.NewScrollState()
	h.setEdges(false, false)
	h.laidOutRoute = h.route
}
