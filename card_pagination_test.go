package qqmusic

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/plugintest"
)

// The album list footer can request another page of liked or purchased albums.
func TestAlbumCardsLoadMore(t *testing.T) {
	h := NewHome(NewState(), plugintest.NewHost(ID))
	loads := 0
	tt := ui.NewTester(func() {
		h.pal = paletteFor(ui.Current().Theme())
		h.renderCards(staticCards([]pluginapi.Playlist{{ID: 1, Name: "Album"}}), CardView{
			Title: "Albums", NoPlay: true,
			Footer: func() { h.moreFooter(true, false, func() { loads++ }) },
		})
	}, 1200, 800)
	if err := tt.Click("加载更多"); err != nil || loads != 1 {
		t.Fatalf("album footer did not load another page: calls=%d, err=%v", loads, err)
	}
}
