package gamehome

import (
	"image"
	"image/color"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/viewport"
)

const ringReach = theme.GameRing + theme.GameRingGap

// shelf says whether there is anything to choose from.
func (v *View) shelf() bool { return v.row() != Choices || len(v.Rows[Choices]) > 1 }

// tiled says that the row has box art and no cards.
func (v *View) tiled() bool { row := v.row(); return row == Recent || row == Games || row == Matches }

// window is the part of the row that is on screen, around the selection.
func (v *View) window() (first, end int) {
	row := v.row()
	if !v.shelf() {
		return 0, 0
	}
	shown, count := theme.EventCards, len(v.Rows[row])
	if v.over() {
		first = v.Place.at[Games] / theme.GameTilesShown * theme.GameTilesShown
		if first >= count {
			first = 0
		}
		return first, min(first+theme.GameGridRows*theme.GameTilesShown, count)
	}
	if row == Games {
		first = v.Place.first * theme.GameTilesShown
		return first, min(first+theme.GameGridRows*theme.GameTilesShown, count)
	}
	if v.tiled() {
		shown = theme.GameTilesShown
	}
	at := v.Place.at[row]
	first = at - shown/2
	if row == Matches && v.Place.held > 0 {
		first = v.Place.held - 1
	}
	first = viewport.Reveal(first, at, at+1, shown, count)
	return first, min(first+shown, count)
}

// Shown gives the row on screen and the part of it that the player can see.
func (v *View) Shown() (row Row, first, end int) {
	if row = v.row(); !v.shelf() {
		return row, 0, len(v.Rows[row])
	}
	first, end = v.window()
	return row, first, end
}

func (v *View) baseline() int {
	if v.tiled() {
		return theme.GameRecentShelfY
	}
	return theme.EventShelfY
}

// strip holds all tiles or cards on screen.
func (v *View) strip() image.Rectangle {
	if v.row() == Games {
		return image.Rect(theme.Left, theme.GameGridTop, theme.Right, theme.GameGridBottom).Inset(-ringReach)
	}
	if v.tiled() {
		return image.Rect(theme.Left, theme.GameTileTop, theme.Right, theme.GameTileTop+theme.GameTileSize).Inset(-ringReach)
	}
	return image.Rect(theme.Left, theme.EventCardTop, theme.Right, theme.EventCardTop+theme.EventCardHeight)
}

// place is the tile or the card at a position on screen.
func (v *View) place(position int) image.Rectangle {
	if v.tiled() {
		at := image.Pt(theme.Left+position*theme.GameTilePitch, theme.GameTileTop)
		if v.row() == Games {
			top := theme.GameGridTop
			if v.over() {
				top = v.tilesTop()
			}
			at = image.Pt(theme.Left+position%theme.GameTilesShown*theme.GameTilePitch, top+position/theme.GameTilesShown*theme.GameGridPitch)
		}
		return image.Rectangle{Min: at, Max: at.Add(image.Pt(theme.GameTileSize, theme.GameTileSize))}
	}
	at := image.Pt(theme.Left+position*(theme.EventCardWidth+theme.EventCardGap), theme.EventCardTop)
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(theme.EventCardWidth, theme.EventCardHeight))}
}

func (s *Screen) drawHeading(dst *image.RGBA, view *View) {
	row := view.row()
	if !view.shelf() || row == Games || view.Typing != nil {
		return
	}
	heading := ""
	if row == Matches {
		heading = view.Found()
	} else {
		heading = headings[row]
	}
	s.hero.Bold.Draw(dst, image.Pt(theme.Left, view.baseline()), theme.BrowserLabelSize, theme.Text, heading)
}

func arrowsArea() image.Rectangle {
	top := theme.GameRecentShelfY - theme.GamePillLift
	return image.Rect(theme.Right-theme.GameArrowsWidth, top, theme.Right, top+theme.GamePillHeight)
}

// pills are the name of the other row and the arrows. Either can be empty.
func (s *Screen) pills(view *View) (other, arrows image.Rectangle) {
	top, right := view.baseline()-theme.GamePillLift, theme.Right
	if first, end := view.window(); end-first < len(view.Rows[view.row()]) {
		arrows = arrowsArea().Add(image.Pt(0, top-arrowsArea().Min.Y))
		right = arrows.Min.X - theme.GamePillGap
	}
	if row, _, ok := view.Other(view.Place); ok {
		width := s.hero.Regular.Width(theme.MinText, headings[row]) + 2*theme.GamePillPad + theme.GamePillIcon + theme.GamePillLabel
		other = image.Rect(right-width, top, right, top+theme.GamePillHeight)
	}
	return other, arrows
}

// bar is all that lies beside the heading. A grid has its scrollbar here.
func (s *Screen) bar(view *View) image.Rectangle {
	switch view.row() {
	case Games:
		if view.over() || lines(len(view.Rows[Games])) <= theme.GameGridRows {
			return image.Rectangle{}
		}
		return image.Rect(theme.GameScrollLeft, theme.GameGridTop, theme.GameScrollLeft+theme.GameScrollWidth, theme.GameGridBottom)
	case Matches:
		return arrowsArea() // also without arrows, so that new matches change no layout
	}
	other, arrows := s.pills(view)
	return other.Union(arrows)
}

func (s *Screen) drawBar(dst *image.RGBA, view *View) {
	if !view.shelf() {
		return
	}
	accent := view.accent()
	if view.row() == Games {
		track := s.bar(view)
		if track.Empty() {
			return
		}
		paint.Rounded(dst, track, theme.GameScrollWidth/2, theme.EventCardEdge)
		track.Min.Y += (track.Dy() - theme.GameScrollThumb) * view.Place.first / (lines(len(view.Rows[Games])) - theme.GameGridRows)
		track.Max.Y = track.Min.Y + theme.GameScrollThumb
		paint.Rounded(dst, track, theme.GameScrollWidth/2, accent)
		return
	}
	other, arrows := s.pills(view)
	if row, down, ok := view.Other(view.Place); ok {
		paint.Outlined(dst, other, theme.GamePillHeight/2, 1, theme.EventCardEdge, theme.EventInk)
		middle, side := (other.Min.Y+other.Max.Y)/2, theme.GamePillIcon/2
		tip := side / 2
		if !down {
			tip = -tip
		}
		x := other.Min.X + theme.GamePillPad
		for _, end := range [...]int{x, x + 2*side} {
			paint.Stroke(dst, image.Pt(end, middle-tip), image.Pt(x+side, middle+tip), theme.EventCardBorder, accent)
		}
		s.hero.Regular.Draw(dst, image.Pt(x+theme.GamePillIcon+theme.GamePillLabel, s.hero.Regular.CenteredBaseline(theme.MinText, middle, "R")),
			theme.MinText, theme.Text, headings[row])
	}
	if !arrows.Empty() {
		paint.Rounded(dst, arrows, theme.GamePillHeight/2, theme.EventInk)
		first, end := view.window()
		middle := (arrows.Min.Y + arrows.Max.Y) / 2
		hero.Chevrons(dst, theme.Right-theme.GameArrowsInset, middle+theme.EventChevron, accent, first > 0, end < len(view.Rows[view.row()]))
	}
}

// renewItem draws an item of the shelf again, if it is on screen.
func (s *Screen) renewItem(dst *image.RGBA, view *View, index int) image.Rectangle {
	first, _ := view.window()
	area := view.place(index - first)
	if view.tiled() {
		area = area.Inset(-ringReach)
	}
	s.stage.Paint(dst, area)
	s.drawItem(dst, view, index)
	return area
}

func (s *Screen) drawItem(dst *image.RGBA, view *View, index int) {
	first, _ := view.window()
	row := view.row()
	area, item, chosen := view.place(index-first), &view.Rows[row][index], view.Typing == nil && index == view.Place.at[row]
	if view.tiled() {
		s.drawTile(dst, view, area, item, chosen)
	} else {
		s.drawCard(dst, view, area, item, chosen)
	}
}

func (i *Item) icon() gamescene.Icon {
	switch {
	case i.Key == MoreKey:
		return gamescene.ArrowIcon
	case i.Headline != "":
		return gamescene.RefreshIcon
	}
	return i.Look.Place.Icon()
}

func (s *Screen) drawCard(dst *image.RGBA, view *View, card image.Rectangle, item *Item, chosen bool) {
	border, edge, fill := 1, theme.EventCardEdge, theme.EventCard
	if chosen {
		edge, fill = theme.EventMuted, blend(theme.EventCard, view.accent(), theme.GameCardRest)
		if view.onRow() {
			border, edge, fill = theme.EventCardBorder, view.accent(), blend(theme.EventCard, view.accent(), theme.GameCardTint)
		}
	}
	paint.Outlined(dst, card, theme.EventCardRadius, border, edge, fill)
	middle := image.Pt(card.Min.X+theme.EventCardPad+theme.EventCardIcon/2, (card.Min.Y+card.Max.Y)/2)
	s.stencil.Draw(dst, card, item.icon(), middle, theme.EventCardIcon, gamescene.Tilt,
		color.RGBA(item.Look.Palette[theme.GameAccent]), theme.GameIconMark)
	s.hero.CardText(dst, card, item.Title, item.Detail)
}

func (s *Screen) drawTile(dst *image.RGBA, view *View, area image.Rectangle, item *Item, chosen bool) {
	if chosen {
		edge, ring := theme.EventMuted, theme.GameRingRest
		if view.onRow() {
			edge, ring = view.accent(), theme.GameRing
		}
		paint.Outlined(dst, area.Inset(-theme.GameRingGap-ring), theme.GameTileRadius+theme.GameRingGap+ring, ring, edge, theme.EventInk)
	}
	if tile := view.Tiles[item.Art]; tile != nil {
		tile.draw(dst, area, chosen)
	} else {
		s.drawName(dst, area, item, chosen)
	}
	if item.Save == "" {
		return
	}
	spans(area, theme.GameTileRadius, theme.GameTileSize-theme.GameTileLabel, func(y, from, to int) {
		paint.Fill(dst, image.Rect(from, y, to, y+1), theme.GameTileBack)
	})
	ink := theme.EventNote
	if item.EventSave {
		// Its own colour, so that it stays when another tile gets the focus.
		ink = color.RGBA(view.lookOf(item).Palette[theme.GameAccent])
	}
	middle := area.Max.Y - theme.GameTileLabel/2
	s.stencil.Draw(dst, area, gamescene.SaveIcon, image.Pt(area.Min.X+theme.GameTileLabelPad+theme.GameTileLabelIcon/2, middle),
		theme.GameTileLabelIcon, 0, ink, ink)
	s.hero.Bold.Draw(dst, image.Pt(area.Min.X+theme.GameTileLabelLeft, s.hero.Bold.CenteredBaseline(theme.MinText, middle, "M")), theme.MinText, ink, item.Save)
}

// drawName stands in for box art that is missing or still on its way.
func (s *Screen) drawName(dst *image.RGBA, area image.Rectangle, item *Item, chosen bool) {
	own := color.RGBA(item.Look.Palette[theme.GameAccent])
	fill := blend(theme.EventCard, own, theme.GameTileTint)
	paint.Rounded(dst, area, theme.GameTileRadius, fill)
	limit, ink := theme.GameTileLines, theme.Text
	if item.Save != "" {
		limit--
	}
	if !chosen {
		ink, own = theme.Secondary, blend(fill, own, theme.GameTileIconRest)
	}
	lines := hero.Wrap(s.hero.Bold, theme.MinText, area.Dx()-2*theme.GameTilePad, limit, item.Title)
	if len(lines) == 0 {
		return
	}
	// A name that is cut ends after a whole word, if it has more than one.
	if last := lines[len(lines)-1]; strings.HasSuffix(last, "…") {
		if at := strings.LastIndexByte(last, ' '); at > 0 {
			lines[len(lines)-1] = last[:at] + "…"
		}
	}
	y := area.Min.Y + theme.GameTileLongTop
	// With a label the third line only fits when the icon makes room.
	if len(lines) < limit {
		y = area.Min.Y + theme.GameTileNameTop
		s.stencil.Draw(dst, area, item.icon(), area.Min.Add(image.Pt(theme.GameTilePad+theme.GameTileIcon/2, theme.GameTilePad+theme.GameTileIcon/2)),
			theme.GameTileIcon, 0, own, theme.GameIconMark)
	}
	for i, line := range lines {
		s.hero.Bold.Draw(dst, image.Pt(area.Min.X+theme.GameTilePad, y+i*theme.GameTileLine), theme.MinText, ink, line)
	}
}

func blend(a, b color.RGBA, part float64) color.RGBA {
	channel := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*part + .5) }
	return color.RGBA{R: channel(a.R, b.R), G: channel(a.G, b.G), B: channel(a.B, b.B), A: 255}
}
