package qqmusic

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/sdk/pluginapi/eq"
	"github.com/waygu-music-plugin/sdk/pluginapi/storage"
)

// eqUIState is the equalizer's transient interface state: its managers,
// the presets it has read, and the dialogs and AutoEQ list it shows.
type eqUIState struct {
	presets *eq.PresetStore
	autoeq  *eq.AutoEQ
	loaded  []eq.Preset

	saveName string
	saveErr  string

	deleteName string

	autoeqQuery   string
	autoeqLoading bool
	autoeqErr     string
	autoeqMetas   []eq.Meta
	autoeqBusy    string

	view                             *ui.Signal[uint64]
	saveView, deleteView, autoeqView *ui.Signal[bool]
}

func (h *Home) eqManagers() (*eq.PresetStore, *eq.AutoEQ) {
	if h.eqUI.presets == nil {
		path, err := storage.LegacyDataPath("eq_presets")
		if err != nil {
			path = "eq_presets"
		}
		h.eqUI.presets = eq.NewPresetStore(path)
	}
	if h.eqUI.autoeq == nil {
		path, err := storage.LegacyCachePath("autoeq")
		if err != nil {
			path = "autoeq"
		}
		h.eqUI.autoeq = eq.NewAutoEQ(path, 20*time.Second)
	}
	return h.eqUI.presets, h.eqUI.autoeq
}

func (h *Home) loadEQPresets() {
	store, _ := h.eqManagers()
	h.eqUI.loaded = store.List()
}

// eqChanged redraws the windows after a change to the equalizer. The
// settings themselves are saved when the app quits: a slider drag changes
// them many times a second, and each would otherwise write the file.
func (h *Home) eqChanged() {
	if h.eqUI.view != nil {
		h.eqUI.view.Update(func(v uint64) uint64 { return v + 1 })
	}
}

func (h *Home) eqState() *eq.Settings {
	h.eqUI.view.Get()
	return &h.eqSettings
}

func (h *Home) resetEqualizerView() {
	d := &h.eqUI
	if h.eqOpen != nil {
		h.eqOpen.Set(false)
		d.saveView.Set(false)
		d.deleteView.Set(false)
		d.autoeqView.Set(false)
	}
	d.autoeqLoading, d.autoeqBusy = false, ""
	h.eqChanged()
}

// eqButton is the graphic equalizer's button and panel, over the player.
// It shows only while MPV plays, where the equalizer runs.
func (h *Home) eqButton(pal palette) {
	ui.Show(h.host.EqualizerAvailable, func() {
		d := &h.eqUI
		if h.eqOpen == nil {
			h.eqOpen = ui.NewSignal(false)
			d.view = ui.NewSignal(uint64(0))
			d.saveView, d.deleteView, d.autoeqView = ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
		}
		h.eqPopover(pal)
		ui.OnCleanup(h.resetEqualizerView)
	})
}

func (h *Home) eqPopover(pal palette) {
	open := h.eqOpen
	b := iconButton(iconEqualizer, 16, pal.muted, "图形均衡器 (EQ)")
	b.Expanded(open).Style(style.TextColor(func() style.Color {
		if open.Get() {
			return pal.accent
		}
		return pal.muted
	})).OnClick(func() {
		if !open.Get() {
			h.eqSettings = h.host.EqualizerSettings()
			h.eqSettings.Normalize()
			if h.eqUI.loaded == nil {
				h.loadEQPresets()
			}
		}
		open.Set(!open.Get())
	})

	pop := popoverColors(pal.dark)
	ui.PopoverBase(b, open, func(panel ui.Element) {
		const arrow = 7
		panel.Key("eq-popover").Label("图形均衡器").Style(
			style.Width(460), style.Padding(14, 16), style.Radius(12), style.Background(pop.fill),
			style.BorderWidth(.5), style.BorderColor(pop.edge), style.Gap(10),
			style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: style.RGBA(0, 0, 0, .2)}),
		)
		panel.Draw(func(p *ui.Painter, r ui.Rect) {
			cx, foot := r.X+r.W/2, r.Y+r.H
			tip := (&ui.Path{}).MoveTo(cx-arrow-1, foot-0.75).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot-0.75).Close()
			p.FillPath(tip, pop.fill)
			edge := (&ui.Path{}).MoveTo(cx-arrow-1, foot).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot)
			p.StrokePath(edge, 0.5, pop.edge)
		})

		ui.Row().Style(style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Icon(iconEqualizer).Style(style.Width(14), style.Height(14), style.TextColor(pal.text))
				ui.Text("图形均衡器").Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(pal.text))
			})
			on := ui.NewSignal(h.eqSettings.Enabled)
			ui.Watch(func() bool { return h.eqState().Enabled }, func(v, _ bool) { on.Set(v) })
			ui.Switch(on, "").Key("eq-pop-toggle").Label("启用均衡器").OnChange(func() {
				h.eqSettings.Enabled = on.Get()
				h.applyEQ()
			})
		})

		h.eqPresetRow(pal)
		h.eqTypeRow(pal)
		h.eqPreampRow(pal)
		h.eqSliders(pal)
		h.eqAutoEQRow(pal)
	}, ui.Placement{Side: ui.SideTop, Align: style.Center, Offset: 10})

	h.eqSaveDialog()
	h.eqDeleteDialog()
	h.eqAutoEQDialog()
}

func (h *Home) applyEQ() {
	h.eqChanged()
	h.host.ApplyEqualizer(h.eqSettings)
}

func eqPresetLabel(p eq.Preset) string {
	if p.Label != "" {
		return p.Label
	}
	return p.Name
}

func (h *Home) eqPresetRow(pal palette) {
	s, d := &h.eqSettings, &h.eqUI
	current := func() string {
		name := h.eqState().Preset
		for _, p := range d.loaded {
			if p.Name == name {
				return eqPresetLabel(p)
			}
		}
		return "自定义"
	}
	selected := ui.NewSignal(current())
	ui.Watch(current, func(v, _ string) { selected.Set(v) })
	names := ui.NewMemoFunc(func() []string {
		d.view.Get()
		result := make([]string, 0, len(d.loaded)+1)
		for _, preset := range d.loaded {
			result = append(result, eqPresetLabel(preset))
		}
		return append(result, "自定义")
	}, slices.Equal)
	ui.Row().Style(style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Text("预设").Style(style.FontSize(11.5), style.TextColor(pal.muted))
			ui.Select(selected, names.Get).Key("eq-pop-preset").Label("预设音效").Style(style.Width(130)).OnChange(func() {
				label := selected.Get()
				if label == "自定义" {
					s.Preset = ""
					h.applyEQ()
					return
				}
				for _, preset := range d.loaded {
					if label != eqPresetLabel(preset) {
						continue
					}
					s.Type, s.Preamp, s.Preset = preset.Type, preset.Preamp, preset.Name
					s.Bands = slices.Clone(preset.Bands)
					s.AutoEQPath, s.AutoEQName = "", ""
					h.applyEQ()
					return
				}
			})
		})
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Button("保存").Key("eq-save").OnClick(func() {
				d.saveName = s.Preset
				if _, ok := eq.Builtin(d.saveName); ok {
					d.saveName = ""
				}
				d.saveErr = ""
				d.saveView.Set(true)
			})
			ui.Show(func() bool { return h.eqUserPreset(h.eqState().Preset) }, func() {
				ui.Button("删除").Key("eq-delete").OnClick(func() {
					d.deleteName = s.Preset
					d.deleteView.Set(true)
				})
			})
		})
	})
}

func (h *Home) eqUserPreset(name string) bool {
	if name == "" {
		return false
	}
	for _, p := range h.eqUI.loaded {
		if p.Name == name && !p.Builtin {
			return true
		}
	}
	return false
}

func (h *Home) eqTypeRow(pal palette) {
	s := &h.eqSettings
	options := []string{"ISO 15 段", "ISO 10 段"}
	mode := func() string {
		if h.eqState().Type == eq.TypeISO10 {
			return options[1]
		}
		return options[0]
	}
	chosen := ui.NewSignal(mode())
	ui.Watch(mode, func(v, _ string) { chosen.Set(v) })
	ui.Row().Style(style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
		ui.Text("频段").Style(style.FontSize(11.5), style.TextColor(pal.muted))
		ui.Select(chosen, options).Key("eq-pop-type").Label("均衡器频段").Style(style.Width(130)).OnChange(func() {
			typ := eq.TypeISO15
			if chosen.Get() == options[1] {
				typ = eq.TypeISO10
			}
			if typ != s.Type {
				s.Bands = eq.Interpolate(s.Bands, s.Type, typ)
				s.Type = typ
				h.eqApplyCustom()
			}
		})
	})
}

func (h *Home) eqApplyCustom() {
	h.eqSettings.Preset = ""
	h.eqSettings.AutoEQPath, h.eqSettings.AutoEQName = "", ""
	h.applyEQ()
}

func (h *Home) eqPreampRow(pal palette) {
	read := func() float64 { return h.eqState().Preamp }
	value := ui.NewSignal(read())
	ui.Watch(read, func(v, _ float64) { value.Set(v) })
	ui.Row().Style(style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
		ui.Text("前置增益").Style(style.FontSize(11.5), style.TextColor(pal.muted))
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Slider(value, -12, 12).Key("eq-pop-preamp").Style(style.Width(160)).OnChange(func() {
				h.eqSettings.Preamp = value.Get()
				h.eqApplyCustom()
			})
			ui.Text(func() string { return fmt.Sprintf("%+.1f dB", value.Get()) }).
				Style(style.FontSize(11), style.TextColor(pal.muted), style.Width(52), style.TextAlign(style.End), style.SingleLine(true))
		})
	})
}

func (h *Home) eqSliders(pal palette) {
	ui.Row().Style(style.Gap(3), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.DynamicOn(func() string { return h.eqState().Type }, func(typ string) {
			for i, label := range eq.Labels(typ) {
				h.drawEqSlider(fmt.Sprintf("eq-pop-band-%d", i), i, label)
			}
		})
	})
}

func (h *Home) eqAutoEQRow(pal palette) {
	name := func() string { return h.eqState().AutoEQName }
	corrected := func() bool { return name() != "" }
	ui.Row().Style(style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
			ui.Text("耳机校正").Style(style.FontSize(11.5), style.TextColor(pal.muted))
			ui.Show(corrected, func() {
				ui.Text(name).Style(style.FontSize(11), style.TextColor(pal.text), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})
		})
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Show(corrected, func() {
				ui.Button("清除").Key("eq-autoeq-clear").OnClick(func() {
					h.eqSettings.Bands = make([]float64, eq.BandCount(h.eqSettings.Type))
					h.eqSettings.Preamp = 0
					h.eqApplyCustom()
				})
			})
			ui.Button("AutoEQ…").Key("eq-autoeq").OnClick(func() {
				h.eqUI.autoeqView.Set(true)
				h.loadAutoEQIndex()
			})
		})
	})
}

func (h *Home) eqDialogFrame(backdrop, panel ui.Element, key string, width, padding, gap float32) {
	p := h.pal
	backdrop.Style(style.Background(style.RGBA(0, 0, 0, .35)))
	panel.Key(key).Style(style.Width(width), style.Padding(padding), style.Radius(18), style.Gap(gap),
		style.Background(p.bg), style.BorderWidth(1), style.BorderColor(p.hairline),
		style.Shadow(style.BoxShadow{Y: 24, Blur: 60, Spread: -12, Color: style.RGBA(0, 0, 0, .4)}))
}

func (h *Home) eqSaveDialog() {
	d := &h.eqUI
	ui.DialogBase(d.saveView, func(backdrop, panel ui.Element) {
		h.eqDialogFrame(backdrop, panel, "eq-save-dialog", 360, 24, 14)
		ui.Text("保存均衡器预设").Style(style.FontSize(17), style.FontWeight(700))
		name := ui.NewSignal(d.saveName)
		submit := func() {
			d.saveName = name.Get()
			h.saveEQPreset()
			h.eqChanged()
		}
		input := ui.TextInput(name).Placeholder("预设名称").OnSubmit(submit)
		input.Element.Key("eq-preset-name").Label("预设名称").Style(style.FontSize(14)).AutoFocus()
		message := func() string { d.view.Get(); return d.saveErr }
		ui.Show(func() bool { return message() != "" }, func() {
			ui.Text(message).Style(style.FontSize(11.5), style.TextColor(h.pal.accent), style.LineHeight(1.4))
		})
		ui.Row().Style(style.Gap(10), style.Justify(style.End)).Children(func() {
			ui.Button("取消").Key("eq-save-cancel").OnClick(func() { d.saveView.Set(false) })
			ui.Button("保存").Key("eq-save-ok").AccessDisabled(func() bool {
				return strings.TrimSpace(name.Get()) == ""
			}).OnClick(submit)
		})
	})
}

func (h *Home) saveEQPreset() {
	d := &h.eqUI
	name := strings.TrimSpace(d.saveName)
	if name == "" {
		d.saveErr = "请输入预设名称"
		return
	}
	if name == "自定义" {
		d.saveErr = "这个名称被占用了"
		return
	}
	for _, p := range eq.Builtins() {
		if p.Label == name {
			d.saveErr = "这个名称被内置预设占用了"
			return
		}
	}
	store, _ := h.eqManagers()
	s := &h.eqSettings
	err := store.Save(eq.Preset{
		Name:   name,
		Type:   s.Type,
		Preamp: s.Preamp,
		Bands:  append([]float64(nil), s.Bands...),
	})
	if err != nil {
		d.saveErr = err.Error()
		return
	}
	s.Preset = name
	s.AutoEQPath, s.AutoEQName = "", ""
	h.loadEQPresets()
	d.saveView.Set(false)
	d.saveErr = ""
	h.eqChanged()
	h.host.ApplyEqualizer(h.eqSettings)
	h.host.Toast("已保存均衡器预设")
}

func (h *Home) eqDeleteDialog() {
	d := &h.eqUI
	ui.DialogBase(d.deleteView, func(backdrop, panel ui.Element) {
		p := h.pal
		h.eqDialogFrame(backdrop, panel, "eq-delete-dialog", 360, 24, 10)
		ui.Text("删除均衡器预设").Style(style.FontSize(17), style.FontWeight(700))
		ui.Text("确定删除预设“"+d.deleteName+"”吗？删除后无法恢复。").Style(style.FontSize(13), style.TextColor(p.muted), style.LineHeight(1.45))
		ui.Row().Style(style.Gap(10), style.Justify(style.End), style.Margin(8, 0, 0, 0)).Children(func() {
			ui.Button("取消").Key("eq-delete-cancel").OnClick(func() {
				d.deleteView.Set(false)
			})
			ui.Button("删除").Key("eq-delete-ok").OnClick(func() {
				store, _ := h.eqManagers()
				if err := store.Delete(d.deleteName); err != nil {
					h.host.Toast(err.Error())
				} else {
					h.eqSettings.Preset = ""
					h.loadEQPresets()
					h.eqChanged()
					h.host.ApplyEqualizer(h.eqSettings)
					h.host.Toast("已删除均衡器预设")
				}
				d.deleteView.Set(false)
			})
		})
	})

}

func (h *Home) loadAutoEQIndex() {
	d := &h.eqUI
	if d.autoeqLoading || len(d.autoeqMetas) > 0 {
		return
	}
	_, auto := h.eqManagers()
	d.autoeqLoading, d.autoeqErr = true, ""
	h.eqChanged()
	ctx := h.scope
	go func() {
		metas, err := auto.Index(ctx)
		h.postResult(ctx, func() {
			d.autoeqLoading = false
			if err != nil {
				d.autoeqErr = err.Error()
			} else {
				d.autoeqMetas = metas
			}
			h.eqChanged()
		})
	}()
}

func (h *Home) eqAutoEQDialog() {
	d := &h.eqUI
	ui.DialogBase(d.autoeqView, func(backdrop, panel ui.Element) {
		p := h.pal
		h.eqDialogFrame(backdrop, panel, "eq-autoeq-dialog", 520, 22, 12)
		ui.Row().Style(style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
			ui.Text("AutoEQ 耳机校正").Style(style.FontSize(17), style.FontWeight(700))
			ui.Button("关闭").Key("eq-autoeq-close").OnClick(func() { d.autoeqView.Set(false) })
		})
		ui.Text("选择你的耳机型号，套用对应的校正曲线。第一次打开需要联网载入列表。").Style(style.FontSize(11.5), style.TextColor(p.muted), style.LineHeight(1.4))
		query := ui.NewSignal(d.autoeqQuery)
		ui.TextInput(query).Placeholder("搜索耳机型号…").OnChange(func() { d.autoeqQuery = query.Get() }).
			Element.Key("eq-autoeq-search").Label("搜索耳机型号").Style(style.FontSize(14))

		type loadingState struct {
			loading bool
			message string
		}
		ui.DynamicOn(func() loadingState {
			d.view.Get()
			return loadingState{d.autoeqLoading, d.autoeqErr}
		}, func(state loadingState) {
			switch {
			case state.loading:
				ui.Text("正在载入耳机列表…").Style(style.FontSize(12), style.TextColor(p.muted))
			case state.message != "":
				ui.Text(state.message).Style(style.FontSize(12), style.TextColor(p.accent), style.LineHeight(1.4))
				ui.Button("重试").Key("eq-autoeq-retry").OnClick(func() {
					d.autoeqErr = ""
					if len(d.autoeqMetas) == 0 {
						h.loadAutoEQIndex()
					} else {
						h.eqChanged()
					}
				})
			default:
				const limit = 200
				results := ui.NewMemoFunc(func() []eq.Meta {
					d.view.Get()
					q := strings.ToLower(strings.TrimSpace(query.Get()))
					found := make([]eq.Meta, 0, min(limit+1, len(d.autoeqMetas)))
					for _, meta := range d.autoeqMetas {
						if q != "" && !strings.Contains(strings.ToLower(meta.Name+" "+meta.Source+" "+meta.Type), q) {
							continue
						}
						found = append(found, meta)
						if len(found) > limit {
							break
						}
					}
					return found
				}, slices.Equal)
				ui.Show(func() bool { return len(results.Get()) == 0 }, func() {
					ui.Text("没有匹配的耳机型号").Style(style.FontSize(12), style.TextColor(p.muted))
				})
				ui.Show(func() bool { return len(results.Get()) > limit }, func() {
					ui.Text("只显示前 200 个结果，输入关键词缩小范围").Style(style.FontSize(11), style.TextColor(p.muted))
				})
				ui.List(func() []eq.Meta {
					all := results.Get()
					return all[:min(limit, len(all))]
				}, func(m eq.Meta) string { return m.Path }, func(m eq.Meta, _ ui.ListRow) {
					row := ui.ButtonBase().Key("eq-autoeq-"+m.Path).Style(style.Width(450), style.Height(42), style.Padding(0, 10), style.Gap(8), style.Align(style.Center), style.Radius(8)).Label(m.Name)
					row.Children(func() {
						ui.Column().Style(style.Grow(1), style.Gap(1)).Children(func() {
							ui.Text(m.Name).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true))
							ui.Text(strings.TrimSpace(m.Source+" · "+m.Type)).Style(style.FontSize(10.5), style.TextColor(p.muted), style.SingleLine(true))
						})
						ui.Show(func() bool { d.view.Get(); return d.autoeqBusy == m.Path }, func() {
							ui.Text("载入中…").Style(style.FontSize(11), style.TextColor(p.accent))
						})
					})
					row.OnClick(func() {
						if d.autoeqBusy == "" {
							h.applyAutoEQ(m)
						}
					})
				}).Key("eq-autoeq-list").Style(style.Width(470), style.Height(340), style.Gap(2))
			}
		})
	})
}

func (h *Home) applyAutoEQ(m eq.Meta) {
	d := &h.eqUI
	_, auto := h.eqManagers()
	d.autoeqBusy, d.autoeqErr = m.Path, ""
	h.eqChanged()
	ctx := h.scope
	go func() {
		profile, err := auto.Profile(ctx, m)
		h.postResult(ctx, func() {
			d.autoeqBusy = ""
			if err != nil {
				d.autoeqErr = err.Error()
				h.eqChanged()
				return
			}
			s := &h.eqSettings
			bands := append([]float64(nil), profile.Bands...)
			if s.Type == eq.TypeISO15 {
				bands = eq.Interpolate(profile.Bands, eq.TypeISO10, eq.TypeISO15)
			}
			s.Bands = bands
			s.Preamp = profile.Preamp
			s.Preset = ""
			s.AutoEQPath = profile.Path
			s.AutoEQName = profile.Name
			if d.autoeqView != nil {
				d.autoeqView.Set(false)
			}
			h.eqChanged()
			h.host.ApplyEqualizer(h.eqSettings)
			h.host.Toast("已应用耳机校正：" + profile.Name)
		})
	}()
}

func (h *Home) drawEqSlider(key string, band int, label string) {
	c := ui.Current()
	const knob, track = 16, 4
	read := func() float64 {
		bands := h.eqState().Bands
		if band < len(bands) {
			return bands[band]
		}
		return 0
	}
	value := ui.NewSignal(read())
	ui.Watch(read, func(v, _ float64) { value.Set(v) })
	ui.Column().Style(style.Align(style.Center), style.Gap(3)).Children(func() {
		ui.Text(func() string { return fmt.Sprintf("%+.0f", value.Get()) }).
			Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
		s := ui.SliderBase(value, -12, 12, ui.SliderOptions{Orientation: ui.Vertical}).Key(key).
			Style(style.Width(knob+8), style.Height(84), style.Padding(knob/2, 0, knob/2, 0)).FocusRing(false).Label(label)
		s.OnChange(func() {
			if band < len(h.eqSettings.Bands) {
				h.eqSettings.Bands[band] = value.Get()
				h.eqApplyCustom()
			}
		})
		ui.Watch(value.Get, func(_, _ float64) { s.Repaint() })
		accent := h.pal.accent
		dark := c.Theme().Dark
		trackColor := style.RGBA(128, 128, 128, 0.25)
		knobColor := style.RGBA(255, 255, 255, 0.95)
		if dark {
			knobColor = style.RGBA(220, 220, 220, 0.95)
		}
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			v := float32((value.Get() + 12) / 24)
			top, foot := r.Y+knob/2, r.Y+r.H-knob/2
			x := r.X + (r.W-track)/2
			y := foot - (foot-top)*v
			p.Fill(ui.Rect{X: x, Y: top - track/2, W: track, H: foot - top + track}, trackColor, track/2)
			p.Fill(ui.Rect{X: x, Y: y, W: track, H: foot - y + track/2}, accent, track/2)
			k := ui.Rect{X: r.X + (r.W-knob)/2, Y: y - knob/2, W: knob, H: knob}
			p.Shadow(k, knob/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.2))
			fill := knobColor
			if p.Pressed() {
				fill = fill.Mix(style.RGB(0, 0, 0), 0.1)
			}
			p.Fill(k, fill, knob/2)
			p.Border(k, style.RGBA(0, 0, 0, 0.1), 0.5, knob/2)
		})
		ui.Text(label).Style(style.FontSize(11), style.SingleLine(true))
	})
}
