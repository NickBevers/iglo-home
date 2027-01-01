package gamescene

import (
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
)

// Follower lets the scene of a stage follow the selection of a page. With
// animation the stage changes between two looks on its own. Without it a new
// scene is painted beside the page and shows once the selection rests.
type Follower struct {
	Stage             *Stage
	want, shown       Look
	since             time.Time
	started, animated bool
}

// Wanted is the look of the selection.
func (f *Follower) Wanted() Look { return f.want }

// Follow names the look of the selection. The caller paints after it.
func (f *Follower) Follow(look Look, now time.Time, animated bool) {
	// The first scene comes from the loader, and a switched setting only from
	// the settings, so painting at once holds up no key.
	if animated || f.animated || !f.started {
		f.Stage.Select(look, now, animated)
		f.want, f.shown = look, look
	}
	f.started, f.animated = true, animated
	if look != f.want {
		f.want, f.since = look, now
		f.Stage.Stills.Request(look)
	}
}

// Replace is for a page that takes the place of another. A painted scene goes up
// at once. Any other follows later, unless the stage was used for something else.
func (f *Follower) Replace(look Look, now time.Time, lent bool) {
	if f.started && f.Stage.Stills.Ready(look) != nil {
		f.Stage.Cut(look, now)
		f.want, f.shown = look, look
	} else if lent {
		f.shown = f.Stage.Look()
	}
}

// Waiting says that the scene does not show the selection yet.
func (f *Follower) Waiting() bool { return f.want != f.shown || f.animated && f.Stage.Waiting() }

// Advance draws the next frame of what moves. The regions are valid until the
// next call. When page is true a new scene begins and the page has to be drawn
// again in full.
func (f *Follower) Advance(dst *image.RGBA, now time.Time) (regions []image.Rectangle, page bool) {
	if f.animated {
		return f.Stage.Tick(dst, now)
	}
	if !f.Waiting() {
		return nil, false
	}
	rested := now.Sub(f.since)
	if rested < 0 {
		f.since = now
	}
	if rested < theme.GameRest {
		return nil, false
	}
	if f.Stage.Stills.Ready(f.want) == nil {
		f.Stage.Stills.Request(f.want)
		return nil, false
	}
	f.Stage.Select(f.want, now, false)
	f.shown = f.want
	return nil, true
}
