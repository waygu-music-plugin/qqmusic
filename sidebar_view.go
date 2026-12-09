package qqmusic

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/pluginapi/artwork"
)

func (h *Home) navItem(icon *ui.SVG, label string, r Route) {
	c := ui.Current()
	p := paletteFor(c.Theme())
	selected := func() bool { return h.navigation.Get().route == r && !h.nowPlayingSignal().Get() }
	b := ui.ButtonBase().Key("platform-"+label).Style(s.Height(34), s.Padding(0, 10), s.Gap(10), s.Radius(8), s.Align(s.Center), s.Justify(s.Start)).FocusRing(false).Label(label)
	hover := ui.NewSignal(false)
	b.OnHover(hover.Set)
	bg := ui.AnimateColorTo(func() s.Color { return sidebarRowColor(selected(), hover.Get(), p) }, ui.Animation{Duration: 120 * time.Millisecond})
	b.Style(s.Background(bg.Get))
	color := func() s.Color {
		if selected() {
			return p.accent
		}
		return p.text
	}
	b.Children(func() {
		ui.Icon(icon).Style(s.Width(17), s.Height(17), s.TextColor(color))
		ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(500), s.TextColor(p.text))
	})
	b.OnClick(func() {
		h.navigate(r)
	})
}

func sidebarRowColor(selected, hover bool, p palette) s.Color {
	if selected {
		return p.press
	}
	if hover {
		return p.hover
	}
	return s.Transparent
}

func playlistHeader(create func()) {
	c := ui.Current()
	p := paletteFor(c.Theme())
	ui.Row().Style(s.Align(s.Center), s.Margin(18, 4, 6, 10)).Children(func() {
		ui.Text("歌单").Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.faint), s.Grow(1))
		if create != nil {
			iconButton(iconPlus, 13, p.faint, "新建歌单").OnClick(func() {
				create()
			})
		}
	})
}

func (h *Home) playlistItem(key string, pl pluginapi.Playlist, selected func() bool, menu func(*ui.Menu), click func()) {
	c := ui.Current()
	p := paletteFor(c.Theme())
	b := ui.ButtonBase().Key(key).Style(s.Height(34), s.Padding(0, 8, 0, 8), s.Gap(10), s.Radius(8), s.Align(s.Center), s.Justify(s.Start)).FocusRing(false).Label(pl.Name)
	hover := ui.NewSignal(false)
	b.OnHover(hover.Set).Style(s.Background(func() s.Color { return sidebarRowColor(selected(), hover.Get(), p) }))
	b.Children(func() {
		h.cover(pl.Cover(), 80, 22, 5)
		ui.Text(pl.Name).Style(s.FontSize(13), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
	})
	if menu != nil {
		b.ContextMenu(menu)
	}
	b.OnClick(func() {
		if click != nil {
			click()
		}
	})
}

func (h *Home) accountRow(avatar, username, status string, actions []AccountAction) {
	c := ui.Current()
	p := paletteFor(c.Theme())
	b := ui.ButtonBase().Key("platform-account").Style(s.Height(40), s.Padding(0, 8, 0, 8), s.Gap(10), s.Radius(10), s.Align(s.Center), s.Justify(s.Start)).FocusRing(false).Label(username)
	hover := ui.NewSignal(false)
	b.OnHover(hover.Set).Style(s.Background(func() s.Color {
		if hover.Get() || h.accountOpen.Get() {
			return p.hover
		}
		return s.Transparent
	}))
	b.Expanded(h.accountOpen).Children(func() {
		if avatar != "" {
			h.avatar(avatar, 26, p.press)
		} else {
			ui.Box().Style(s.Width(26), s.Height(26), s.Radius(13), s.Background(p.press), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(iconServer).Style(s.Width(14), s.Height(14), s.TextColor(p.muted))
			})
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(username).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			if status != "" {
				ui.Text(status).Style(s.FontSize(11.5), s.TextColor(p.faint), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			}
		})
		ui.Icon(iconUpDown).Style(s.Width(13), s.Height(13), s.TextColor(p.faint))
	})
	b.OnClick(func() {
		h.accountOpen.Set(!h.accountOpen.Get())
	})
	pop := popoverColors(p.dark)
	ui.PopoverBase(b, h.accountOpen, func(panel ui.Element) {
		panel.Key("platform-account-menu").Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("账户").Style(
			s.Padding(5), s.Gap(1), s.Radius(12), s.Background(pop.fill), s.BorderWidth(.5), s.BorderColor(pop.edge),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: s.RGBA(0, 0, 0, .2)}),
			s.Origin(.5, 1), ui.Animate(&ui.Transition{Animation: ui.Snappy}),
			s.Enter(s.Scale(.96), s.Y(4)), s.Exit(s.Scale(.98)),
		)
		for i, action := range actions {
			if action.Separator && i > 0 {
				ui.Box().Style(s.Height(0.5), s.Margin(4, 8), s.Background(pop.edge))
			}
			item := menuItem(action.Icon, action.Label, action.Shortcut)
			if action.Danger {
				item.Style(s.TextColor(p.accent))
			}
			item.OnClick(func() {
				h.accountOpen.Set(false)
				if action.Action != nil {
					action.Action()
				}
			})
		}
	}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 6, MatchWidth: true})

}

func menuItem(icon *ui.SVG, label, shortcut string) ui.Element {
	c := ui.Current()
	p := paletteFor(c.Theme())
	b := ui.ButtonBase().Key(label).Role(ui.RoleMenuItem).Label(label).Style(s.Height(30), s.Padding(0, 8, 0, 8), s.Gap(9), s.Radius(7), s.Align(s.Center), s.Justify(s.Start)).FocusRing(false)
	b.Style(s.Hover(s.Background(p.press)), s.FocusVisible(s.Background(p.press)))
	b.Children(func() {
		ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(p.muted))
		ui.Text(label).Style(s.FontSize(13), s.Grow(1))
		if shortcut != "" {
			ui.Text(shortcut).Style(s.FontSize(12), s.TextColor(p.faint))
		}
	})
	return b
}

// popover holds the colors of a popover as AppKit draws them.
type popover struct {
	fill, edge, track, knob s.Color
}

func popoverColors(dark bool) popover {
	if dark {
		return popover{fill: s.Hex("#2b2b2e"), edge: s.RGBA(255, 255, 255, 0.14), track: s.RGBA(255, 255, 255, 0.16), knob: s.Hex("#ececec")}
	}
	return popover{fill: s.Hex("#f6f6f6"), edge: s.RGBA(0, 0, 0, 0.12), track: s.RGBA(0, 0, 0, 0.12), knob: s.Hex("#ffffff")}
}

func (h *Home) avatar(url string, size float32, placeholder s.Color) {
	box := ui.Box().Style(s.Width(size), s.Height(size), s.Radius(999), s.Background(placeholder))
	bitmap := pluginapi.ArtworkView(h.host, url, 80, box)
	fade := artwork.CoverFade(bitmap)
	box.Children(func() {
		artwork.CoverImage(bitmap, 999, fade)
	})
}
