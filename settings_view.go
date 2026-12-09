package qqmusic

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/waygu-music-plugin/sdk/desktop"
)

func (h *Home) desktopSettings() {
	c := ui.Current()
	desktop.ShowHostToasts(h.host)
	p := paletteFor(c.Theme())
	desktop.PreferencesView(h.host, desktop.PreferencesViewOptions{
		Background: p.bg, Muted: p.muted, Border: p.hairline,
		LyricsPreset:  func() style.Color { return h.desktopLyricsPreset(h.host.DesktopLyricsState().Color) },
		EqualizerIcon: iconEqualizer,
		Provider:      h.musicSettings,
	})
}

func (h *Home) musicSettings(group func(string, func()), row func(string, string, string, func())) {
	settings := h.preferences
	if settings == nil {
		return
	}
	group("播放", func() {
		row("shared-quality", "音质", "下一首歌曲开始生效", func() {
			levels := []string{"standard", "exhigh", "lossless"}
			labels := []string{"标准（128k）", "极高（320k）", "无损（FLAC）"}
			chosen := ui.NewSignal(labels[1])
			for i, level := range levels {
				if settings.Quality == level {
					chosen.Set(labels[i])
				}
			}
			ui.Select(chosen, labels).Key("shared-quality-select").Label("音质").Style(style.Width(150)).OnChange(func() {
				for i, label := range labels {
					if chosen.Get() == label {
						settings.Quality = levels[i]
						h.savePreferences()
						break
					}
				}
			})
		})
		row("shared-normalize", "音量均衡", "让不同歌曲听起来音量相近", func() {
			on := ui.NewSignal(settings.Normalize == nil || *settings.Normalize)
			ui.Switch(on, "").Key("shared-normalize-switch").Label("音量均衡").OnChange(func() {
				value := on.Get()
				settings.Normalize = &value
				h.savePreferences()
				h.host.SetVolume(h.host.Volume())
			})
		})
		row("shared-hot-comments", "间奏时显示热评", "歌词空白处显示热门评论", func() {
			on := ui.NewSignal(settings.HotComments)
			ui.Switch(on, "").Key("shared-hot-comments-switch").Label("间奏时显示热评").OnChange(func() {
				settings.HotComments = on.Get()
				h.savePreferences()
			})
		})
	})
}
