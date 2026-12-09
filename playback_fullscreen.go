package qqmusic

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type playbackWindow interface {
	IsFullScreen() bool
	SetFullScreen(bool)
	OnEnterFullScreen(func()) func()
	OnLeaveFullScreen(func()) func()
}

type fullscreenTransition uint8

const (
	fullscreenIdle fullscreenTransition = iota
	fullscreenEntering
	fullscreenLeaving
	fullscreenTimeout = 3 * time.Second
	restoreIdleDelay  = 2 * time.Second
)

type playbackFullscreen struct {
	window playbackWindow
	stop   func()
	owned  bool
	target fullscreenTransition
	since  time.Time

	full    *ui.Signal[bool]
	pending *ui.Signal[fullscreenTransition]
}

func (f *playbackFullscreen) bind(window playbackWindow, redraw func()) {
	if f.window == window {
		return
	}
	if f.stop != nil {
		f.restore()
		f.stop()
	}
	*f = playbackFullscreen{window: window, full: ui.NewSignal(window.IsFullScreen()), pending: ui.NewSignal(fullscreenIdle)}
	offEnter := window.OnEnterFullScreen(func() {
		cancelled := f.target == fullscreenEntering && !f.owned
		f.target = fullscreenIdle
		f.publish()
		if cancelled {
			f.request(fullscreenLeaving)
		}
		redraw()
	})
	offLeave := window.OnLeaveFullScreen(func() {
		f.owned, f.target = false, fullscreenIdle
		f.publish()
		redraw()
	})
	f.stop = func() {
		offEnter()
		offLeave()
	}
}

func (f *playbackFullscreen) request(target fullscreenTransition) {
	f.target, f.since = target, time.Now()
	f.publish()
	f.window.SetFullScreen(target == fullscreenEntering)
}

func (f *playbackFullscreen) expire() {
	if f.target != fullscreenIdle && time.Since(f.since) >= fullscreenTimeout {
		f.target = fullscreenIdle
		if !f.window.IsFullScreen() {
			f.owned = false
		}
		f.publish()
	}
}

// escape handles fullscreen before the caller dismisses Now Playing.
func (f *playbackFullscreen) escape() bool {
	if f.window == nil {
		return false
	}
	f.expire()
	switch f.target {
	case fullscreenEntering:
		// Some window managers animate entry. Finish the exit once they confirm it.
		f.owned = false
		return true
	case fullscreenLeaving:
		return true
	}
	if !f.window.IsFullScreen() {
		return false
	}
	f.owned = false
	f.request(fullscreenLeaving)
	return true
}

// restore only unwinds fullscreen that was entered through the playback view.
func (f *playbackFullscreen) restore() {
	if f.owned {
		f.escape()
	}
}

func (f *playbackFullscreen) publish() {
	f.full.Set(f.window.IsFullScreen() || f.target == fullscreenEntering)
	f.pending.Set(f.target)
}

func (f *playbackFullscreen) button(width func() float32, pointerIn, canEnter func() bool) {
	c := ui.Current()
	if f.window == nil {
		return
	}
	var timeout func()
	ui.Watch(f.pending.Get, func(target, _ fullscreenTransition) {
		if timeout != nil {
			timeout()
			timeout = nil
		}
		if target != fullscreenIdle {
			timeout = c.After(fullscreenTimeout, f.expire)
		}
	})
	ui.OnCleanup(func() {
		if timeout != nil {
			timeout()
		}
	})
	top := topBar()
	right := func() float32 { return npSideX(width()) }
	ui.Show(f.full, func() {
		restore := ui.NewSignal(true)
		var stop func()
		wake := func() {
			restore.Set(true)
			if stop != nil {
				stop()
			}
			stop = c.After(restoreIdleDelay, func() { restore.Set(false) })
		}
		wake()
		ui.OnCleanup(func() {
			if stop != nil {
				stop()
			}
		})
		// The narrow corner stays able to notice motion after the button fades.
		ui.Box().Key("fullscreen-restore-zone").Style(s.Position(s.Absolute), s.Top(0), s.Right(0),
			s.Width(func() float32 { return right() + 100 }), s.Height(top+npTabsHeight+24),
		).OnPointerMove(func(_, _ float32) { wake() }).Children(func() {
			ui.Show(restore, func() { f.control(top, right, func() bool { return true }, true) })
		})
	}, func() {
		ui.Show(canEnter, func() { f.control(top, right, pointerIn, false) })
	})
}

func (f *playbackFullscreen) control(top float32, right func() float32, shown func() bool, full bool) {
	label, hint := "全屏", "进入全屏"
	if full {
		label, hint = "恢复", "恢复窗口（Esc）"
	}
	b := ui.ButtonBase().Key("playback-fullscreen").Style(s.Position(s.Absolute), s.Top(top), s.Right(right),
		s.Width(54), s.Height(npTabsHeight), s.Align(s.Center), s.Justify(s.Center), s.Radius(999),
		s.Hover(s.Background(white.Alpha(.06))),
	).FocusRing(false).Label(label).Tooltip(hint)
	if full {
		b.Style(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond}, Opacity: true}),
			s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)))
	}
	reveal(b, shown).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(white.Alpha(.55)),
			s.GroupHover(s.TextColor(white.Alpha(.85))))
	})
	b.OnClick(func() {
		if !f.escape() {
			f.owned = true
			f.request(fullscreenEntering)
		}
	})
}
