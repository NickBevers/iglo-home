package app

import (
	"context"
	"time"

	"github.com/NickBevers/iglo-home/internal/ui/musicbrowse"
	"github.com/NickBevers/iglo-home/internal/ui/musicqueue"
	"github.com/NickBevers/iglo-music/api"
)

func (m musicScreen) queueLink() catalogEntry {
	entry := link("Queue", "", m.queue)
	entry.drawer = true
	return entry
}

func queueActions(title, artist string) catalogPage {
	return catalogPage{title: title, musicBrowse: &musicbrowse.Layout{Queue: &musicqueue.Info{
		Actions: true, Current: -1, Artist: artist,
	}}}
}

func queueRows(start, end int) []musicbrowse.Shelf {
	return []musicbrowse.Shelf{{Start: start, End: end, Columns: 1}}
}

func (p catalogPage) inQueue() bool {
	return p.musicBrowse != nil && p.musicBrowse.Queue != nil
}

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
	layout := &musicbrowse.Layout{Queue: info}
	page := catalogPage{title: "Queue", musicBrowse: layout, refresh: 3 * time.Second, entries: m.queueOptions()}
	layout.Nav = len(page.entries)
	if state.Track != nil && state.Index >= 0 && state.Index < len(state.Queue) {
		info.Current = layout.Nav + state.Index
	}
	if len(state.Queue) == 0 {
		page.notice = "Nothing in the queue."
		page.initialFocus = 0
		return page, nil
	}
	page.initialFocus = max(layout.Nav, info.Current)
	for i, track := range state.Queue {
		entry := link(track.Title, track.Artist, m.queueTrack(track, i))
		entry.row.Kind, entry.row.Summary = "Track", trackTime(track.Duration)
		page.entries = append(page.entries, m.cover(track.AlbumID, entry))
	}
	page.entries = append(page.entries, link("Clear queue", "", func(context.Context) (catalogPage, error) {
		confirm := queueActions("Clear queue", "Remove all tracks from this queue?")
		confirm.entries = []catalogEntry{m.act("Confirm clear queue", m.client.Clear)}
		confirm.musicBrowse.Shelves = queueRows(0, 1)
		return confirm, nil
	}))
	layout.Shelves = queueRows(layout.Nav, len(page.entries))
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
