package filmgallery

import (
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artcolors"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

const ringReach = theme.GameRing + theme.GameRingGap

// colours are what an artwork does to the scene. They stay when its picture goes.
type colours struct {
	palette theme.GamePalette
	tinted  bool
	size    image.Point // of the artwork that gave them
}

// kept is the picture of a card.
type kept struct {
	source  image.Image
	picture *image.RGBA // opaque, at most FilmPictureSpare away from size
	size    image.Point
	bytes   int
}

// plainLook is the scene of a title without artwork.
func plainLook() gamescene.Look { return gamescene.LookOf(gamescene.Igloo, gamescene.Grid) }

func (s *Screen) lookOf(page browser.Page, key string) (colours, bool) {
	source := page.Thumbnails[key]
	if key == "" || source == nil {
		return colours{}, false
	}
	known, ok := s.colours[key]
	if size := source.Bounds().Size(); !ok || known.size != size {
		if len(s.colours) >= theme.FilmColours {
			clear(s.colours)
		}
		known = colours{size: size}
		if hues, found := artcolors.Of(source); found {
			known.palette, known.tinted = artcolors.Recolor(gamescene.Igloo.Scene(), hues), true
		}
		s.colours[key] = known
	}
	return known, true
}

// picture is the artwork for a card of this size. The oldest pictures go when
// they take more than their share of memory.
func (s *Screen) picture(page browser.Page, key string, size image.Point) *image.RGBA {
	source := page.Thumbnails[key]
	if key == "" || source == nil {
		return nil
	}
	if at := slices.Index(s.order, key); at >= 0 {
		known := s.pictures[key]
		s.order = slices.Delete(s.order, at, at+1)
		if known.source == source && known.size == size {
			s.order = append(s.order, key)
			return known.picture
		}
		s.bytes -= known.bytes
		delete(s.pictures, key)
	}
	art := source.Bounds()
	known := kept{source: source, size: size}
	near := func(got, want int) bool { return max(got-want, want-got) <= theme.FilmPictureSpare }
	if ready, ok := source.(*image.RGBA); ok && near(art.Dx(), size.X) && near(art.Dy(), size.Y) && ready.Opaque() {
		known.picture = ready
		known.bytes = len(ready.Pix)
	} else {
		known.picture = image.NewRGBA(image.Rectangle{Max: size})
		draw.Draw(known.picture, known.picture.Rect, image.NewUniform(theme.GameTileBack), image.Point{}, draw.Src)
		at := image.Pt((size.X-art.Dx())/2, (size.Y-art.Dy())/2)
		draw.Draw(known.picture, image.Rectangle{Min: at, Max: at.Add(art.Size())}, source, art.Min, draw.Over)
		known.bytes = len(known.picture.Pix) + 4*art.Dx()*art.Dy() // the artwork stays alive too
	}
	s.pictures[key] = known
	s.order = append(s.order, key)
	s.bytes += known.bytes
	for s.bytes > theme.FilmPictureBytes && len(s.order) > 1 {
		oldest := s.order[0]
		s.order = s.order[1:]
		s.bytes -= s.pictures[oldest].bytes
		delete(s.pictures, oldest)
	}
	return known.picture
}

// within is where a picture lies in a box that is a few pixels another size.
func within(box image.Rectangle, picture *image.RGBA) image.Rectangle {
	size := picture.Rect.Size()
	size.X, size.Y = min(size.X, box.Dx()), min(size.Y, box.Dy())
	from := box.Min.Add(box.Size().Sub(size).Div(2))
	return image.Rectangle{Min: from, Max: from.Add(size)}
}

func (s *Screen) accent() color.RGBA { return color.RGBA(s.own.Palette[theme.GameAccent]) }

func (s *Screen) drawCard(dst *image.RGBA, page browser.Page, layout Layout, index, first int, focused bool) image.Rectangle {
	row := page.Rows[index]
	box := s.cardBox(page, layout, index, first)
	area := box.Inset(-ringReach).Intersect(shelfArea())
	if area.Empty() {
		return area
	}
	part := dst.SubImage(area).(*image.RGBA)
	if focused {
		hero.Ring(part, box, s.accent(), !page.HeaderFocused)
	}
	s.drawCover(part, page, box, row, layout.Cards == Landscape || layout.Landing != nil, focused)
	return area
}

func (s *Screen) cardBox(page browser.Page, layout Layout, index, first int) image.Rectangle {
	if layout.Landing != nil {
		return layout.landingBox(len(page.Rows), index, s.shown.top)
	}
	columns, at := layout.Columns(), index-first
	width, height := layout.cardWidth(), layout.cardHeight()
	x := theme.Left + at%columns*(width+layout.cardGap())
	y := theme.FilmShelfTop + at/columns*(height+theme.FilmRowGap)
	return image.Rect(x, y, x+width, y+height)
}

func (s *Screen) drawCover(dst *image.RGBA, page browser.Page, box image.Rectangle, row browser.Row, wide, focused bool) {
	ink, second := theme.Secondary, theme.Secondary
	if focused {
		ink, second = theme.Text, theme.EventMuted
	}
	inner := box.Inset(theme.FilmLabelPad)
	if row.Kind == "" && row.ArtKey == "" {
		paint.Rounded(dst, box, theme.GameTileRadius, theme.EventCard)
		middle := box.Min.Add(box.Size().Div(2))
		s.stencil.Draw(dst, dst.Rect, gamescene.ArrowIcon, middle.Sub(image.Pt(0, theme.GameTileIcon/2)),
			theme.GameTileIcon, 0, moreInk(), moreInk())
		label := hero.Fit(s.bold, theme.MinText, inner.Dx(), row.Title)
		s.bold.Draw(dst, image.Pt(middle.X-s.bold.Width(theme.MinText, label)/2, middle.Y+theme.GameTileIcon), theme.MinText, ink, label)
		return
	}
	picture := s.picture(page, row.ArtKey, box.Size())
	if picture == nil {
		own := color.RGBA(plainLook().Palette[theme.GameAccent])
		paint.Rounded(dst, box, theme.GameTileRadius, paint.Blend(theme.EventCard, own, theme.GameTileTint))
		limit := theme.FilmCardLines
		if wide {
			limit = 2
		}
		width, top := inner.Dx(), box.Min.Y+theme.FilmNameTop
		if row.Watched && wide {
			width -= theme.FilmBadge // the mark stands in the corner
		} else if row.Watched {
			top += theme.FilmBadge // a poster is narrow, so the name goes under it
		}
		// A word that is too long is shortened, never broken.
		words := strings.Fields(row.Title)
		for i, word := range words {
			words[i] = hero.Fit(s.bold, theme.MinText, width, word)
		}
		for i, line := range hero.Wrap(s.bold, theme.MinText, width, limit, strings.Join(words, " ")) {
			s.bold.Draw(dst, image.Pt(inner.Min.X, top+i*theme.GameTileLine), theme.MinText, ink, line)
		}
	} else {
		// A poster carries its own title, like a cover in Games.
		inside := within(box, picture)
		if inside != box {
			paint.Rounded(dst, box, theme.GameTileRadius, theme.GameTileBack)
		}
		hero.Picture(dst, inside, picture, focused)
		if wide {
			shade(dst, inside)
		}
	}
	// A card of the next line shows no name that would be cut.
	if box.Max.Y > theme.FilmShelfBottom {
		return
	}
	y := box.Max.Y - theme.FilmLabelPad
	if row.Progress > 0 {
		s.progress(dst, image.Rect(inner.Min.X, box.Min.Y, inner.Max.X, y), row.Progress)
		y -= theme.FilmProgressHeight + theme.FilmLabelPad
	} else {
		y -= 2
	}
	// A wide card is a still. It says its name, and where in the series it is.
	if wide {
		if detail := withoutWatched(row); detail != "" {
			s.regular(dst, image.Pt(inner.Min.X, y), inner.Dx(), second, detail)
			y -= theme.GameTileLine
		}
		if picture != nil {
			s.bold.Draw(dst, image.Pt(inner.Min.X, y), theme.MinText, ink, hero.Fit(s.bold, theme.MinText, inner.Dx(), row.Title))
		}
	}
	if row.Watched {
		hero.Watched(dst, image.Pt(box.Max.X-theme.FilmLabelPad-theme.FilmBadge/2, box.Min.Y+theme.FilmLabelPad+theme.FilmBadge/2))
	}
}

// moreInk is fixed, so that a move does not change the card of More.
func moreInk() color.RGBA { return color.RGBA(plainLook().Palette[theme.GameAccent]) }

func (s *Screen) regular(dst *image.RGBA, at image.Point, width int, ink color.RGBA, label string) {
	s.fonts.Draw(dst, at, theme.MinText, ink, hero.Fit(s.fonts, theme.MinText, width, label))
}

// withoutWatched leaves out what the mark on the card already says.
func withoutWatched(row browser.Row) string {
	if !row.Watched {
		return row.Detail
	}
	if row.Detail == "Watched" {
		return ""
	}
	return strings.TrimSuffix(row.Detail, " · Watched")
}

// progress draws how far a title was watched along the foot of area.
func (s *Screen) progress(dst *image.RGBA, area image.Rectangle, part float64) {
	if part <= 0 {
		return
	}
	hero.Progress(dst, image.Rect(area.Min.X, area.Max.Y-theme.FilmProgressHeight, area.Max.X, area.Max.Y), part)
}

// shade darkens the foot of a picture, so that a name stays readable.
func shade(dst *image.RGBA, box image.Rectangle) {
	from := box.Max.Y - theme.FilmLabelFade
	ink := [3]int{int(theme.EventInk.R), int(theme.EventInk.G), int(theme.EventInk.B)}
	paint.Spans(box, theme.GameTileRadius, box.Dy()-theme.FilmLabelFade, func(y, left, right int) {
		if y < dst.Rect.Min.Y || y >= dst.Rect.Max.Y {
			return
		}
		// Full strength comes well above the edge, behind two lines of text.
		part := min(theme.FilmShadeMost, (y-from)*2*theme.FilmShadeMost/theme.FilmLabelFade)
		row := dst.Pix[dst.PixOffset(left, y):][:4*(right-left)]
		for i := 0; i+3 < len(row); i += 4 {
			for channel := range ink {
				value := int(row[i+channel])
				row[i+channel] = uint8(value + (ink[channel]-value)*part/256)
			}
		}
	})
}
