package filmgallery

import (
	"image"
	"slices"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmpage"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// SeriesPage draws the page of a series over its own artwork. The caller sets
// Now, Animated and Back before it draws.
type SeriesPage struct {
	Now      time.Time
	Animated bool
	Back     string                // where the Back key goes
	Header   filmpage.HeaderButton // has the keys instead of the page
	Settings bool                  // the header has a Settings button

	canvas *filmpage.Canvas
	mask   *image.RGBA
	shown  seriesState
	damage []image.Rectangle
}

func NewSeriesPage(canvas *filmpage.Canvas) *SeriesPage {
	return &SeriesPage{canvas: canvas, mask: hero.TileMask()}
}

type seriesButton struct {
	label   string
	focused bool
}

type seriesPill struct {
	name              string
	selected, focused bool
}

type seriesCard struct {
	row     browser.Row
	art     image.Image
	focused bool
}

// seriesState is all that can change, part by part.
type seriesState struct {
	crumbs                  []string
	meta                    []string
	title, overview, notice string
	buttons                 []seriesButton
	pills                   []seriesPill
	before, after           bool // more seasons to that side
	cards                   []seriesCard
	keys                    []hints.Hint
}

var (
	// A letter can reach a little to the left of its line.
	seriesHead    = image.Rect(theme.Left-theme.GameTilePad, theme.HeaderBaseline+theme.HeaderSpacing, theme.Left+theme.EventTextWidth, theme.FilmSeriesActionY)
	seriesButtons = image.Rect(theme.Left, theme.FilmSeriesActionY, theme.Right, theme.FilmSeriesActionY+theme.EventActionHeight)
	seriesSeasons = image.Rect(theme.Left, theme.FilmSeriesSeasonY, theme.Right, theme.FilmSeriesSeasonY+theme.GameGroupHeight)
	seriesShelf   = image.Rect(theme.Left, theme.FilmSeriesCardTop, theme.Right, theme.HomeTileBottom).Inset(-hero.RingReach)
)

func seriesPlace(i int) image.Rectangle {
	x := theme.Left + i*(theme.HomeTileWidth+theme.HomeTileGap)
	return image.Rect(x, theme.FilmSeriesCardTop, x+theme.HomeTileWidth, theme.FilmSeriesCardTop+theme.HomeTileHeight)
}

func (p *SeriesPage) state(page browser.Page, layout Layout, focus int) (v seriesState) {
	series := layout.Series
	body := p.Header == filmpage.NoButton
	v.crumbs = []string{page.Section, page.Title}
	v.meta, v.title, v.overview, v.notice = series.Metadata, page.Title, series.Overview, page.Notice
	first := layout.Navigation + series.ActionCount
	if i := focus - first; i >= 0 && i < len(series.EpisodeOverviews) && strings.TrimSpace(series.EpisodeOverviews[i]) != "" {
		v.overview = series.EpisodeOverviews[i]
	}
	for i := layout.Navigation; i < min(first, len(page.Rows)); i++ {
		v.buttons = append(v.buttons, seriesButton{page.Rows[i].Title, i == focus && body})
	}
	end := min(layout.Navigation, layout.NavFirst+theme.FilmSeriesNavCount)
	for i := layout.NavFirst; i < end; i++ {
		v.pills = append(v.pills, seriesPill{page.Rows[i].Title, i == layout.Active, i == focus && body})
	}
	v.before, v.after = layout.NavFirst > 0, end < layout.Navigation
	from, to := layout.Visible(len(page.Rows), focus)
	for i := from; i < to; i++ {
		row := page.Rows[i]
		v.cards = append(v.cards, seriesCard{row, page.Thumbnails[row.ArtKey], i == focus && body})
	}
	if !body {
		v.keys = filmpage.HeaderKeys(p.Header, p.Settings)
		return v
	}
	v.keys = []hints.Hint{{Key: "Arrows", Action: "Choose"}}
	if focus >= 0 && focus < len(page.Rows) {
		action := page.Rows[focus].Title
		switch {
		case focus < layout.Navigation:
			action = "Show season"
		case focus >= first && page.Rows[focus].Kind == "Episode":
			action = "Open episode"
		case focus >= first:
			action = "Open"
		}
		v.keys = append(v.keys, hints.Hint{Key: "OK", Action: action})
	}
	if p.Back != "" {
		v.keys = append(v.keys, hints.Hint{Key: "Back", Action: hero.Fit(p.canvas.Type.Regular, theme.HintSize, theme.EventTextWidth, p.Back)})
	}
	return v
}

// show picks the background and says whether all of it changed.
func (p *SeriesPage) show(page browser.Page, layout Layout) bool {
	series := layout.Series
	backdrop, _ := page.Thumbnails[series.Backdrop].(*image.RGBA)
	return p.canvas.Show(backdrop, page.Thumbnails[series.Poster], theme.FilmSeriesSeasonY, []image.Rectangle{
		image.Rect(0, 0, theme.GameTextEnd*theme.EventScale, theme.Height), seriesButtons, filmpage.HeaderArea(),
	}, p.Now, p.Animated)
}

// Draw replaces the whole screen.
func (p *SeriesPage) Draw(dst *image.RGBA, page browser.Page, layout Layout, focus int) image.Rectangle {
	p.show(page, layout)
	p.full(dst, p.state(page, layout, focus))
	return dst.Rect
}

func (p *SeriesPage) full(dst *image.RGBA, state seriesState) {
	p.shown = state
	p.canvas.Paint(dst, dst.Rect)
	p.canvas.Header(dst, state.crumbs, p.Now)
	p.drawHead(dst)
	p.drawButtons(dst)
	p.drawSeasons(dst)
	p.drawShelf(dst)
	hints.DrawOn(dst, p.canvas.Type.Regular, theme.EventInk, state.keys)
}

// Update draws the parts that differ from what is on the screen. The regions
// are valid until the next call.
func (p *SeriesPage) Update(dst *image.RGBA, page browser.Page, layout Layout, focus int) []image.Rectangle {
	full := p.show(page, layout)
	before, after := p.shown, p.state(page, layout, focus)
	p.damage = p.damage[:0]
	if full || !slices.Equal(before.crumbs, after.crumbs) {
		p.full(dst, after)
		return append(p.damage, dst.Rect)
	}
	p.shown = after
	renew := func(area image.Rectangle, draw func()) {
		p.canvas.Paint(dst, area)
		draw()
		p.damage = append(p.damage, area)
	}
	if !slices.Equal(before.meta, after.meta) || before.title != after.title || before.overview != after.overview {
		renew(seriesHead, func() { p.drawHead(dst) })
	}
	if !slices.Equal(before.buttons, after.buttons) || before.notice != after.notice {
		renew(seriesButtons, func() { p.drawButtons(dst) })
	}
	if !slices.Equal(before.pills, after.pills) || before.before != after.before || before.after != after.after {
		renew(seriesSeasons, func() { p.drawSeasons(dst) })
	}
	if len(before.cards) != len(after.cards) || len(after.cards) == 0 && before.notice != after.notice {
		renew(seriesShelf, func() { p.drawShelf(dst) })
	} else {
		for i := range after.cards {
			if before.cards[i] != after.cards[i] {
				renew(hero.TileCell(seriesPlace(i)), func() { p.drawCard(dst, i) })
			}
		}
	}
	if !slices.Equal(before.keys, after.keys) {
		p.damage = append(p.damage, hints.DrawOn(dst, p.canvas.Type.Regular, theme.EventInk, after.keys))
	}
	return p.damage
}

// DrawTime replaces the date and the time.
func (p *SeriesPage) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	p.Now = now
	return p.canvas.DrawTime(dst, now)
}

func (p *SeriesPage) drawHead(dst *image.RGBA) {
	kit := p.canvas.Type
	p.canvas.Meta(dst, theme.EventMetaY, p.shown.meta)
	size, lead, lines := kit.Title(p.shown.title, theme.HomeTitles, 2)
	for i, line := range lines {
		kit.Bold.Draw(dst, image.Pt(theme.Left, theme.FilmSeriesTitleY-(len(lines)-1-i)*lead), size, theme.Text, line)
	}
	if p.shown.overview == "" {
		return
	}
	for i, line := range hero.Wrap(kit.Regular, theme.MinText, theme.EventTextWidth, theme.FilmSeriesLines, p.shown.overview) {
		kit.Regular.Draw(dst, image.Pt(theme.Left, theme.FilmSeriesDetailY+i*theme.FilmSeriesLine), theme.MinText, theme.EventNote, line)
	}
}

// drawButtons writes the notice beside the buttons. Without episodes it stands
// where they would be.
func (p *SeriesPage) drawButtons(dst *image.RGBA) {
	x := theme.Left
	for _, button := range p.shown.buttons {
		x = p.canvas.Button(dst, image.Pt(x, theme.FilmSeriesActionY), button.focused, button.label).Max.X + theme.FilmButtonGap
	}
	if p.shown.notice == "" || len(p.shown.cards) == 0 {
		return
	}
	fonts := p.canvas.Type.Regular
	middle := theme.FilmSeriesActionY + theme.EventActionHeight/2
	fonts.Draw(dst, image.Pt(x, fonts.CenteredBaseline(theme.MinText, middle, "R")), theme.MinText, theme.EventNote,
		hero.Fit(fonts, theme.MinText, theme.Right-x, p.shown.notice))
}

func (p *SeriesPage) drawSeasons(dst *image.RGBA) {
	kit, count := p.canvas.Type, theme.FilmSeriesNavCount
	// Names that are too long for their share of the row are cut.
	room := (theme.Right-theme.Left-theme.FilmSeriesPillRoom-(count-1)*theme.GameGroupGap)/count - 2*theme.GameGroupPad
	x := theme.Left
	for _, pill := range p.shown.pills {
		name := hero.Fit(kit.Bold, theme.GameGroupText, room, pill.name)
		area := image.Rect(x, seriesSeasons.Min.Y, x+kit.PillWidth(name), seriesSeasons.Max.Y)
		kit.Pill(dst, area, p.canvas.Accent(), pill.selected, pill.focused, name)
		x = area.Max.X + theme.GameGroupGap
	}
	if p.shown.before || p.shown.after {
		hero.Chevrons(dst, theme.Right-theme.GameArrowsInset, theme.FilmSeriesSeasonY+theme.GameGroupHeight/2+theme.EventChevron,
			p.canvas.Accent(), p.shown.before, p.shown.after)
	}
}

func (p *SeriesPage) drawShelf(dst *image.RGBA) {
	for i := range p.shown.cards {
		p.drawCard(dst, i)
	}
	if len(p.shown.cards) > 0 || p.shown.notice == "" {
		return
	}
	area := image.Rect(theme.Left, theme.FilmSeriesCardTop, theme.Right, theme.FilmSeriesCardTop+theme.HomeTileHeight)
	paint.Outlined(dst, area, theme.HomeTileRadius, theme.EventCardBorder, theme.EventCardEdge, theme.EventCard)
	fonts := p.canvas.Type.Regular
	fonts.Draw(dst, image.Pt(area.Min.X+theme.HomeCardInset, fonts.CenteredBaseline(theme.MinText, (area.Min.Y+area.Max.Y)/2, "R")),
		theme.MinText, theme.EventMuted, hero.Fit(fonts, theme.MinText, area.Dx()-2*theme.HomeCardInset, p.shown.notice))
}

// drawCard shows an episode as its number over its name.
func (p *SeriesPage) drawCard(dst *image.RGBA, i int) {
	card := p.shown.cards[i]
	row := card.row
	tile := hero.Tile{Art: card.art, Name: row.Title, Detail: row.Detail, Progress: row.Progress, Focused: card.focused, DetailInk: theme.EventMuted}
	if row.Kind == "Episode" && strings.HasPrefix(row.Detail, "Episode ") {
		tile.Name, tile.Detail = row.Detail, row.Title
	}
	// The summary is the position of an episode whose length is not known.
	if tile.Watched = row.Watched; !row.Watched {
		tile.Tag = row.Summary
	}
	p.canvas.Type.DrawTile(dst, seriesPlace(i), p.mask, p.canvas.Accent(), tile)
}
