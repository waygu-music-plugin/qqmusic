package qqmusic

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/waygu-music-plugin/sdk/pluginapi"
)

func (h *Home) castButton(pal palette) {
	read := pluginapi.CastingView(h.host)
	ui.Show(func() bool { return read().Available }, func() {
		if h.castOpen == nil {
			h.castOpen = ui.NewSignal(false)
		}
		h.castMenu(pal, h.castOpen, read)
	})
}

func (h *Home) castMenu(pal palette, open *ui.Signal[bool], read func() pluginapi.CastingState) {
	button := iconButton(iconCast, 16, pal.muted, "无线投送 (DLNA)")
	button.Expanded(open).Style(s.TextColor(func() s.Color {
		if read().Sending {
			return pal.accent
		}
		return pal.muted
	})).OnClick(func() {
		open.Set(!open.Get())
		if open.Get() {
			h.host.ScanCastingDevices()
		}
	})
	pop := popoverColors(pal.dark)
	ui.PopoverBase(button, open, func(panel ui.Element) {
		const arrow = 7
		panel.Key("cast-popover").Label("无线投送").Style(s.Width(240), s.Padding(12, 14), s.Radius(12),
			s.Background(pop.fill), s.BorderWidth(.5), s.BorderColor(pop.edge), s.Gap(8),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: s.RGBA(0, 0, 0, .2)}),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			cx, foot := r.X+r.W/2, r.Y+r.H
			tip := (&ui.Path{}).MoveTo(cx-arrow-1, foot-.75).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot-.75).Close()
			p.FillPath(tip, pop.fill)
			edge := (&ui.Path{}).MoveTo(cx-arrow-1, foot).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot)
			p.StrokePath(edge, .5, pop.edge)
		})
		ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text("投送至设备 (DLNA)").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.text))
			ui.ButtonBase().Key("refresh-dlna").Style(s.Padding(2, 6), s.Radius(4)).
				AccessDisabled(func() bool { return read().Scanning }).OnClick(h.host.ScanCastingDevices).Children(func() {
				ui.Text(func() string {
					if read().Scanning {
						return "搜索中…"
					}
					return "刷新"
				}).Style(s.FontSize(11), s.TextColor(pal.accent))
			})
		})
		ui.Box().Style(s.Height(.5), s.Background(pop.edge))
		addDevice := func(key string, dev pluginapi.CastingDevice, glyph *ui.SVG, selected func() bool) {
			ui.ButtonBase().Key(key).Style(s.Padding(6, 8), s.Radius(6), s.Align(s.Center), s.Justify(s.SpaceBetween)).
				Label(dev.Name).OnClick(func() {
				h.host.SwitchPlaybackOutput(dev.ID)
				open.Set(false)
			}).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Shrink(1), s.MinWidth(0)).Children(func() {
					ui.Icon(glyph).Style(s.Width(14), s.Height(14), s.TextColor(pal.muted))
					ui.Text(dev.Name).Style(s.FontSize(12.5), s.TextColor(pal.text), s.SingleLine(true))
				})
				ui.Show(selected, func() {
					ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(pal.accent))
				})
			})
		}
		addDevice("local-device", pluginapi.CastingDevice{Name: "本机播放"}, iconHeadset, func() bool {
			return !read().Sending
		})
		devices := ui.NewMemoFunc(func() []pluginapi.CastingDevice {
			state := read()
			if active := state.Active; active != nil && !slices.ContainsFunc(state.Devices, func(d pluginapi.CastingDevice) bool {
				return d.ID == active.ID || d.Name == active.Name
			}) {
				return append([]pluginapi.CastingDevice{*active}, state.Devices...)
			}
			return state.Devices
		}, slices.Equal)
		ui.For(devices.Get, func(d pluginapi.CastingDevice) string { return d.ID }, func(d pluginapi.CastingDevice) {
			addDevice("dev-"+d.ID, d, iconCast, func() bool {
				active := read().Active
				return active != nil && (active.ID == d.ID || active.Name == d.Name)
			})
		})
		message := func() string {
			state := read()
			if text := state.ScanTask.Message; text != "" {
				return text
			}
			if !state.Scanning && len(devices.Get()) == 0 {
				return "未发现局域网音响/电视设备"
			}
			return ""
		}
		ui.Show(func() bool { return message() != "" }, func() {
			ui.Text(message).Style(s.FontSize(11), s.TextColor(pal.muted), s.Padding(6, 4))
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.Center, Offset: 10})
}
