package qqmusic

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (h *Home) platformTrackSkeleton(view TrackView) {
	s := pageShimmer()
	h.platformTrackSkeletonOptions(s, true, view.ShowAlbum, func() {
		if view.HeaderSkeleton != nil {
			view.HeaderSkeleton()
		} else if view.Header != nil {
			h.playlistHeaderSkeleton(s)
		} else {
			platformHeadingSkeleton(s, view.Sub != "")
		}
	})
}

func (h *Home) platformTrackSkeletonOptions(s shimmer, covers, showAlbum bool, header func()) {
	c := ui.Current()

	height := c.Size().Get().Height
	wide := func() bool { return c.Size().Get().Width-sidebarWidth > 820 }
	top, bottom := h.insets()
	h.setEdges(false, true)

	ui.Column().Key("skeleton").Style(style.Grow(1), style.Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12)).Children(func() {
		header()
		for i := range max(8, int(height/54)) {

			h.platformTrackRowSkeleton(s, i, wide, covers, showAlbum)
		}
	})
}

func (h *Home) platformTrackRowSkeleton(s shimmer, i int, wide func() bool, covers, showAlbum bool) {
	ui.Row().Style(style.Height(54), style.NoShrink(true), style.Padding(0, 12, 0, 12), style.Gap(14), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Width(26), style.Align(style.Center), style.Justify(style.Center)).Children(func() { s.text(13, 1.3).Style(style.Width(12)) })
		if covers {
			s.bone(6).Style(style.Width(38), style.Height(38))
		}
		ui.Column().Style(style.Grow(3), style.Basis(0), style.MinWidth(0), style.Gap(3)).Children(func() {

			s.text(14, 1.3).Style(style.Width(style.Percent(boneWidth(i) * 0.8)))

			s.text(12.5, 1.3).Style(style.Width(style.Percent(boneWidth(i+5) * 0.55)))
		})
		ui.Show(func() bool { return showAlbum && wide() }, func() {
			ui.Box().Style(style.Grow(2), style.Basis(0), style.MinWidth(0)).Children(func() {

				s.text(12.5, 1.3).Style(style.Width(style.Percent(boneWidth(i+3) * 0.8)))
			})
		})
		ui.Box().Style(style.Width(32), style.Height(32))
		ui.Row().Style(style.Width(44), style.Justify(style.End)).Children(func() { s.text(12.5, 1.3).Style(style.Width(30)) })
	})
}

func platformHeadingSkeleton(s shimmer, sub bool) {
	ui.Column().Style(style.Gap(4), style.Margin(0, 0, 18, 0)).Children(func() {
		if sub {
			s.text(12, 1.3).Style(style.Width(52))
		}
		s.text(30, 1.2).Style(style.Width(style.Percent(36)))
	})
}

func platformSectionSkeleton(s shimmer) {
	s.text(19, 1.3).Style(style.Width(76), style.Margin(34, 0, 14, 0))
}

func (h *Home) platformCardSkeleton(s shimmer, i int, meta bool) {
	ui.Column().Style(style.Gap(10), style.Align(style.Stretch)).Children(func() {
		s.bone(10).Style(style.AspectRatio(1))
		ui.Column().Style(style.Gap(0)).Children(func() {
			s.text(13, 1.35).Style(style.Width(style.Percent(92)))

			s.text(13, 1.35).Style(style.Width(style.Percent(boneWidth(i))))
		})
		if meta {
			s.text(12, 1.3).Style(style.Width(style.Percent(40)), style.Margin(-6, 0, 0, 0))
		}
	})
}

func (h *Home) platformCardsSkeleton(view CardView) {
	s := pageShimmer()
	cols, _ := h.cardWidth()
	top, bottom := h.insets()
	h.setEdges(false, true)

	ui.ScrollView().Key("platform-cards-loading").Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		if view.HeaderSkeleton != nil {
			view.HeaderSkeleton()
		} else {
			ui.Column().Style(style.Gap(4), style.Margin(0, 0, 18, 0)).Children(func() {
				s.text(30, 1.2).Style(style.Width(style.Percent(36)))
				if view.Sub != "" {
					s.text(12, 1.3).Style(style.Width(72))
				}
				s.text(13, 1.3).Style(style.Width(52))
			})
			if len(view.Sort) > 0 {
				ui.Row().Style(style.Margin(-6, 0, 18, 0), style.Align(style.Center), style.Gap(10)).Children(func() {
					s.text(12, 1.3).Style(style.Width(24))
					width := float32(0)
					for _, choice := range view.Sort {
						width = max(width, float32(len([]rune(choice.Label)))*13+26)
					}

					s.bone(6).Style(style.Height(24), style.Width(width*float32(len(view.Sort))+4))
				})
			}
		}

		ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
			for i := range cols * 2 {

				h.platformCardSkeleton(s, i, view.Meta)
			}
		})
	})
}

func (h *Home) platformSearchSkeleton() {
	s := pageShimmer()
	h.platformTrackSkeletonOptions(s, true, true, func() {
		platformHeadingSkeleton(s, true)
		h.platformSearchCardStripSkeleton(s)
		h.platformSearchCardStripSkeleton(s)
		platformSectionSkeleton(s)
	})
}

func (h *Home) platformSearchCardStripSkeleton(s shimmer) {
	cols := h.columns(168)
	ui.Row().Style(style.Align(style.Center), style.Margin(34, 0, 14, 0)).Children(func() {
		s.text(19, 1.3).Style(style.Width(40))
		ui.Box().Style(style.Grow(1))
		s.text(12.5, 1.3).Style(style.Width(48))
	})
	ui.Row().Style(style.Gap(20)).Children(func() {

		for i := range cols {
			ui.Box().Key(i).Style(style.Width(168)).Children(func() {
				h.platformCardSkeleton(s, i, false)
			})
		}
	})
}

func (h *Home) playlistHeaderSkeleton(s shimmer) {
	ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {
		s.bone(14).Style(style.Width(212), style.Height(212))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			s.text(12, 1.3).Style(style.Width(36))
			s.text(30, 1.2).Style(style.Width(style.Percent(48)))
			s.text(13, 1.3).Style(style.Width(180))
			ui.Column().Style(style.Margin(2, 0, 0, 0)).Children(func() {
				s.text(12.5, 1.45).Style(style.Width(style.Percent(78)))
				s.text(12.5, 1.45).Style(style.Width(style.Percent(52)))
			})
			ui.Row().Style(style.Gap(10), style.Margin(10, 0, 0, 0)).Children(func() {
				s.bone(18).Style(style.Width(92), style.Height(36))
				s.bone(18).Style(style.Width(120), style.Height(36))
			})
		})
	})
}

var boneWidths = [...]float32{62, 44, 78, 53, 70, 38, 66, 49, 82, 57, 41, 73}

func boneWidth(i int) float32 { return boneWidths[i%len(boneWidths)] }
