package qqmusic

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/sdk/pluginapi"
)

type listTestHost struct {
	Host
	cover *ui.Signal[*ui.Bitmap]
}

func (h *listTestHost) ArtworkView(string, int) func() *ui.Bitmap { return h.cover.Get }
func (h *listTestHost) Player() PlayerPort                        { return nil }
func (h *listTestHost) Playback() pluginapi.PlaybackControls      { return nil }

// A detail page accepts song clicks once the hero that gates its content is ready.
func TestQQHeroLoadingGatesSongClicks(t *testing.T) {
	host := &listTestHost{cover: ui.NewSignal[*ui.Bitmap](nil)}
	home := NewHome(NewState(), host)
	songs := staticTracks([]pluginapi.Track{{ID: 1, Name: "Sample song"}})
	played := 0
	view := TrackView{Cover: "sample-cover", OnPlay: func(int) { played++ }}
	tt := ui.NewTester(func() { home.renderTracks(songs, view) }, 1200, 800)
	_ = tt.Click("Sample song")
	if played != 0 {
		t.Fatal("the user could start the song while the page was loading")
	}
	host.cover.Set(&ui.Bitmap{})
	tt.Frame()
	if err := tt.Click("Sample song"); err != nil {
		t.Fatal(err)
	}
	if played != 1 {
		t.Fatalf("after loading, clicks started the song %d times", played)
	}
}

// A failed first page can be retried from the QQ track list.
func TestQQTrackListRetriesFailedPage(t *testing.T) {
	home := NewHome(NewState(), &listTestHost{})
	songs := staticTracks(nil)
	songs.Failed = func() bool { return true }
	retries := 0
	songs.Retry = func() { retries++ }
	tt := ui.NewTester(func() { home.renderTracks(songs, TrackView{}) }, 1200, 800)
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	if retries != 1 {
		t.Fatalf("retry clicked once, loads restarted %d times", retries)
	}
}
