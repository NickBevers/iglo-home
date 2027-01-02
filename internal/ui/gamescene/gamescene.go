// Package gamescene draws the moving pixel scenes behind the games pages. Each
// console has a place of its own, and a game brings the colours of its box art.
package gamescene

import (
	"encoding/binary"
	"image"
	"slices"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
)

type Place int

const (
	Windmill  Place = iota // Game Boy
	Canyon                 // Game Boy Color
	Waterfall              // Game Boy Advance
	Peaks                  // Nintendo 64
	Harbour                // GameCube
	Bridge                 // Nintendo DS
	Terraces               // Super Nintendo
	Skyline                // Nintendo Entertainment System
	Lanterns               // Famicom Disk System
	Theatre                // Nintendo 3DS
	Igloo                  // search, errors and unknown consoles
	Ridge                  // Wolf apps and pairing with Wolf
	Places
)

// PlaceOf takes the console id of the games catalog.
func PlaceOf(system string) Place {
	switch system {
	case "gb":
		return Windmill
	case "gbc":
		return Canyon
	case "gba":
		return Waterfall
	case "n64":
		return Peaks
	case "gc":
		return Harbour
	case "nds":
		return Bridge
	case "snes":
		return Terraces
	case "nes":
		return Skyline
	case "fds":
		return Lanterns
	case "3ds":
		return Theatre
	}
	return Igloo
}

// Scene gives the colours of the console, which artcolors can change.
func (p Place) Scene() theme.GameScene { return *places[p].scene }

// Frame says how much room the scene gets.
type Frame int

const (
	Page Frame = iota
	Grid       // a low scene above two rows of tiles
	frames
)

func (f Frame) lift() int {
	if f == Grid {
		return theme.GameGridLift
	}
	return 0
}

// Variants is how many positions the sun or moon has. A console page uses 0
// and a game 1 to 3.
const Variants = 4

// Look is one still. Two equal looks give the same pixels.
type Look struct {
	Place   Place
	Palette theme.GamePalette
	Variant int
	Frame   Frame
}

func (l Look) valid() Look {
	if l.Place < 0 || l.Place >= Places {
		l.Place = Igloo
	}
	if l.Frame < 0 || l.Frame >= frames {
		l.Frame = Page
	}
	l.Variant = min(Variants-1, max(0, l.Variant))
	return l
}

// LookOf is a place in the colours of its console.
func LookOf(place Place, frame Frame) Look {
	look := Look{Place: place, Frame: frame}.valid()
	look.Palette = places[look.Place].scene.Inks
	return look
}

// layer is a scene with the poses that are on the screen.
type layer struct {
	scene *Scene
	poses []pose
}

// Stage shows one scene at a time and fades to the next one. The page calls
// Layout and Paint before it draws its text and cards, and Tick for each frame.
// Every time comes from the caller.
type Stage struct {
	Stills *Stills // may be shared

	animated bool
	now      layer
	want     Look
	last     time.Time
	since    time.Time     // when want was selected
	elapsed  time.Duration // of the movement, which stops during a fade
	turn     int
	open     [width * height]bool // where parts can move
	shelf    int
	covered  []image.Rectangle
	regions  [theme.GameRegions]image.Rectangle
	damage   [theme.GameRegions]image.Rectangle
	dirty    []image.Rectangle
}

func NewStage(stills *Stills) *Stage {
	s := &Stage{
		Stills:  stills,
		now:     layer{poses: make([]pose, 0, maxParts)},
		dirty:   make([]image.Rectangle, 0, maxParts),
		covered: make([]image.Rectangle, 0, 16),
	}
	s.Layout(theme.Height, nil)
	return s
}

// maxParts is room for the moving parts of the busiest scene, so that no tick
// has to grow a slice.
const maxParts = 80

// step is the time since the last tick. A clock that jumps gives at most two
// frames and never less than nothing, so a jump cannot stop the movement.
func (s *Stage) step(now time.Time) time.Duration {
	return min(max(0, now.Sub(s.last)), 2*theme.EventFrame)
}

// Layout names the screen areas with text and cards. Nothing moves there, nor
// below the shelf. When they change, the page has to paint itself again in full.
func (s *Stage) Layout(shelf int, covered []image.Rectangle) {
	shelf = min(height, max(0, shelf/scale))
	if shelf == s.shelf && slices.Equal(covered, s.covered) {
		return
	}
	s.shelf, s.covered = shelf, append(s.covered[:0], covered...)
	for i := range s.open {
		s.open[i] = i < shelf*width
	}
	for _, area := range covered {
		area = outward(area)
		for y := area.Min.Y; y < area.Max.Y; y++ {
			clear(s.open[y*width+area.Min.X : y*width+area.Max.X])
		}
	}
}

// outward gives the canvas pixels that a screen area touches.
func outward(area image.Rectangle) image.Rectangle {
	area = area.Intersect(image.Rect(0, 0, width*scale, height*scale))
	return image.Rect(area.Min.X/scale, area.Min.Y/scale, (area.Max.X+scale-1)/scale, (area.Max.Y+scale-1)/scale)
}

// Select names the scene that belongs to the selection. The first one and each
// one without animation shows from the next Paint, and true asks for it.
// Others wait until the selection rests.
func (s *Stage) Select(look Look, now time.Time, animated bool) bool {
	look = look.valid()
	toggled := s.animated != animated
	s.animated = animated
	if s.now.scene == nil || !animated {
		if s.now.scene != nil && s.now.scene.look == look && !toggled {
			s.want = look
			return false
		}
		s.Stills.Cancel()
		s.Cut(look, now)
		return true
	}
	if look != s.want {
		s.want = look
		s.since = now
		s.Stills.Request(s.want) // it paints beside the page
	}
	return false
}

// Cut shows a scene at once, for a page that opens.
func (s *Stage) Cut(look Look, now time.Time) {
	look = look.valid()
	s.want, s.last = look, now
	s.halt() // a page never opens in the colours of another one
	s.now.show(s.Stills.Get(look), s.moment())
}

// Fade takes the background of the page on dst to a look. The page then paints
// itself in full, and all but the background shows at once. Background paints
// what is behind the page now, when that is not the scene of the stage. Without
// animation nothing fades. Scene says that the page draws the new scene. It does
// not when it puts a picture of its own there, and then none is painted.
func (s *Stage) Fade(dst *image.RGBA, look Look, now time.Time, animated, scene bool, background func(*image.RGBA)) {
	look = look.valid()
	s.animated, s.want, s.last = animated, look, now
	var next *Scene
	if scene {
		next = s.Stills.Get(look)
	}
	s.fade(dst, next, true, background)
}

func (s *Stage) fade(dst *image.RGBA, next *Scene, behind bool, background func(*image.RGBA)) {
	if background == nil && s.now.scene != nil {
		background = func(into *image.RGBA) { s.compose(into, into.Rect, false) }
	}
	// A fade reads and writes whole rows of the screen.
	if s.animated && background != nil && dst.Rect == image.Rect(0, 0, theme.Width, theme.Height) && dst.Stride == screenRow {
		s.Stills.room().hold(s, dst, behind, background)
	} else {
		s.halt()
	}
	s.now.show(next, s.moment())
}

// halt ends a fade. The next full paint shows the page as it is.
func (s *Stage) halt() { s.Stills.fading.end() }

func (l *layer) show(scene *Scene, ms float64) {
	l.scene, l.poses = scene, l.poses[:0]
	if scene == nil {
		return
	}
	for i := range scene.movers {
		l.poses = append(l.poses, scene.movers[i].at(ms))
	}
}

func (s *Stage) moment() float64 {
	at := time.Duration(theme.GameStillAt)
	if s.animated {
		at += s.elapsed
	}
	return float64(at) / float64(time.Millisecond)
}

// Paint puts the scene behind a page, or behind a part of it. The page draws
// its text over it.
func (s *Stage) Paint(dst *image.RGBA, area image.Rectangle) {
	if s.now.scene != nil {
		s.compose(dst, area, false)
		s.Painted(dst, area)
	}
}

// Painted is for a page that puts another background than the scene in an area.
func (s *Stage) Painted(dst *image.RGBA, area image.Rectangle) { s.Stills.fading.paint(s, dst, area) }

// Tick draws the next frame. The regions are valid until the next call. When
// page is true a new scene begins: nothing new is on the screen yet, and the
// page has to paint itself again in full.
func (s *Stage) Tick(dst *image.RGBA, now time.Time) (regions []image.Rectangle, page bool) {
	if !s.animated {
		return nil, false
	}
	passed, step := now.Sub(s.last), s.step(now)
	s.last = now
	if now.Before(s.since) {
		s.since = now // the clock went back
	}
	if s.now.scene != nil && s.want != s.now.scene.look && now.Sub(s.since) >= theme.GameRest {
		if next := s.Stills.Ready(s.want); next != nil {
			s.fade(dst, next, false, nil)
			return nil, true
		}
		s.Stills.Request(s.want) // the only tick that takes memory
	}
	if s.Changing() {
		if s.Stills.fading.frame != dst {
			s.halt() // the fade belongs to another frame
			return nil, true
		}
		s.damage[0] = s.Stills.fading.advance(passed)
		if s.damage[0].Empty() {
			return nil, false
		}
		return s.damage[:1], false
	}
	if s.now.scene == nil {
		return nil, false
	}
	s.elapsed += step
	return s.move(dst), false
}

// Look is the newest scene on the screen.
func (s *Stage) Look() Look {
	if s.now.scene == nil {
		return Look{}
	}
	return s.now.scene.look
}

// Changing says that the screen is on its way to a new background.
func (s *Stage) Changing() bool { return s.Stills.fading != nil && s.Stills.fading.owner == s }

// Waiting says that the scene of the selection is not complete yet.
func (s *Stage) Waiting() bool {
	return s.Changing() || s.now.scene != nil && s.want != s.now.scene.look
}

// move draws the parts with a new pose, as far as the regions reach. The rest
// goes first in the next tick.
func (s *Stage) move(dst *image.RGBA) []image.Rectangle {
	l, ms := &s.now, s.moment()
	lift := image.Pt(0, l.scene.look.Frame.lift())
	regions, area, waiting := s.regions[:0], 0, -1
	s.dirty = s.dirty[:0]
	for n := range l.poses {
		i := (s.turn + n) % len(l.poses)
		next := l.scene.movers[i].at(ms)
		if next == l.poses[i] {
			continue
		}
		from, to := s.visible(l.poses[i].box.Sub(lift)), s.visible(next.box.Sub(lift))
		if !from.Empty() && !to.Empty() && !from.Inset(-theme.GameMoverJump).Overlaps(to) {
			next, to = pose{}, image.Rectangle{} // it shows at the new place in the next tick
		}
		change := from.Union(to)
		if !change.Empty() {
			best, growth := -1, change.Dx()*change.Dy()
			alone := growth
			for r, region := range regions {
				u := region.Union(change)
				if g := u.Dx()*u.Dy() - region.Dx()*region.Dy(); best < 0 || g < growth {
					best, growth = r, g
				}
			}
			if best < 0 || len(regions) < theme.GameRegions && growth > 2*alone {
				best, growth = len(regions), alone
			}
			if area > 0 && area+growth > theme.GameTickArea {
				if waiting < 0 {
					waiting = i
				}
				continue
			}
			if best == len(regions) {
				regions = append(regions, change)
			} else {
				regions[best] = regions[best].Union(change)
			}
			area += growth
			s.dirty = append(s.dirty, change)
		}
		l.poses[i] = next
	}
	s.turn = max(0, waiting)
	for _, change := range s.dirty {
		s.compose(dst, screen(change), true)
	}
	return s.report(regions)
}

func (s *Stage) report(regions []image.Rectangle) []image.Rectangle {
	for i, region := range regions {
		s.damage[i] = screen(region)
	}
	return s.damage[:len(regions)]
}

func screen(area image.Rectangle) image.Rectangle {
	return image.Rectangle{Min: area.Min.Mul(scale), Max: area.Max.Mul(scale)}
}

// visible cuts a box to the part that can move, and is empty when a covered
// area hides all of it.
func (s *Stage) visible(area image.Rectangle) image.Rectangle {
	area = area.Intersect(image.Rect(0, 0, width, s.shelf))
	for _, c := range s.covered {
		if area.In(outward(c)) {
			return image.Rectangle{}
		}
	}
	return area
}

// compose draws the still and its moving parts in a screen area. With onlyOpen
// it leaves text and cards alone.
func (s *Stage) compose(dst *image.RGBA, area image.Rectangle, onlyOpen bool) {
	area = area.Intersect(dst.Rect).Intersect(image.Rect(0, 0, theme.Width, theme.Height))
	source := s.now.scene.still
	for y := area.Min.Y; y < area.Max.Y; {
		row := dst.Pix[dst.PixOffset(area.Min.X, y):][:4*area.Dx()]
		if y >= height*scale {
			for i := 0; i < len(row); i += 4 {
				row[i], row[i+1], row[i+2], row[i+3] = theme.EventInk.R, theme.EventInk.G, theme.EventInk.B, 255
			}
			for y++; y < area.Max.Y; y++ {
				copy(dst.Pix[dst.PixOffset(area.Min.X, y):], row)
			}
			break
		}
		at := y / scale
		open := s.open[at*width:][:width]
		end := min(area.Max.Y, (at+1)*scale)
		closed := false
		for x := area.Min.X; x < area.Max.X; {
			column := x / scale
			stop := min(area.Max.X, (column+1)*scale)
			if onlyOpen && !open[column] {
				closed = true
				x = stop
				continue
			}
			pixel := binary.LittleEndian.Uint32(source.Pix[at*source.Stride+4*column:])
			for ; x < stop; x++ {
				binary.LittleEndian.PutUint32(row[4*(x-area.Min.X):], pixel)
			}
		}
		for y++; y < end; y++ {
			below := dst.Pix[dst.PixOffset(area.Min.X, y):][:len(row)]
			if !closed {
				copy(below, row)
				continue
			}
			for i := 0; i < len(row); i += 4 {
				if open[(area.Min.X+i/4)/scale] {
					copy(below[i:i+4], row[i:])
				}
			}
		}
	}
	s.now.draw(dst, area, &s.open)
}

func (l *layer) draw(dst *image.RGBA, area image.Rectangle, open *[width * height]bool) {
	look := &l.scene.look
	p := pen{dst: dst, clip: area, open: open, veil: &veils[look.Frame], lift: look.Frame.lift()}
	reach := outward(area)
	for i := range l.poses {
		if l.poses[i].box.Sub(image.Pt(0, p.lift)).Overlaps(reach) {
			l.scene.movers[i].draw(&p, l.poses[i])
		}
	}
}

// Variant spreads games over the positions of the sun or moon.
func Variant(game string) int {
	sum := uint32(0)
	for _, b := range []byte(game) {
		sum = sum*31 + uint32(b)
	}
	return 1 + int(sum%(Variants-1))
}
