package filmgallery

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmempty"
)

// Full draws and partial artwork updates must agree on each shelf's position.
func (l Layout) landingTops(count int) [3]int {
	shelves := l.landingShelves(count)
	tops := [3]int{theme.FilmLandingResumeTop}
	for i := range 2 {
		height := theme.FilmLandingResumeHeight
		if shelves[i] == shelves[i+1] {
			height = theme.FilmLandingEmptyHeight
		}
		tops[i+1] = tops[i] + height + theme.FilmLandingShelfGap
	}
	return tops
}

func (s *Screen) drawLanding(dst *image.RGBA, page browser.Page, layout Layout, focus int) {
	rows := layout.Landing
	shelves := layout.landingShelves(len(page.Rows))
	top := layout.landingTops(len(page.Rows))
	title := [3]string{"Continue watching", "Next up", "Recently added"}
	empty := [3]filmempty.State{rows.ResumeEmpty, {Title: "No next episodes"}, {Title: "No recently added titles"}}
	if empty[0].Title == "" {
		empty[0].Title = "Nothing in Continue watching"
	}
	unavailable := [3]bool{rows.ResumeUnavailable, rows.NextUnavailable, rows.LatestUnavailable}
	left := layout.contentLeft()
	for i, y := range top {
		heading := image.Rect(left, y-theme.FilmLabelSize-theme.FilmLandingHeadingGap, theme.Right, y)
		baseline := y - theme.FilmLandingHeadingGap
		s.line(dst, heading, baseline, theme.FilmLabelSize, title[i], false)
		if i == 2 && rows.LatestLibrary != "" {
			x := max(left+s.fonts.Width(theme.FilmLabelSize, title[i])+theme.FilmGap, theme.Right-s.fonts.Width(theme.MinText, rows.LatestLibrary))
			s.line(dst, image.Rect(x, heading.Min.Y, theme.Right, y), baseline, theme.MinText, rows.LatestLibrary, true)
		}
		if shelves[i] == shelves[i+1] {
			state := empty[i]
			state.Heading = ""
			if unavailable[i] {
				state = filmempty.State{Title: "Could not load " + title[i], Body: "Open the category to try again."}
			}
			s.empty.Draw(dst, image.Rect(left, y, theme.Right, y+theme.FilmLandingEmptyHeight), state, false)
		}
	}
	for i := shelves[0]; i < shelves[3]; i++ {
		s.drawLandingCard(dst, page, layout, i, i == focus)
	}
}

func (s *Screen) drawLandingCard(dst *image.RGBA, page browser.Page, layout Layout, index int, focused bool) image.Rectangle {
	row := layout.Landing.row(index)
	first := layout.landingShelves(len(page.Rows))[row]
	width := layout.cardWidth(theme.FilmResumeColumns)
	x := layout.contentLeft() + (index-first)*(width+theme.FilmGap)
	top := layout.landingTops(len(page.Rows))[row]
	height, artHeight := theme.FilmLandingResumeHeight, theme.FilmLandingResumeArtHeight
	if row == 2 {
		height, artHeight = theme.FilmLandingRecentHeight, theme.FilmLandingRecentArtHeight
	}
	box := image.Rect(x, top, x+width, top+height)
	item := page.Rows[index]
	surface(dst, box, focused)
	inner := box.Inset(theme.FilmTileInset)
	art := image.Rect(inner.Min.X, inner.Min.Y, inner.Max.X, inner.Min.Y+artHeight)
	if cover := page.Thumbnails[item.ArtKey]; cover != nil {
		s.drawContainedArt(dst, art, cover)
	} else {
		s.drawArt(dst, art, nil, "No artwork")
	}
	s.drawProgress(dst, art, item.Progress)
	titleY := art.Max.Y + theme.FilmLandingCardTitleSize
	s.line(dst, inner, titleY, theme.FilmLandingCardTitleSize, item.Title, false)
	s.line(dst, inner, titleY+theme.MinText, theme.MinText, item.Detail, true)
	return box
}
