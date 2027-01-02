package hero

import (
	"image"
	"image/color"
	"image/draw"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// RingReach is how far the ring of a focused tile or card reaches.
const RingReach = theme.GameRing + theme.GameRingGap

// Tile is a wide picture with a name and a detail under it.
type Tile struct {
	Art          image.Image
	Name, Detail string
	Tag          string // on the picture, such as Watched
	Watched      bool
	Progress     float64
	Focused      bool
	DetailInk    color.RGBA
}

// TileMask is the shape that DrawTile cuts a picture to.
func TileMask() *image.RGBA {
	mask := image.NewRGBA(image.Rect(0, 0, theme.HomeTileWidth, theme.HomeTileHeight))
	paint.Rounded(mask, mask.Rect, theme.HomeTileRadius, theme.Text)
	return mask
}

// TileCell is a tile with its ring and its two lines.
func TileCell(area image.Rectangle) image.Rectangle {
	area.Max.Y = area.Min.Y + theme.HomeTileBottom - theme.HomeTileTop
	return area.Inset(-RingReach)
}

// DrawTile draws a tile in area, which has the size of a home tile. Without a
// picture the name stands in its place.
func (t Type) DrawTile(dst *image.RGBA, area image.Rectangle, mask *image.RGBA, accent color.RGBA, tile Tile) {
	bold, regular := t.Bold, t.Regular
	if tile.Focused {
		ring(dst, area, theme.HomeTileRadius, accent, theme.GameRing)
	}
	if tile.Art != nil {
		paint.Rounded(dst, area, theme.HomeTileRadius, theme.EventCard)
		draw.DrawMask(dst, area, tile.Art, tile.Art.Bounds().Min, mask, image.Point{}, draw.Over)
	} else {
		paint.Outlined(dst, area, theme.HomeTileRadius, theme.EventCardBorder, theme.EventCardEdge, theme.EventCard)
		lines := Wrap(bold, theme.MinText, area.Dx()-2*theme.GameTilePad, 3, tile.Name)
		y := (area.Min.Y+area.Max.Y)/2 - (len(lines)-1)*theme.HomeHolderLine/2 + theme.MinText/3
		for _, line := range lines {
			x := area.Min.X + (area.Dx()-bold.Width(theme.MinText, line))/2
			bold.Draw(dst, image.Pt(x, y), theme.MinText, theme.EventMuted, line)
			y += theme.HomeHolderLine
		}
	}
	if tile.Tag != "" {
		width := regular.Width(theme.MinText, tile.Tag) + 2*theme.HomeBarInset
		tag := image.Rect(area.Max.X-theme.HomeBarInset-width, area.Min.Y+theme.HomeBarInset,
			area.Max.X-theme.HomeBarInset, area.Min.Y+theme.HomeBarInset+theme.HomeHolderLine)
		paint.Rounded(dst, tag, theme.HomeBarInset, theme.EventInk)
		baseline := regular.CenteredBaseline(theme.MinText, (tag.Min.Y+tag.Max.Y)/2, "R")
		regular.Draw(dst, image.Pt(tag.Min.X+theme.HomeBarInset, baseline), theme.MinText, theme.Text, tile.Tag)
	}
	if tile.Watched {
		Watched(dst, image.Pt(area.Max.X-theme.FilmLabelPad-theme.FilmBadge/2, area.Min.Y+theme.FilmLabelPad+theme.FilmBadge/2))
	}
	if tile.Progress > 0 {
		track := image.Rect(area.Min.X+theme.HomeBarInset, area.Max.Y-theme.HomeBarBottom-theme.HomeBarHeight,
			area.Max.X-theme.HomeBarInset, area.Max.Y-theme.HomeBarBottom)
		Progress(dst, track, tile.Progress)
	}
	ink := theme.EventMuted
	if tile.Focused {
		ink = theme.Text
	}
	bold.Draw(dst, image.Pt(area.Min.X, area.Max.Y+theme.HomeTileName), theme.MinText, ink,
		Fit(bold, theme.MinText, area.Dx(), tile.Name))
	regular.Draw(dst, image.Pt(area.Min.X, area.Max.Y+theme.HomeTileDetail), theme.MinText, tile.DetailInk,
		Fit(regular, theme.MinText, area.Dx(), tile.Detail))
}

// PillWidth is the room that a name takes in a row of names.
func (t Type) PillWidth(name string) int {
	return t.Bold.Width(theme.GameGroupText, name) + 2*theme.GameGroupPad
}

// Pill draws a name in a row of names, as the categories of a console. The
// selected one has an edge, which is heavier while it has the keys.
func (t Type) Pill(dst *image.RGBA, area image.Rectangle, accent color.RGBA, selected, focused bool, name string) {
	ink := theme.Secondary
	if selected {
		ink = theme.Text
	}
	if focused {
		ink = theme.Text
		fill := theme.EventCard
		mix := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*theme.GameKeyTint + .5) }
		fill.R, fill.G, fill.B = mix(fill.R, accent.R), mix(fill.G, accent.G), mix(fill.B, accent.B)
		paint.Outlined(dst, area, theme.GameGroupRadius, theme.EventCardBorder, accent, fill)
	} else if selected {
		paint.Outlined(dst, area, theme.GameGroupRadius, theme.GameGroupEdge, accent, theme.EventInk)
	}
	middle := (area.Min.Y + area.Max.Y) / 2
	t.Bold.Draw(dst, image.Pt(area.Min.X+theme.GameGroupPad, t.Bold.CenteredBaseline(theme.GameGroupText, middle, "R")),
		theme.GameGroupText, ink, name)
}
