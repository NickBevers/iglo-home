package homecards

import (
	"image"
	"image/draw"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

func (s *Screen) DrawMusic(dst *image.RGBA, music Music, focus int) image.Rectangle {
	if music.Title == "" {
		return image.Rectangle{}
	}
	area := image.Rect(theme.Left, theme.DashboardMusicTop, theme.Right, theme.DashboardMusicBottom)
	surface(dst, area, focus == NowPlaying, theme.MusicSurface)
	inner := area.Inset(theme.DashboardPaneInset)
	top := (area.Min.Y + area.Max.Y - theme.DashboardMusicCover) / 2
	cover := image.Rect(inner.Min.X, top, inner.Min.X+theme.DashboardMusicCover, top+theme.DashboardMusicCover)
	drawCover(dst, cover, music.Artwork)
	if music.Artwork == nil {
		inset := (cover.Dx() - theme.DashboardIconSize) / 2
		s.drawIcon(dst, cover.Min.Add(image.Pt(inset, inset)), theme.DashboardIconSize, brandicon.Music)
	}
	right := inner.Max.X
	label := "Open player"
	left := right - s.fonts.Width(theme.MinText, label)
	baseline := (area.Min.Y+area.Max.Y)/2 + theme.MinText/3
	s.fonts.Draw(dst, image.Pt(left, baseline), theme.MinText, theme.MusicMint, label)
	status := "Now playing"
	if music.Paused {
		status = "Paused"
	}
	x := cover.Max.X + theme.DashboardPaneInset
	y := baseline
	statusEnd := x + 2*theme.DashboardChipPadding + s.fonts.Width(theme.MinText, status)
	chipTop := (area.Min.Y + area.Max.Y - theme.DashboardChipHeight) / 2
	chip := image.Rect(x, chipTop, statusEnd, chipTop+theme.DashboardChipHeight)
	paint.Rounded(dst, chip, theme.DashboardChipHeight/2, theme.MusicMint)
	s.fonts.Draw(dst, image.Pt(x+theme.DashboardChipPadding, y), theme.MinText, theme.MusicSurface, status)
	box := image.Rect(statusEnd+theme.DashboardPaneInset, area.Min.Y, left-theme.DashboardPaneInset, area.Max.Y)
	title := music.Title
	if music.Artist != "" {
		title += "  ·  " + music.Artist
	}
	s.line(dst, box, y, theme.MusicMetaSize, theme.MusicText, title)
	return area
}

func (s *Screen) DrawMusicChange(dst *image.RGBA, content Content, focus int, hadTrack bool) []image.Rectangle {
	if hadTrack == (content.Music.Title != "") {
		if !hadTrack {
			return nil
		}
		return []image.Rectangle{s.DrawMusic(dst, content.Music, focus)}
	}
	top := min(theme.DashboardMusicTop, theme.DashboardShelfTitle-theme.RailLabelSize+theme.DashboardShelfWithoutMusicOffset)
	area := image.Rect(theme.Left, top, theme.Right, theme.DashboardShelfBottom)
	paint.Fill(dst, area, theme.Background)
	s.DrawMusic(dst, content.Music, focus)
	s.DrawShelf(dst, content, focus)
	return []image.Rectangle{area}
}

func shelfOffset(content Content) int {
	if content.Music.Title != "" {
		return 0
	}
	return theme.DashboardShelfWithoutMusicOffset
}

func (s *Screen) DrawShelf(dst *image.RGBA, content Content, focus int) image.Rectangle {
	offset := shelfOffset(content)
	area := image.Rect(theme.Left, theme.DashboardShelfTitle-theme.RailLabelSize, theme.Right, theme.DashboardShelfBottom).Add(image.Pt(0, offset))
	paint.Fill(dst, area, theme.Background)
	s.fonts.Draw(dst, image.Pt(area.Min.X, theme.DashboardShelfTitle+offset), theme.RailLabelSize, theme.Text, "Continue watching")
	for i, item := range content.Resume {
		s.drawResume(dst, item, i, offset, focus == FirstResume+i)
	}
	if len(content.Resume) == 0 {
		s.drawEmpty(dst, content, offset, focus == FirstResume)
	}
	return area
}

func (s *Screen) drawResume(dst *image.RGBA, item Resume, index, offset int, focused bool) image.Rectangle {
	x := theme.Left + index*(theme.DashboardTileWidth+theme.DashboardTileGap)
	box := image.Rect(x, theme.DashboardShelfTop, x+theme.DashboardTileWidth, theme.DashboardShelfBottom).Add(image.Pt(0, offset))
	surface(dst, box, focused, theme.SelectedSurface)
	art := image.Rect(box.Min.X+theme.FocusRing, box.Min.Y+theme.FocusRing, box.Max.X-theme.FocusRing, box.Min.Y+theme.DashboardArtHeight)
	drawCover(dst, art, item.Artwork)
	if item.Progress > 0 {
		track := image.Rect(art.Min.X, art.Max.Y, art.Max.X, art.Max.Y+theme.DashboardProgressHeight)
		paint.Fill(dst, track, theme.DashboardTrack)
		track.Max.X = track.Min.X + int(float64(track.Dx())*item.Progress)
		paint.Fill(dst, track, theme.Focus)
	}
	inner := box.Inset(theme.DashboardPaneInset)
	s.line(dst, inner, box.Min.Y+theme.DashboardTileTitle, theme.FilmLabelSize, theme.Text, item.Title)
	s.line(dst, inner, box.Min.Y+theme.DashboardTileDetail, theme.MinText, theme.Secondary, item.Detail)
	return box
}

func (s *Screen) drawEmpty(dst *image.RGBA, content Content, offset int, focused bool) {
	state := content.Library
	area := image.Rect(theme.Left, theme.DashboardShelfTop, theme.Right, theme.DashboardShelfTop+theme.DashboardArtHeight).Add(image.Pt(0, offset))
	surface(dst, area, false, theme.SelectedSurface)
	title, detail, action := "Nothing to continue yet", "Start a film or episode to pick it up here.", "Browse films"
	ink := theme.Text
	switch state {
	case Loading:
		title, detail, action = "Loading your library", "", ""
	case NotConfigured:
		title, detail, action = "Video library setup needed", "Connect Iglo Video or Jellyfin to see your titles here.", ""
	case SignIn:
		title, detail, action = "Sign in to Jellyfin", "Approve the TV on a signed-in device.", "Sign in"
		if !content.jellyfin() {
			title, detail, action = "Pair with "+content.service(), "Open Films and series to see the code.", "Pair"
		}
	case Disconnected:
		title, detail, action = "Library disconnected", "Check that the "+content.service()+" server is reachable.", "Retry connection"
		ink = theme.DashboardOffline
	}
	inner := area.Inset(theme.DashboardPaneInset)
	s.line(dst, inner, area.Min.Y+90, theme.MusicMetaSize, ink, title)
	s.line(dst, inner, area.Min.Y+140, theme.MinText, theme.Secondary, detail)
	if action != "" {
		button := image.Rect(inner.Max.X-theme.DashboardPanelActionWidth, area.Min.Y+79, inner.Max.X, area.Min.Y+149)
		surface(dst, button, focused, theme.FocusSurface)
		s.center(dst, button, button.Min.Y+46, theme.MinText, action)
	}
}

func drawCover(dst *image.RGBA, area image.Rectangle, cover image.Image) {
	paint.Fill(dst, area, theme.MusicRaised)
	if cover != nil {
		draw.Draw(dst, area, cover, cover.Bounds().Min, draw.Over)
	}
}
