// Package filmpage draws what the pages of a film, an episode and a series
// share: the picture behind them, the top bar, the title and the buttons.
package filmpage

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artcolors"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

// Canvas keeps the background of a page. A backdrop stands still. Without one
// the igloo scene takes the colours of the poster, and it moves.
type Canvas struct {
	Type    hero.Type
	stencil gamescene.Stencil
	stage   *gamescene.Stage

	picture  *image.RGBA // the faded backdrop, above the part that is all ink
	poster   image.Image
	accent   color.RGBA
	look     gamescene.Look
	animated bool
	shelf    int
	covered  []image.Rectangle
	page     string // the one that was shown last
	// Calm says that nothing may move now, so that nothing fades either.
	Calm func() bool
}

// New takes the stills that other pages use too.
func New(stills *gamescene.Stills) (*Canvas, error) {
	shared, err := hero.New()
	if err != nil {
		return nil, err
	}
	return &Canvas{Type: shared, stage: gamescene.NewStage(stills)}, nil
}

// Show picks the background of a page: the picture that Fade made of the
// backdrop, or without one the scene in the colours of the poster. Nothing of
// the scene moves below shelf or in the covered areas. It is true when the page
// has to be drawn in full. A new background of the page that is on dst fades in.
func (c *Canvas) Show(dst *image.RGBA, page string, backdrop *image.RGBA, poster image.Image, shelf int, covered []image.Rectangle, now time.Time, animated bool) bool {
	full, fading := c.shelf != shelf || !slices.Equal(c.covered, covered), c.Fading()
	if full {
		c.shelf, c.covered = shelf, append(c.covered[:0], covered...)
		c.stage.Layout(shelf, covered)
	}
	if c.accent.A == 0 || backdrop != c.picture || poster != c.poster {
		picture, accent, look := c.picture, c.accent, c.look
		c.picture, c.poster = backdrop, poster
		art := poster
		if backdrop != nil {
			art = backdrop
		}
		c.look = gamescene.LookOf(gamescene.Igloo, gamescene.Page)
		c.accent = color.RGBA(c.look.Palette[theme.GameAccent])
		if hues, ok := artcolors.Of(art); ok {
			scene := gamescene.Igloo.Scene()
			c.look.Palette = artcolors.Recolor(scene, hues)
			c.accent = leading(scene, hues)
			c.look.Palette[theme.GameAccent] = color.NRGBA(c.accent)
		}
		changed := picture != c.picture || c.picture == nil && look != c.look
		full = full || changed || accent != c.accent
		// A backdrop that goes away leaves at once. It comes back when the page
		// loaded it again.
		if changed && accent.A != 0 && page == c.page && (backdrop != nil || picture == nil) {
			c.stage.Fade(dst, c.look, now, animated && !c.calm(), c.picture == nil, func(into *image.RGBA) { c.paint(into, into.Rect, picture) })
		} else if changed && fading {
			c.stage.Cut(c.look, now)
		}
	}
	c.page = page
	c.animated = animated
	if c.picture == nil {
		if !c.stage.Changing() || c.stage.Look() != c.look {
			c.stage.Cut(c.look, now)
		}
		c.stage.Select(c.look, now, animated)
	}
	if c.Fading() && (!animated || c.calm()) {
		c.stage.Cut(c.look, now)
	}
	// A fade that stops leaves a mix on the screen.
	return full || fading && !c.Fading()
}

// leading is the accent in the main hue of the art. The scene gives its accent
// to the second hue, which can be far from what a large picture shows.
func leading(scene theme.GameScene, hues artcolors.Hues) color.RGBA {
	scene.Main = theme.GameAccent
	scene.Light &^= 1 << theme.GameAccent
	return color.RGBA(artcolors.Recolor(scene, hues)[theme.GameAccent])
}

func (c *Canvas) calm() bool { return c.Calm != nil && c.Calm() }

// Release gives the memory of the picture back.
func (c *Canvas) Release() { c.poster, c.picture, c.accent = nil, nil, color.RGBA{} }

// Accent is the colour of the artwork, light enough to read on dark.
func (c *Canvas) Accent() color.RGBA { return c.accent }

// Moving says that Advance has frames to draw.
func (c *Canvas) Moving() bool {
	return c.Fading() || c.animated && c.picture == nil && c.accent.A != 0
}

// Fading says that the background is on its way to a new one.
func (c *Canvas) Fading() bool { return c.stage.Changing() }

// Advance draws the next frame of what moves. When page is true the page has to
// be drawn again in full.
func (c *Canvas) Advance(dst *image.RGBA, now time.Time) (regions []image.Rectangle, page bool) {
	if !c.Moving() {
		return nil, false
	}
	return c.stage.Tick(dst, now)
}

// Paint puts the background under a page, or under a part of it.
func (c *Canvas) Paint(dst *image.RGBA, area image.Rectangle) {
	if c.picture == nil {
		c.stage.Paint(dst, area)
		return
	}
	c.paint(dst, area, c.picture)
	c.stage.Painted(dst, area)
}

// paint draws the picture, or without one the scene.
func (c *Canvas) paint(dst *image.RGBA, area image.Rectangle, picture *image.RGBA) {
	if picture == nil {
		c.stage.Paint(dst, area)
		return
	}
	area = area.Intersect(dst.Rect)
	if top := area.Intersect(picture.Rect); !top.Empty() {
		draw.Draw(dst, top, picture, top.Min, draw.Src)
	}
	area.Min.Y = max(area.Min.Y, picture.Rect.Max.Y)
	paint.Fill(dst, area, theme.EventInk)
}

// Veil says between which rows a backdrop fades into ink at the bottom.
type Veil struct{ From, End int }

// Fade is the backdrop as it fills the screen, dark where the text is. The rows
// under the veil are all ink, so the picture leaves them out. It scales straight
// into the picture and gives nil when ctx ends. It can run beside the page.
func Fade(ctx context.Context, backdrop image.Image, veil Veil) *image.RGBA {
	into := image.NewRGBA(image.Rect(0, 0, theme.Width, veil.End))
	artwork.FillClipped(into, image.Rect(0, 0, theme.Width, theme.Height), backdrop)
	// Parts of 256 of the art that stay.
	var across [theme.Width]int
	for x := range across {
		fx, dark := float64(x)/theme.Width, 1.0
		for i := 1; i < len(theme.EventVeil); i++ {
			a, b := theme.EventVeil[i-1], theme.EventVeil[i]
			if fx >= a.At && fx < b.At {
				dark = a.Dark + (b.Dark-a.Dark)*(fx-a.At)/(b.At-a.At)
			} else if fx >= b.At {
				dark = b.Dark
			}
		}
		across[x] = int(256 * (1 - dark))
	}
	ink := [3]int{int(theme.EventInk.R), int(theme.EventInk.G), int(theme.EventInk.B)}
	for y := range veil.End {
		if ctx.Err() != nil {
			return nil
		}
		bottom := min(1, max(0, float64(y-veil.From)/float64(veil.End-1-veil.From)))
		top := min(1, max(0, (theme.FilmVeilTop-float64(y)/theme.Height)/theme.FilmVeilTop*theme.FilmVeilDark))
		down := int(256 * (1 - bottom) * (1 - top))
		row := into.Pix[y*into.Stride:][:4*theme.Width]
		for x, stays := range across {
			part := stays * down >> 8
			pixel := row[4*x : 4*x+4]
			for i, base := range ink {
				pixel[i] = uint8(base + (int(pixel[i])-base)*part>>8)
			}
			pixel[3] = 255
		}
	}
	return into
}

// HeaderButton says which button of the header has the keys, if any.
type HeaderButton uint8

const (
	NoButton HeaderButton = iota
	AtSettings
	AtHome
)

// HeaderArea is what Header paints on.
func HeaderArea() image.Rectangle {
	return image.Rect(theme.Left, theme.SafeY, theme.Right, theme.HeaderBaseline+theme.HeaderSpacing)
}

// Header writes where you are, and the date and time. The last page is cut to
// what fits. A long way there loses the page before it.
func (c *Canvas) Header(dst *image.RGBA, pages []string, now time.Time) {
	fonts := c.Type.Regular
	room := topbar.SectionTimeBounds().Min.X - theme.GamePageHeadGap - theme.Left
	pages = slices.Clone(pages)
	last := len(pages) - 1
	for last > 1 && room-topbar.LocationWidth(fonts, pages[:last]...) < fonts.Width(theme.HeaderSize, pages[last]) {
		pages = slices.Delete(pages, last-1, last)
		last--
	}
	pages[last] = hero.Fit(fonts, theme.HeaderSize, room-topbar.LocationWidth(fonts, pages[:last]...), pages[last])
	topbar.WriteLocation(dst, fonts, pages...)
	topbar.WriteSectionTime(dst, fonts, now)
}

// DrawTime replaces the date and the time.
func (c *Canvas) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	area := topbar.SectionTimeBounds()
	c.Paint(dst, area)
	topbar.WriteSectionTime(dst, c.Type.Regular, now)
	return area
}

// Meta writes the line above a title. The first part gives way when the line is
// too long.
func (c *Canvas) Meta(dst *image.RGBA, baseline int, parts []string) {
	const gap = "   "
	parts = slices.Clone(parts)
	for i := range parts {
		parts[i] = strings.ToUpper(parts[i])
	}
	label := strings.Join(parts, gap)
	if over := c.Type.MetaWidth(label) - theme.EventTextWidth; over > 0 && len(parts) > 0 {
		first := []rune(parts[0])
		for over > 0 && len(first) > 0 {
			first = first[:len(first)-1]
			parts[0] = strings.TrimSpace(string(first)) + "…"
			label = strings.Join(parts, gap)
			over = c.Type.MetaWidth(label) - theme.EventTextWidth
		}
	}
	c.Type.Meta(dst, image.Pt(theme.Left, baseline), c.accent, label)
}

// Button draws a button with its arrow and gives its area.
func (c *Canvas) Button(dst *image.RGBA, at image.Point, focused bool, label string) image.Rectangle {
	area, middle, ink := c.Type.Button(dst, at, c.accent, focused, label)
	c.stencil.Draw(dst, dst.Rect, gamescene.ArrowIcon, middle, theme.EventActionIcon, 0, ink, ink)
	return area
}

// ButtonArea is what Button paints.
func (c *Canvas) ButtonArea(at image.Point, label string) image.Rectangle {
	width := c.Type.Bold.Width(theme.EventLabelSize, label) + 3*theme.EventActionPad + theme.EventActionIcon
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(width, theme.EventActionHeight))}
}
