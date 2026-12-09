package qqmusic

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/waygu-music-plugin/sdk/pluginapi"
)

func artworkColors(art pluginapi.DecodedArtwork) (deep, rich, glow style.Color, ready bool) {
	if art == nil || art.Failed() {
		return style.Color{}, style.Color{}, style.Color{}, false
	}
	hue, sat := 356.0, 0.74
	tint := art.Tint()
	if h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255); s > 0.15 {
		hue, sat = h, min(max(s*1.2, 0.5), 0.78)
	}
	return hsvColor(hue, sat, 0.24), hsvColor(math.Mod(hue+16, 360), sat*0.9, 0.5), hsvColor(math.Mod(hue+32, 360), sat*0.55, 1), true
}
