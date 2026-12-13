package app

import (
	"context"
	"time"

	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/musicbrowse"
	"github.com/NickBevers/iglo-home/internal/ui/musicqueue"
	"github.com/NickBevers/iglo-music/api"
)

func (m musicScreen) queue(ctx context.Context) (catalogPage, error) {
	state, err := m.client.State(ctx)
	if err != nil {
		return catalogPage{}, err
	}
	info := &musicqueue.Info{
		Count: len(state.Queue), Current: -1,
		Playing: state.State == api.Playing || state.State == api.Loading,
		Shuffle: state.Shuffle, Repeat: state.Repeat == api.RepeatAll || state.Repeat == api.RepeatOne,
		RepeatOne: state.Repeat == api.RepeatOne,
	}
	layout := &musicbrowse.Layout{Queue: info, HeaderSearch: true}
	page := catalogPage{title: "Queue", musicBrowse: layout, refresh: 3 * time.Second, entries: []catalogEntry{
		link("Now playing", "", m.nowPlaying),
		{row: browser.Row{Title: "Queue"}},
		link("Library", "", m.library),
	}}
	page.entries = append(page.entries, m.queueOptions()...)
	page.entries = append(page.entries, link("Search", "", searchPage(m.search)))
	layout.Nav = len(page.entries)
	if state.Track != nil && state.Index >= 0 && state.Index < len(state.Queue) {
		info.Current = layout.Nav + state.Index
	}
	if len(state.Queue) == 0 {
		page.notice = "Nothing in the queue."
		page.initialFocus = 1
		return page, nil
	}
	page.initialFocus = layout.Nav
	for i, track := range state.Queue {
		entry := link(track.Title, track.Artist, m.queueTrack(track, i))
		entry.row.Kind, entry.row.Summary = "Track", trackTime(track.Duration)
		page.entries = append(page.entries, m.cover(track.AlbumID, entry))
	}
	page.entries = append(page.entries, link("Clear queue", "", func(context.Context) (catalogPage, error) {
		return catalogPage{title: "Clear queue", entries: []catalogEntry{m.act("Confirm clear queue", m.client.Clear)}}, nil
	}))
	layout.Shelves = []musicbrowse.Shelf{{Start: layout.Nav, End: len(page.entries), Columns: 1}}
	return page, nil
}

func (m musicScreen) queueOptions() []catalogEntry {
	return []catalogEntry{
		m.act("Shuffle", func(ctx context.Context) error {
			state, err := m.client.State(ctx)
			if err != nil {
				return err
			}
			return m.client.Shuffle(ctx, !state.Shuffle)
		}),
		m.act("Repeat", func(ctx context.Context) error {
			state, err := m.client.State(ctx)
			if err != nil {
				return err
			}
			repeat := api.RepeatAll
			switch state.Repeat {
			case api.RepeatAll:
				repeat = api.RepeatOne
			case api.RepeatOne:
				repeat = api.RepeatOff
			}
			return m.client.Repeat(ctx, repeat)
		}),
	}
}
