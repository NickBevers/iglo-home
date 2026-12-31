package gamehome

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

// The page of a game shows the art in its own shape, without the bars.
func TestFrontHasTheShapeOfTheArt(t *testing.T) {
	ink := color.RGBA{R: 200, G: 30, B: 30, A: 255}
	for _, size := range []image.Point{{300, 300}, {300, 214}, {215, 300}, {299, 101}, {20, 216}, {3, 300}, {300, 4}} {
		front := tile(t, "gba", ink, size).Front()
		got, side := front.Size(), theme.GameTileSize
		if max(got.X, got.Y) != side || min(got.X, got.Y) < 1 || min(size.X, size.Y) > 20 && abs(got.X*size.Y-got.Y*size.X) > 2*max(size.X, size.Y) {
			t.Errorf("%v became %v", size, got)
		}
		dst := image.NewRGBA(image.Rect(0, 0, 400, 400))
		front.Draw(dst, image.Pt(50, 60))
		for y := range 400 {
			for x := range 400 {
				spot := dst.RGBAAt(x, y)
				if !image.Pt(x, y).In(image.Rectangle{Max: got}.Add(image.Pt(50, 60))) && spot.A > 0 {
					t.Fatalf("%v: ink outside at %d,%d", size, x, y)
				}
				if spot.A > 0 && spot.R < 180 {
					t.Fatalf("%v: a bar shows at %d,%d: %v", size, x, y, spot)
				}
			}
		}
	}
}

func abs(n int) int { return max(n, -n) }

// A list hands over a scaled cover with empty bars. Its colours are there at
// once and stay when the tile is ready.
func TestCoverTileKeepsTheTint(t *testing.T) {
	cover := tile(t, "gba", color.RGBA{R: 30, G: 160, B: 60, A: 255}, image.Pt(300, 200)).Cover
	quick, plain := TintOf("gba", cover, look("gba")), look("gba")
	if quick == plain {
		t.Fatal("no colours from the cover")
	}
	made := CoverTile("gba", cover)
	if made.Tint(plain) != quick {
		t.Error("the colours change when the tile is ready")
	}
	if got := made.Front().Size(); got.X != theme.GameTileSize || abs(got.Y-theme.GameTileSize*2/3) > 2 {
		t.Errorf("size %v", got)
	}
	grey := artwork.Contained(image.NewGray(image.Rect(0, 0, 9, 9)), image.Pt(90, 90))
	if TintOf("gba", grey, plain) != plain {
		t.Error("grey art changed the colours")
	}
	empty := image.NewRGBA(image.Rect(0, 0, 40, 40)) // must not run off its edge
	CoverTile("gba", empty).Front()
}

// Without animation the scene follows a moment later. The page of a game can cut
// that short, and then the scene of that game must not stay.
func TestTheSceneComesBackFromAGame(t *testing.T) {
	for _, animated := range []bool{false, true} {
		s, dst := newScreen(t)
		view := listView(t, Matches, 6, false)
		view.Animated = animated
		first := view.look()
		s.Draw(dst, view)
		other := gamescene.LookOf(gamescene.Harbour, gamescene.Page)
		view.Rows[Matches][1].Look, view.Rows[Matches][1].Art = other, ""
		moved := view.on(1)
		s.DrawChange(dst, view, moved)
		s.Stage().Cut(moved.look(), view.Now) // the page of the game
		s.Draw(dst, moved)
		s.DrawChange(dst, moved, view)
		for range 200 {
			view.Now = view.Now.Add(theme.EventFrame)
			if _, page := s.Advance(dst, view.Now); page {
				s.Draw(dst, view)
			}
			time.Sleep(time.Millisecond / 2)
		}
		if s.stage.Look() != first || s.Waiting() {
			t.Errorf("animated %v: the scene of the other game stays", animated)
		}
	}
}
