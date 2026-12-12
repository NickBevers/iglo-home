package filmgallery

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmempty"
)

func (s *Screen) drawLanding(dst *image.RGBA, page browser.Page, layout Layout, focus int) {
	rows := layout.Landing
	first, end := layout.Visible(len(page.Rows), focus)
	left := layout.contentLeft()
	x := left + (layout.cardWidth(theme.FilmResumeColumns)+theme.FilmGap)*theme.FilmResumeColumns/2
	if rows.ResumeEnd != first {
		s.fonts.Draw(dst, image.Pt(left, theme.FilmResumeTitle), theme.RailLabelSize, theme.Text, "Continue watching")
	}
	s.fonts.Draw(dst, image.Pt(left, theme.FilmCompactTitle), theme.FilmLabelSize, theme.Text, "Next up")
	s.fonts.Draw(dst, image.Pt(x, theme.FilmCompactTitle), theme.FilmLabelSize, theme.Text, "Recently added")
	if rows.LatestLibrary != "" {
		labelWidth := s.fonts.Width(theme.MinText, rows.LatestLibrary)
		left := max(x+s.fonts.Width(theme.FilmLabelSize, "Recently added")+theme.FilmGap, theme.Right-labelWidth)
		s.line(dst, image.Rect(left, theme.FilmCompactTitle-theme.FilmLabelSize, theme.Right, theme.FilmCompactTop),
			theme.FilmCompactTitle, theme.MinText, rows.LatestLibrary, true)
	}
	if rows.ResumeEnd == first {
		state := rows.ResumeEmpty
		if state.Title == "" {
			state.Heading, state.Title = "Continue watching", "Nothing in Continue watching"
		}
		if rows.ResumeUnavailable {
			state.Title, state.Body, state.Status = "Could not load Continue watching", "Try opening the category again.", ""
		}
		s.empty.Draw(dst, image.Rect(left, theme.FilmEmptyTop, theme.Right, theme.FilmEmptyTop+theme.FilmEmptyHeight), state, false)
	}
	if rows.ResumeEnd == rows.NextEnd {
		label := "No next episodes"
		if rows.NextUnavailable {
			label = "Could not load Next up"
		}
		s.empty.Draw(dst, image.Rect(left, theme.FilmCompactTop, x-theme.FilmGap, theme.FilmCompactTop+theme.FilmCompactHeight), filmempty.State{Title: label}, false)
	}
	if rows.NextEnd == end {
		label := "No recently added titles"
		if rows.LatestUnavailable {
			label = "Could not load Recently added"
		}
		s.empty.Draw(dst, image.Rect(x, theme.FilmCompactTop, theme.Right, theme.FilmCompactTop+theme.FilmCompactHeight), filmempty.State{Title: label}, false)
	}
	for i := first; i < end; i++ {
		s.drawCard(dst, page, layout, i, first, i == focus)
	}
}
