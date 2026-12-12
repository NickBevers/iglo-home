package app

import (
	"context"
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/video"
)

type FilmsFallback struct {
	Provider         video.Provider
	Languages        video.Languages
	LibraryLanguages map[string]video.Languages
}

type fallbackSource interface {
	video.Catalog
	CheckPlayable(ctx context.Context, id, revision string) error
	WatchMarker(id string) func(context.Context) error
}

type fallbackCatalog interface {
	video.Catalog
	Match(ctx context.Context, item, series video.Item) (video.Item, error)
}

type fallbackTitle struct {
	client fallbackCatalog
	item   video.Item
}

func (f *films) findFallback(ctx context.Context, source fallbackSource, item video.Item) *fallbackTitle {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	client, err := f.Fallback.Provider.Catalog(ctx)
	if err != nil {
		return nil
	}
	matcher, ok := client.(fallbackCatalog)
	if !ok {
		return nil
	}
	var series video.Item
	if item.Kind == video.Episode {
		series.Title = item.SeriesTitle
		if item.SeriesID != "" {
			if details, err := source.Item(ctx, item.SeriesID); err == nil && details.Kind == video.Series {
				series.ProviderIDs = details.ProviderIDs
				if details.Title != "" {
					series.Title = details.Title
				}
			}
		}
	}
	match, err := matcher.Match(ctx, item, series)
	if err != nil || match.ID == "" {
		return nil
	}
	return &fallbackTitle{client: matcher, item: match}
}

func (f *films) playFallback(ctx context.Context, source fallbackSource, item video.Item, title *fallbackTitle, resume bool, art image.Image, actions <-chan input.Action) error {
	settings := f.Fallback
	languages, err := f.resolvePlaybackLanguages(ctx, title.client, title.item, settings.Languages, settings.LibraryLanguages)
	if err != nil {
		return err
	}
	var offset time.Duration
	if resume && title.item.Resume >= time.Second {
		offset = title.item.Resume
	}
	var watch *fallbackWatch
	if !item.Watched {
		watch = &fallbackWatch{mark: source.WatchMarker(item.ID)}
	}
	duration := title.item.Duration
	if duration <= 0 {
		duration = item.Duration
	}
	return f.playTitle(ctx, item, offset, art, actions, true, func(ctx context.Context) (video.Playback, error) {
		playback, err := title.client.Prepare(ctx, title.item.ID, languages)
		if err != nil {
			return nil, err
		}
		if watch == nil {
			return playback, nil
		}
		return &fallbackPlayback{Playback: playback, watch: watch, duration: duration}, nil
	})
}

type fallbackWatch struct {
	mark      func(context.Context) error
	qualified bool
}

// fallbackPlayback leaves the session with Jellyfin and sends a manual
// watched write to Iglo Video after playback qualifies.
type fallbackPlayback struct {
	video.Playback
	watch    *fallbackWatch
	duration time.Duration
	position time.Duration
	above    time.Duration
	started  bool
	paused   bool
}

func (p *fallbackPlayback) Report(ctx context.Context, report video.Report) error {
	err := p.Playback.Report(ctx, report)
	if p.watch.mark == nil {
		return err
	}
	p.track(report)
	if p.watch.qualified {
		markCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		if p.watch.mark(markCtx) == nil {
			p.watch.mark = nil
		}
	}
	return err
}

// The watched rule mirrors Iglo Video v1 in docs/video/api-v1.md,
// checked on 2026-12-11. A start or seek sets a new baseline.
func (p *fallbackPlayback) track(report video.Report) {
	if report.Kind == video.Start {
		p.started = true
	}
	if !p.started {
		return
	}
	position := p.Logical(report.Position)
	if p.duration > 0 {
		position = min(position, p.duration)
	}
	if report.Kind == video.Start || report.Kind == video.Seek || position < p.position {
		p.above = 0
	}
	if report.Kind == video.Stop && report.Outcome == video.Ended {
		p.watch.qualified = true
	}
	sample := report.Kind == video.Progress || report.Kind == video.Pause ||
		(report.Kind == video.Stop && report.Outcome != video.Failed)
	if sample && p.duration > 0 && !p.paused && (!report.Paused || report.Kind != video.Progress) && position > p.position {
		threshold := p.duration - p.duration/10
		if position >= threshold {
			p.above += position - max(p.position, threshold)
			p.watch.qualified = p.watch.qualified || p.position < threshold || p.above >= 30*time.Second
		}
	}
	p.position, p.paused = position, report.Paused
}
