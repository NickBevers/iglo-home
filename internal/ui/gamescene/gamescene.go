// Package gamescene draws the moving pixel scenes behind the games pages. Each
// console has a place of its own, and a game brings the colours of its box art.
package gamescene

import (
	"cmp"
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

// Flags of a canvas pixel. Fresh ones show the new scene of a change.
const (
	open uint8 = 1 << iota
	fresh
)

// layer is a scene with the poses that are on the screen.
type layer struct {
	scene *Scene
	poses []pose
}

// Stage shows one scene at a time and moves to the next one. The page calls
// Layout and Paint before it draws its text and cards, and Tick for each frame.
// Every time comes from the caller.
type Stage struct {
	Stills *Stills // may be shared

	animated bool
	now, old layer // old is set during a change
	want     Look
	last     time.Time
	since    time.Time     // when want was selected
	elapsed  time.Duration // of the movement, which stops during a change
	runs     []run
	landed   int           // runs on the screen
	changing time.Duration // since the change began
	turn     int
	flags    [width * height]uint8
	shelf    int
	covered  []image.Rectangle
	regions  [theme.GameRegions]image.Rectangle
	damage   [theme.GameRegions]image.Rectangle
	dirty    []image.Rectangle
}

func NewStage(stills *Stills) *Stage {
	const across = (width - theme.GameTextEnd + theme.GameTile*theme.GameRunMin - 1) / (theme.GameTile * theme.GameRunMin)
	s := &Stage{
		Stills:  stills,
		now:     layer{poses: make([]pose, 0, maxParts)},
		old:     layer{poses: make([]pose, 0, maxParts)},
		dirty:   make([]image.Rectangle, 0, maxParts),
		runs:    make([]run, 0, across*(height+theme.GameTile-1)/theme.GameTile),
		covered: make([]image.Rectangle, 0, 16),
	}
	s.Layout(theme.Height, nil)
	return s
}

// maxParts is room for the moving parts of the busiest scene, so that no tick
// has to grow a slice.
const maxParts = 80

// step is the time since the last tick. A clock that jumps gives at most two
// frames and never less than nothing, so a jump cannot stop or skip a change.
func (s *Stage) step(now time.Time) time.Duration {
	return min(max(0, now.Sub(s.last)), 2*theme.EventFrame)
}

// Layout names the screen areas with text and cards. Nothing moves there, nor
// below the shelf. When they change, the page has to paint itself again in full.
// During a change the closed parts take the new scene with that paint.
func (s *Stage) Layout(shelf int, covered []image.Rectangle) {
	shelf = min(height, max(0, shelf/scale))
	if shelf == s.shelf && slices.Equal(covered, s.covered) {
		return
	}
	s.shelf, s.covered = shelf, append(s.covered[:0], covered...)
	for i := range s.flags {
		if i < shelf*width {
			s.flags[i] |= open
		} else {
			s.flags[i] = fresh
		}
	}
	for _, area := range covered {
		area = outward(area)
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				s.flags[y*width+x] = fresh
			}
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
		if s.now.scene != nil && s.now.scene.look == look && s.old.scene == nil && !toggled {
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
	s.old.scene, s.runs = nil, s.runs[:0]
	s.now.show(s.Stills.Get(look), s.moment())
	s.refresh()
}

func (s *Stage) refresh() {
	for i := range s.flags {
		s.flags[i] |= fresh
	}
}

func (l *layer) show(scene *Scene, ms float64) {
	l.scene, l.poses = scene, l.poses[:0]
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
	}
}

// Tick draws the next frame. The regions are valid until the next call. When
// page is true a new scene begins: nothing is drawn yet, and the page has to
// paint itself again in full.
func (s *Stage) Tick(dst *image.RGBA, now time.Time) (regions []image.Rectangle, page bool) {
	if s.now.scene == nil || !s.animated {
		return nil, false
	}
	step := s.step(now)
	s.last = now
	if now.Before(s.since) {
		s.since = now // the clock went back
	}
	if s.want != s.now.scene.look && now.Sub(s.since) >= theme.GameRest {
		if next := s.Stills.Ready(s.want); next != nil {
			s.begin(next)
			return nil, true
		}
		s.Stills.Request(s.want) // the only tick that takes memory
	}
	if s.old.scene != nil {
		if s.want != s.now.scene.look {
			return nil, false // nobody waits for this scene any more
		}
		s.changing += step
		return s.change(dst), false
	}
	s.elapsed += step
	return s.move(dst), false
}

// Look is the newest scene on the screen.
func (s *Stage) Look() Look { return s.now.scene.look }

// Changing says that a new scene is on its way in.
func (s *Stage) Changing() bool { return s.old.scene != nil }

// Waiting says that the scene of the selection is not complete yet.
func (s *Stage) Waiting() bool {
	return s.now.scene != nil && (s.old.scene != nil || s.want != s.now.scene.look)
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

// run is a short row of tiles that lands in one piece.
type run struct {
	area  image.Rectangle
	order float64
}

// begin puts the new scene behind the text at once, since the page draws that
// again anyway. The rest follows in runs of tiles, from the text outward. Of a
// change that did not end, the scene with most of the screen stays behind it.
func (s *Stage) begin(next *Scene) {
	if s.old.scene == nil || s.mostlyNew() {
		s.old, s.now = s.now, s.old
	}
	if s.old.scene.look == next.look { // back before the other one was there
		s.old, s.now = s.now, s.old
		s.settle()
		return
	}
	s.now.show(next, s.moment())
	zone := image.Rect(theme.GameTextEnd, theme.GameChangeTop, width, min(s.shelf, theme.GameChangeEnd))
	if next.look.Frame == Grid || s.old.scene.look.Frame == Grid {
		zone.Min.Y, zone.Max.Y = 0, min(s.shelf, theme.GameGridEnd)
	}
	if zone.Empty() {
		zone = image.Rectangle{}
	}
	s.refresh()
	s.runs, s.landed, s.changing = s.runs[:0], 0, 0
	order := painter{seed: 7}
	for y := zone.Min.Y; y < zone.Max.Y; y += theme.GameTile {
		for x := zone.Min.X; x < zone.Max.X; {
			long := theme.GameTile * (theme.GameRunMin + int(order.rand()*(theme.GameRunMax-theme.GameRunMin+1)))
			area := s.visible(image.Rect(x, y, x+long, y+theme.GameTile).Intersect(zone))
			if !area.Empty() {
				s.runs = append(s.runs, run{area, float64(x) + order.rand()*theme.GameTileSpread})
			}
			x += long
		}
	}
	slices.SortFunc(s.runs, func(a, b run) int { return cmp.Compare(a.order, b.order) })
	for _, r := range s.runs {
		s.mark(r.area, false)
	}
	if len(s.runs) == 0 {
		s.settle()
	}
}

// mostlyNew says that the scene that comes in fills half of what moves.
func (s *Stage) mostlyNew() bool {
	balance := 0
	for _, flag := range s.flags {
		switch flag {
		case open:
			balance--
		case open | fresh:
			balance++
		}
	}
	return balance >= 0
}

func (s *Stage) settle() {
	s.old.scene = nil
	s.refresh()
}

func (s *Stage) mark(area image.Rectangle, shown bool) {
	for y := area.Min.Y; y < area.Max.Y; y++ {
		row := s.flags[y*width:][:width]
		for x := area.Min.X; x < area.Max.X; x++ {
			if shown {
				row[x] |= fresh
			} else if row[x]&open != 0 {
				row[x] &^= fresh
			}
		}
	}
}

// change lands the runs that are due by the clock. After a late tick they share
// the regions, so that the change still ends in time.
func (s *Stage) change(dst *image.RGBA) []image.Rectangle {
	due := min(len(s.runs), int(time.Duration(len(s.runs))*s.changing/theme.GameChange))
	regions := s.regions[:0]
	for ; s.landed < due; s.landed++ {
		// The layout may have changed since the run was planned.
		area := s.visible(s.runs[s.landed].area)
		if area.Empty() {
			continue
		}
		s.mark(area, true)
		s.compose(dst, screen(area), true)
		if len(regions) < theme.GameRegions {
			regions = append(regions, area)
			continue
		}
		best, growth := 0, 0
		for r, region := range regions {
			u := region.Union(area)
			if g := u.Dx()*u.Dy() - region.Dx()*region.Dy(); r == 0 || g < growth {
				best, growth = r, g
			}
		}
		regions[best] = regions[best].Union(area)
	}
	if s.landed == len(s.runs) {
		s.settle()
	}
	return s.report(regions)
}

// compose draws the still and its moving parts in a screen area. With onlyOpen
// it leaves text and cards alone.
func (s *Stage) compose(dst *image.RGBA, area image.Rectangle, onlyOpen bool) {
	area = area.Intersect(dst.Rect).Intersect(image.Rect(0, 0, theme.Width, theme.Height))
	new := s.now.scene.still
	old := new
	if s.old.scene != nil {
		old = s.old.scene.still
	}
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
		flags := s.flags[at*width:][:width]
		end := min(area.Max.Y, (at+1)*scale)
		closed := false
		for x := area.Min.X; x < area.Max.X; {
			column := x / scale
			stop := min(area.Max.X, (column+1)*scale)
			flag := flags[column]
			if onlyOpen && flag&open == 0 {
				closed = true
				x = stop
				continue
			}
			source := new
			if flag&fresh == 0 {
				source = old
			}
			pixel := source.Pix[at*source.Stride+4*column:][:4]
			for ; x < stop; x++ {
				copy(row[4*(x-area.Min.X):], pixel)
			}
		}
		for y++; y < end; y++ {
			below := dst.Pix[dst.PixOffset(area.Min.X, y):][:len(row)]
			if !closed {
				copy(below, row)
				continue
			}
			for i := 0; i < len(row); i += 4 {
				if flags[(area.Min.X+i/4)/scale]&open != 0 {
					copy(below[i:i+4], row[i:])
				}
			}
		}
	}
	if s.old.scene != nil {
		s.old.draw(dst, area, &s.flags, open)
	}
	s.now.draw(dst, area, &s.flags, open|fresh)
}

func (l *layer) draw(dst *image.RGBA, area image.Rectangle, flags *[width * height]uint8, want uint8) {
	look := &l.scene.look
	p := pen{dst: dst, clip: area, flags: flags, want: want, veil: &veils[look.Frame], lift: look.Frame.lift()}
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
