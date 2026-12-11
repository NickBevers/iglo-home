// Package browser draws shared media navigation for the television.
package browser

import (
	"image"
	"image/draw"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/list"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/searchkeys"
	"github.com/NickBevers/iglo-home/internal/ui/text"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

type Row struct {
	ArtKey   string
	Title    string
	Detail   string
	Summary  string
	Progress float64
	Watched  bool
}

type Page struct {
	Section    string
	Title      string
	Notice     string
	Query      string
	Typing     bool
	Rows       []Row
	Thumbnails map[string]image.Image
}

type Screen struct {
	fonts *text.Fonts
}

func New() (*Screen, error) {
	fonts, err := text.New()
	if err != nil {
		return nil, err
	}
	return &Screen{fonts: fonts}, nil
}

func (s *Screen) Draw(dst *image.RGBA, page Page, focus int, poster image.Image, now time.Time) image.Rectangle {
	paint.Fill(dst, dst.Bounds(), theme.Background)
	topbar.DrawLocation(dst, s.fonts, page.Section)
	topbar.DrawTime(dst, s.fonts, now)
	s.fonts.Draw(dst.SubImage(titleBounds()).(*image.RGBA), image.Pt(theme.Left, theme.BrowserTitleY), theme.TitleSize, theme.Text, page.Title)
	if page.Notice != "" {
		s.fonts.Draw(dst.SubImage(noticeBounds()).(*image.RGBA), image.Pt(theme.Left, theme.BrowserNoticeY), theme.StatusSize, theme.Secondary, page.Notice)
	}
	for i := FirstVisible(len(page.Rows), focus); i < min(FirstVisible(len(page.Rows), focus)+theme.BrowserRows, len(page.Rows)); i++ {
		s.drawRow(dst, page, page.Rows[i], i-FirstVisible(len(page.Rows), focus), i == focus)
	}
	s.DrawDetails(dst, page, focus, poster)
	if page.Typing {
		searchkeys.Draw(dst, s.fonts, focus)
		hints.Draw(dst, s.fonts, []hints.Hint{{Key: "OK", Action: "Choose key"}, {Key: "Back", Action: "Delete or return"}, {Key: "Home", Action: "Home"}})
	} else if len(page.Rows) > 0 {
		hints.Draw(dst, s.fonts, []hints.Hint{{Key: "Up and Down", Action: "Move"}, {Key: "OK", Action: "Open"}, {Key: "Back", Action: "Return"}})
	} else {
		hints.Draw(dst, s.fonts, []hints.Hint{{Key: "Back", Action: "Return"}, {Key: "Home", Action: "Home"}})
	}
	return dst.Bounds()
}

func (s *Screen) DrawFocus(dst *image.RGBA, page Page, previous, focus int) []image.Rectangle {
	before, after := FirstVisible(len(page.Rows), previous), FirstVisible(len(page.Rows), focus)
	if before == after {
		return []image.Rectangle{
			s.drawRow(dst, page, page.Rows[previous], previous-before, false),
			s.drawRow(dst, page, page.Rows[focus], focus-after, true),
			s.DrawDetails(dst, page, focus, nil),
		}
	}
	rows := image.Rect(theme.Left, theme.BrowserRowsY, theme.Left+theme.BrowserListWidth, theme.BrowserRowsY+theme.BrowserRows*theme.BrowserRowHeight)
	paint.Fill(dst, rows, theme.Background)
	for i := after; i < min(after+theme.BrowserRows, len(page.Rows)); i++ {
		s.drawRow(dst, page, page.Rows[i], i-after, i == focus)
	}
	return []image.Rectangle{rows, s.DrawDetails(dst, page, focus, nil)}
}

func (s *Screen) DrawDetails(dst *image.RGBA, page Page, focus int, poster image.Image) image.Rectangle {
	area := detailsBounds()
	paint.Fill(dst, area, theme.Background)
	if page.Typing {
		clipped := dst.SubImage(area).(*image.RGBA)
		s.fonts.Draw(clipped, image.Pt(area.Min.X, area.Min.Y+theme.StatusSize), theme.StatusSize, theme.Text, page.Query)
		return area
	}
	if focus < 0 || focus >= len(page.Rows) {
		return area
	}
	row := page.Rows[focus]
	textArea := area
	if poster != nil {
		rect := image.Rectangle{Min: image.Pt(area.Max.X-theme.BrowserPosterWidth, area.Min.Y)}
		rect.Max = rect.Min.Add(poster.Bounds().Size())
		draw.Draw(dst, rect.Intersect(area), poster, poster.Bounds().Min, draw.Over)
		textArea.Max.X = rect.Min.X - theme.BrowserGutter
	}
	clipped := dst.SubImage(textArea).(*image.RGBA)
	y := textArea.Min.Y + theme.BrowserDetailSize
	for _, line := range s.fonts.Wrap(theme.BrowserDetailSize, textArea.Dx(), row.Summary) {
		if y >= textArea.Max.Y {
			break
		}
		s.fonts.Draw(clipped, image.Pt(textArea.Min.X, y), theme.BrowserDetailSize, theme.Secondary, line)
		y += theme.BrowserDetailLine
	}
	return area
}

func (s *Screen) DrawChanges(dst *image.RGBA, before, after Page, focus int, poster image.Image) []image.Rectangle {
	if before.Title != after.Title || len(before.Rows) != len(after.Rows) || before.Typing != after.Typing {
		return []image.Rectangle{s.Draw(dst, after, focus, poster, time.Now())}
	}
	var changes []image.Rectangle
	if before.Notice != after.Notice {
		area := noticeBounds()
		paint.Fill(dst, area, theme.Background)
		s.fonts.Draw(dst.SubImage(area).(*image.RGBA), image.Pt(theme.Left, theme.BrowserNoticeY), theme.StatusSize, theme.Secondary, after.Notice)
		changes = append(changes, area)
	}
	first := FirstVisible(len(after.Rows), focus)
	for i := first; i < min(first+theme.BrowserRows, len(after.Rows)); i++ {
		if before.Rows[i] != after.Rows[i] {
			changes = append(changes, s.drawRow(dst, after, after.Rows[i], i-first, i == focus))
			if i == focus {
				changes = append(changes, s.DrawDetails(dst, after, focus, poster))
			}
		}
	}
	return changes
}

func (s *Screen) DrawSearchInput(dst *image.RGBA, page Page, before, focus int, queryChanged bool) []image.Rectangle {
	damage := searchkeys.DrawFocus(dst, s.fonts, before, focus)
	if queryChanged {
		damage = append(damage, s.DrawDetails(dst, page, focus, nil))
	}
	return damage
}

func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	return topbar.DrawTime(dst, s.fonts, now)
}

func (s *Screen) drawRow(dst *image.RGBA, page Page, row Row, index int, focused bool) image.Rectangle {
	top := theme.BrowserRowsY + index*theme.BrowserRowHeight
	area := image.Rect(theme.Left, top, theme.Left+theme.BrowserListWidth, top+theme.BrowserRowHeight)
	look := list.Plain
	if focused {
		look = list.Focused
	}
	ink := list.Row(dst, area, look)
	clipped := dst.SubImage(area.Inset(theme.FocusRing)).(*image.RGBA)
	left := area.Min.X + theme.RowPadding
	if row.ArtKey != "" {
		slot := image.Rect(area.Min.X+theme.BrowserThumbInset, top+theme.BrowserThumbInset/2,
			area.Min.X+theme.BrowserThumbInset+theme.BrowserThumbWidth, top+theme.BrowserThumbInset/2+theme.BrowserThumbHeight)
		if thumb := page.Thumbnails[row.ArtKey]; thumb != nil {
			size := thumb.Bounds().Size()
			origin := image.Pt(slot.Min.X+(slot.Dx()-size.X)/2, slot.Min.Y+(slot.Dy()-size.Y)/2)
			draw.Draw(clipped, image.Rectangle{Min: origin, Max: origin.Add(size)}, thumb, thumb.Bounds().Min, draw.Over)
		}
		left = slot.Max.X + theme.BrowserThumbInset
	}
	baseline := top + theme.BrowserLabelY
	if row.Detail == "" {
		baseline = top + theme.BrowserSingleY
	}
	s.fonts.Draw(clipped, image.Pt(left, baseline), theme.BrowserLabelSize, ink, row.Title)
	if row.Detail != "" {
		s.fonts.Draw(clipped, image.Pt(left, top+theme.BrowserDetailY), theme.MinText, theme.Secondary, row.Detail)
	}
	return area
}

// DrawThumbnail redraws only visible rows that use the changed artwork.
func (s *Screen) DrawThumbnail(dst *image.RGBA, page Page, focus int, key string) []image.Rectangle {
	first := FirstVisible(len(page.Rows), focus)
	var damage []image.Rectangle
	for i := first; i < min(first+theme.BrowserRows, len(page.Rows)); i++ {
		if page.Rows[i].ArtKey == key {
			damage = append(damage, s.drawRow(dst, page, page.Rows[i], i-first, i == focus))
		}
	}
	return damage
}

// FirstVisible gives the first row in the viewport for a focused index.
func FirstVisible(length, focus int) int {
	return min(max(0, focus-theme.BrowserRows+1), max(0, length-theme.BrowserRows))
}

func titleBounds() image.Rectangle {
	return image.Rect(theme.Left, theme.BodyTop, theme.Right, theme.BrowserNoticeY-theme.StatusSize)
}

func noticeBounds() image.Rectangle {
	return image.Rect(theme.Left, theme.BrowserNoticeY-theme.StatusSize, theme.Right, theme.BrowserRowsY)
}

func detailsBounds() image.Rectangle {
	return image.Rect(theme.Left+theme.BrowserListWidth+theme.BrowserGutter, theme.BrowserRowsY, theme.Right, theme.BodyBottom)
}
