package qqmusic

import (
	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/pluginapi/paging"
)

// trackList exposes static or paged results to the local track view.
type trackList struct {
	pager  *paging.Pager[pluginapi.Track]
	Total  func() int
	Len    func() int
	At     func(int) *pluginapi.Track
	Retry  func()
	Failed func() bool
}

func (l *trackList) viewStatus() paging.ViewStatus {
	if l.pager != nil {
		return l.pager.ViewStatus()
	}
	return paging.ViewStatus{Total: l.Len(), Failed: l.Failed != nil && l.Failed()}
}

func (l *trackList) watchPage(i int) func() uint64 {
	if l.pager != nil {
		return l.pager.WatchPage(i)
	}
	return func() uint64 { return 0 }
}

func (l *trackList) peek(i int) *pluginapi.Track {
	if l.pager != nil {
		return l.pager.Peek(i)
	}
	return l.At(i)
}
