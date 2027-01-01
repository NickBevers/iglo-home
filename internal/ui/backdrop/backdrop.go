// Package backdrop is the igloo scene and the top bar of a page of Films and
// series or Music that has no scene of its own.
package backdrop

import (
	"image"
	"image/color"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

// Page holds what such a page needs. A screen embeds it.
type Page struct {
	Hero  hero.Type
	scene gamescene.Follower
	// Clock and Animated are what the screen around the page knows.
	Clock    func() time.Time
	Animated func() bool
}

// New takes the stills from outside, so that the pages share them.
func New(stills *gamescene.Stills) (Page, error) {
	shared, err := hero.New()
	if err != nil {
		return Page{}, err
	}
	return Page{Hero: shared, scene: gamescene.Follower{Stage: gamescene.NewStage(stills)},
		Clock: time.Now, Animated: func() bool { return false }}, nil
}

func look() gamescene.Look { return gamescene.LookOf(gamescene.Igloo, gamescene.Grid) }

// Accent is the accent of the plain igloo.
func Accent() color.RGBA { return color.RGBA(look().Palette[theme.GameAccent]) }

// Open paints the scene, the path and the clock. Nothing moves behind the
// header and the covered areas.
func (p *Page) Open(dst *image.RGBA, covered []image.Rectangle, path ...string) {
	p.scene.Follow(look(), p.Clock(), p.Animated())
	p.scene.Stage.Layout(theme.HintTop, append(covered, image.Rect(0, 0, theme.Width, theme.HeaderBaseline+theme.HeaderSpacing)))
	p.scene.Stage.Paint(dst, dst.Rect)
	topbar.WriteLocation(dst, p.Hero.Regular, path...)
	topbar.WriteClock(dst, p.Hero.Regular, p.Clock())
}

// Clear puts the scene back behind a part of the page.
func (p *Page) Clear(dst *image.RGBA, area image.Rectangle) { p.scene.Stage.Paint(dst, area) }

// DrawTime replaces the clock.
func (p *Page) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	area := topbar.ClockBounds()
	p.Clear(dst, area)
	topbar.WriteClock(dst, p.Hero.Regular, now)
	return area
}

// Waiting says that the scene is not on screen as it should be yet.
func (p *Page) Waiting() bool { return p.scene.Waiting() }

// Advance draws the next frame of the scene. When page is true the page has to
// be drawn again in full.
func (p *Page) Advance(dst *image.RGBA, now time.Time) (regions []image.Rectangle, page bool) {
	return p.scene.Advance(dst, now)
}
