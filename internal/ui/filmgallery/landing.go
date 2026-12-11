package filmgallery

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
)

func (s *Screen) drawLanding(dst *image.RGBA, page browser.Page, layout Layout, focus int) {
	rows := layout.Landing
	first, end := layout.Visible(len(page.Rows), focus)
	x := theme.Left + (theme.FilmResumeWidth+theme.FilmGap)*theme.FilmResumeColumns/2
	s.fonts.Draw(dst, image.Pt(theme.Left, theme.FilmResumeTitle), theme.RailLabelSize, theme.Text, "Continue watching")
	s.fonts.Draw(dst, image.Pt(theme.Left, theme.FilmCompactTitle), theme.FilmLabelSize, theme.Text, "Next up")
	s.fonts.Draw(dst, image.Pt(x, theme.FilmCompactTitle), theme.FilmLabelSize, theme.Text, "Recently added")
	if rows.LatestLibrary != "" {
		labelWidth := s.fonts.Width(theme.MinText, rows.LatestLibrary)
		left := max(x+s.fonts.Width(theme.FilmLabelSize, "Recently added")+theme.FilmGap, theme.Right-labelWidth)
		s.line(dst, image.Rect(left, theme.FilmCompactTitle-theme.FilmLabelSize, theme.Right, theme.FilmCompactTop),
			theme.FilmCompactTitle, theme.MinText, rows.LatestLibrary, true)
	}
	if rows.ResumeEnd == first {
		label := "Nothing to continue yet"
		if rows.ResumeUnavailable {
			label = "Could not load Continue watching"
		}
		s.empty(dst, image.Rect(theme.Left, theme.FilmResumeTop, theme.Right, theme.FilmResumeTop+theme.FilmEmptyHeight), label)
	}
	if rows.ResumeEnd == rows.NextEnd {
		label := "No next episodes"
		if rows.NextUnavailable {
			label = "Could not load Next up"
		}
		s.empty(dst, image.Rect(theme.Left, theme.FilmCompactTop, x-theme.FilmGap, theme.FilmCompactTop+theme.FilmCompactHeight), label)
	}
	if rows.NextEnd == end {
		label := "No recently added titles"
		if rows.LatestUnavailable {
			label = "Could not load Recently added"
		}
		s.empty(dst, image.Rect(x, theme.FilmCompactTop, theme.Right, theme.FilmCompactTop+theme.FilmCompactHeight), label)
	}
	for i := first; i < end; i++ {
		s.drawCard(dst, page, layout, i, first, i == focus)
	}
}
