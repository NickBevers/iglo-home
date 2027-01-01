package filmgallery

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmpage"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

// seriesFixture has its entries in the order seasons, buttons, episodes.
func seriesFixture(seasons, episodes int) (browser.Page, Layout) {
	page := browser.Page{Section: "Films and series", Title: "The Show", Thumbnails: map[string]image.Image{}}
	for i := range seasons {
		page.Rows = append(page.Rows, browser.Row{Title: fmt.Sprintf("Season %d", i+1)})
	}
	series := &Series{Poster: "poster", Backdrop: "backdrop", Metadata: []string{"Series"}, Overview: "About the series."}
	if episodes > 0 {
		series.ActionCount = 2
		page.Rows = append(page.Rows, browser.Row{Title: "Resume E1"}, browser.Row{Title: "From the start"})
	}
	for i := range episodes {
		page.Rows = append(page.Rows, browser.Row{Title: strings.Repeat("Long name ", i), Kind: "Episode", Detail: fmt.Sprintf("Episode %d · 50 min", i+1),
			ArtKey: fmt.Sprintf("e%d", i), Progress: float64(i%3) / 4, Watched: i == 2})
		series.EpisodeOverviews = append(series.EpisodeOverviews, strings.Repeat("What happens. ", i*20))
	}
	if episodes == 0 {
		page.Notice = "No episodes available."
	}
	return page, Layout{Navigation: seasons, TabsOnly: true, Series: series}
}

func flat(ink color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 324, 182))
	draw.Draw(img, img.Rect, image.NewUniform(ink), image.Point{}, draw.Src)
	return img
}

func TestSeriesUpdateMatchesAFullDraw(t *testing.T) {
	canvas, err := filmpage.New(&gamescene.Stills{})
	if err != nil {
		t.Fatal(err)
	}
	full, err := filmpage.New(&gamescene.Stills{})
	if err != nil {
		t.Fatal(err)
	}
	for _, shape := range [][2]int{{12, 14}, {1, 2}, {1, 0}, {0, 0}} {
		page, layout := seriesFixture(shape[0], shape[1])
		screen, fresh := NewSeriesPage(canvas), NewSeriesPage(full)
		screen.Now = time.Date(2027, 1, 1, 20, 42, 0, 0, time.UTC)
		fresh.Now, screen.Back, fresh.Back = screen.Now, "Home", "Home"
		got, want := image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds())
		focus := 0
		screen.Draw(got, page, layout, focus)
		check := func(step string) {
			t.Helper()
			screen.Update(got, page, layout, focus)
			fresh.Draw(want, page, layout, focus)
			if !slices.Equal(got.Pix, want.Pix) {
				t.Fatalf("%v %s, focus %d: differs from a full draw", shape, step, focus)
			}
		}
		keys := []input.Kind{input.Down, input.Down, input.Right, input.Right, input.Right, input.Right, input.Right, input.Right, input.Up, input.Right, input.Right, input.Right, input.Right, input.Right, input.Up, input.Right, input.Down, input.Down}
		for _, key := range keys {
			focus = layout.Move(len(page.Rows), focus, key)
			layout.FollowNav(focus)
			if len(page.Rows) > 0 {
				layout.GridFirst, _ = layout.Visible(len(page.Rows), focus)
			}
			check("key")
		}
		page.Thumbnails["e0"] = flat(color.RGBA{30, 90, 160, 255})
		check("episode picture")
		page.Thumbnails["poster"] = flat(color.RGBA{40, 160, 90, 255})
		check("poster")
		page.Thumbnails["backdrop"] = filmpage.Fade(context.Background(), flat(color.RGBA{200, 90, 40, 255}), filmpage.Veil{From: 540, End: 821})
		check("backdrop")
		page.Notice = "Loading"
		check("notice")
		screen.Header, fresh.Header = filmpage.AtHome, filmpage.AtHome
		check("header")
		for _, one := range screen.shown.buttons {
			if one.focused {
				t.Fatal("a button keeps the focus under the header")
			}
		}
		for _, one := range screen.shown.cards {
			if one.focused {
				t.Fatal("a card keeps the focus under the header")
			}
		}
		if screen.shown.keys[0].Action != "Home" {
			t.Fatalf("keys = %v", screen.shown.keys)
		}
	}
}

func TestSeriesRowsFromTheTop(t *testing.T) {
	page, layout := seriesFixture(3, 4)
	count, first := len(page.Rows), 5
	layout.Active = 1
	for _, c := range []struct {
		from int
		key  input.Kind
		want int
	}{
		{3, input.Up, 3}, {3, input.Down, 1}, {1, input.Down, first}, {1, input.Up, 3},
		{first, input.Up, 1}, {first, input.Left, first}, {first, input.Right, first + 1}, {count - 1, input.Right, count - 1},
	} {
		if got := layout.Move(count, c.from, c.key); got != c.want {
			t.Fatalf("Move(%d, %v) = %d, want %d", c.from, c.key, got, c.want)
		}
	}
}
