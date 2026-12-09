package qqmusic

import (
	"context"
	"fmt"
	"image"
	"maps"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	backend "github.com/waygu-music-plugin/qqmusic/internal/client"
	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/plugintest"
)

type artworkLifetimeHost struct {
	*plugintest.Host
	bitmap       *ui.Bitmap
	posts        chan func()
	mounts, live map[string]int
}

func (h *artworkLifetimeHost) Post(fn func()) { h.posts <- fn }

func (h *artworkLifetimeHost) ArtworkView(url string, _ int) func() *ui.Bitmap {
	if url != "" {
		h.mounts[url]++
		h.live[url]++
		ui.OnCleanup(func() {
			if h.live[url]--; h.live[url] == 0 {
				delete(h.live, url)
			}
		})
	}
	return func() *ui.Bitmap { return h.bitmap }
}

func newArtworkLifetimeHome(t *testing.T) (*Home, *artworkLifetimeHost) {
	t.Helper()
	host := &artworkLifetimeHost{
		Host:   plugintest.NewHost(pluginapi.ID(Source)),
		bitmap: ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 2, 2))),
		posts:  make(chan func(), 8),
		mounts: map[string]int{}, live: map[string]int{},
	}
	h := NewHome(NewState(), host)
	h.booted, h.homeLoading, h.scope = true, false, t.Context()
	return h, host
}

// Cutting to the next song used to discard all covers in the wall even when the same tiles stayed in view.
func TestWallKeepsVisibleCoversWhenSkipping(t *testing.T) {
	h, host := newArtworkLifetimeHome(t)
	queue := make([]pluginapi.Track, 300)
	for i := range queue {
		queue[i] = pluginapi.Track{ID: int64(i + 1), Name: fmt.Sprintf("Song %d", i+1), Duration: 90_000,
			Album: pluginapi.Album{PicURL: fmt.Sprintf("cover-%d", i+1)}}
	}
	host.Engine.Cue(queue)
	h.setNowPlaying(true)
	h.choosePane(paneWall)
	tt := ui.NewTester(h.mainWindow, 1180, 780)
	defer tt.Close()
	tt.Advance(time.Second)
	visible := maps.Clone(host.live)
	mounts := maps.Clone(host.mounts)
	if len(visible) < 2 || visible[queue[1].Album.PicURL] != 1 {
		t.Fatal("the adjacent song is not on the wall")
	}
	if err := tt.Click("下一首"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := host.Engine.Current().ID; got != queue[1].ID {
		t.Fatalf("current song = %d, want %d", got, queue[1].ID)
	}
	if !maps.Equal(host.live, visible) || !maps.Equal(host.mounts, mounts) {
		t.Fatal("skipping remounted the wall without moving its viewport")
	}

	// Cross the first row's entry threshold, then reverse just past it.
	p := ui.Point{X: 700, Y: 520}
	tt.Scroll(p, 0, 120)
	tt.Advance(time.Second)
	mounts = maps.Clone(host.mounts)
	withBoundaryRow := maps.Clone(host.live)
	if len(withBoundaryRow) <= len(visible) {
		t.Fatal("scrolling did not bring a new row into the viewport")
	}
	tt.Scroll(p, 0, -10)
	tt.Scroll(p, 0, 10)
	tt.Advance(time.Second)
	if !maps.Equal(host.mounts, mounts) {
		t.Fatal("a small reversal remounted an already loaded row")
	}
	tt.Scroll(p, 0, -120)
	tt.Advance(time.Second)
	if !maps.Equal(host.live, visible) {
		t.Fatal("scrolling back left distant tiles mounted")
	}

	h.choosePane(paneLyrics)
	tt.Advance(time.Second)
	// The library is hidden and lyrics uses player artwork, not list subscriptions.
	if len(host.live) != 0 {
		t.Fatalf("%d cover subscriptions survived leaving the wall", len(host.live))
	}
}

// Refreshing personalized songs and applying a late library result used to remount unrelated recommendation covers.
func TestHomeKeepsCoversWhenShelvesAndLibraryUpdate(t *testing.T) {
	h, host := newArtworkLifetimeHome(t)
	h.state.SetProfile(&backend.Profile{UserID: 1, Nickname: "Listener"})
	h.featured = []pluginapi.Playlist{{ID: 1, Name: "Featured", CoverURL: "featured-cover"}}
	h.rec = []pluginapi.Playlist{{ID: 2, Name: "For you", CoverURL: "recommended-cover"}}
	h.shelves = []backend.SongShelf{{Title: "Initial shelf"}}
	release := make(chan struct{})
	previous := loadRecommendedSongShelves
	loadRecommendedSongShelves = func(ctx context.Context) ([]backend.SongShelf, error) {
		select {
		case <-release:
			return []backend.SongShelf{{Title: "Replacement shelf"}}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	defer func() { loadRecommendedSongShelves = previous }()
	tt := ui.NewTester(h.mainWindow, 1180, 780)
	defer tt.Close()
	tt.Advance(time.Second)
	before := maps.Clone(host.mounts)
	for _, key := range []string{"featured-cover", "recommended-cover"} {
		if before[key] == 0 {
			t.Fatalf("recommendation fixture did not mount %s", key)
		}
	}
	if err := tt.Click("换一批"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !h.shelfLoading.Peek() {
		t.Fatal("the refresh button did not start a request")
	}
	close(release)
	select {
	case fn := <-host.posts:
		fn()
	case <-t.Context().Done():
		t.Fatal("the result was not posted")
	case <-time.After(5 * time.Second):
		t.Fatal("the result was not posted")
	}
	tt.Advance(time.Second)
	if len(h.shelves) != 1 || h.shelves[0].Title != "Replacement shelf" || h.shelfLoading.Peek() {
		t.Fatal("the new shelf was not published")
	}
	h.likedAlbumsLoaded = true
	h.refreshAccount()
	h.refreshPage()
	tt.Advance(time.Second)
	for _, key := range []string{"featured-cover", "recommended-cover"} {
		if got := host.mounts[key]; got != before[key] {
			t.Fatalf("%s mounted %d times, want %d", key, got, before[key])
		}
	}
}
