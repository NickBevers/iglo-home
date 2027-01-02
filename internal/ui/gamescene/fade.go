package gamescene

import (
	"encoding/binary"
	"image"
	"slices"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
)

// A fade goes from the screen as it was to the page as it draws itself now. It
// knows nothing about the page: the old picture is a copy of the screen, and the
// new one is what the page paints on the new background. A pixel that is the same
// in both never changes, so no text and no card stands in a box.
//
// A page draws during a fade as it always does. What it paints then shows at
// once, on the background as far as it has come.

// Kinds of a canvas pixel in a fade.
const (
	still uint8 = iota // the same before and after
	flat               // one colour before and one after
	mixed              // text, an edge or a card
)

const (
	screenRow = theme.Width * 4
	// A fade covers all of the screen, also below the canvas of a scene.
	rows = theme.Height / scale
)

// fade is shared by the stages of one Stills, since only one page is on screen.
type fade struct {
	owner      *Stage // nil when nothing fades
	frame      *image.RGBA
	old, new   *image.RGBA // the screen before and after
	under      *image.RGBA // the old background without anything on it, in canvas pixels
	opening    bool        // the page has not painted the new picture yet
	keep       bool        // old holds the old background in full, until the page is there
	behind     bool        // only the background fades, and the page shows at once
	painted    []image.Rectangle
	spent      time.Duration
	weight     uint32 // of the new picture, from 0 to 256
	box        image.Rectangle
	kinds      [width * rows]uint8
	from, into [width * rows]uint32 // the colours of a flat pixel
}

func newFade() *fade {
	screen := image.Rect(0, 0, theme.Width, theme.Height)
	return &fade{old: image.NewRGBA(screen), new: image.NewRGBA(screen),
		under: image.NewRGBA(image.Rect(0, 0, width, rows)), painted: make([]image.Rectangle, 0, 64)}
}

// mix32 blends two pixels, two channels at a time.
func mix32(a, b, weight uint32) uint32 {
	const low, half = 0x00ff00ff, 0x00800080
	rest := 256 - weight
	redBlue := ((a&low)*rest + (b&low)*weight + half) >> 8 & low
	greenAlpha := ((a>>8&low)*rest + (b>>8&low)*weight + half) &^ low
	return redBlue | greenAlpha
}

// ease maps the time of a fade to the weight of the new picture.
func ease(spent time.Duration) uint32 {
	t := float64(min(spent, theme.GameChange)) / float64(theme.GameChange)
	return uint32(256*t*t*(3-2*t) + .5)
}

// hold starts a fade from the screen. Background paints what is behind the page
// now, and nothing else. With behind only that fades, and what the page draws
// next shows at once.
func (f *fade) hold(owner *Stage, dst *image.RGBA, behind bool, background func(*image.RGBA)) {
	f.settle()
	going := f.owner == owner && f.frame == dst
	background(f.new)
	f.sample(going)
	// Behind a page that goes on fading, paint lays the old background under
	// each part that the page draws.
	if !behind {
		copy(f.old.Pix, dst.Pix)
	} else if !going {
		f.old, f.new = f.new, f.old // a picture stays as sharp as it was
	}
	f.owner, f.frame, f.opening, f.behind, f.keep = owner, dst, !behind, behind, behind && !going
	f.spent, f.weight, f.painted, f.box = 0, 0, f.painted[:0], image.Rectangle{}
}

// end stops a fade. The next full paint shows the page as it is.
func (f *fade) end() {
	if f != nil {
		f.owner, f.frame, f.opening, f.keep, f.painted = nil, nil, false, false, f.painted[:0]
	}
}

// sample keeps the background that new holds, in canvas pixels. A fade that is
// going has its background part of the way.
//
// This and the other loops over pixels run on the goroutine of the page alone.
// The race detector would slow them so much that keys wait for them.
//
//go:norace
func (f *fade) sample(going bool) {
	for y := range rows {
		row, source := f.under.Pix[y*f.under.Stride:], f.new.Pix[y*scale*screenRow:]
		for x := range width {
			pixel := binary.LittleEndian.Uint32(source[x*scale*4:])
			if going {
				pixel = mix32(binary.LittleEndian.Uint32(row[4*x:]), pixel, f.weight)
			}
			binary.LittleEndian.PutUint32(row[4*x:], pixel)
		}
	}
}

// lay puts the old background in an area of the old picture.
//
//go:norace
func (f *fade) lay(area image.Rectangle) {
	for y := area.Min.Y; y < area.Max.Y; y++ {
		row := f.old.Pix[y*screenRow:]
		if y > area.Min.Y && y%scale != 0 { // the same as the row above
			copy(row[4*area.Min.X:4*area.Max.X], f.old.Pix[(y-1)*screenRow+4*area.Min.X:])
			continue
		}
		under := f.under.Pix[y/scale*f.under.Stride:]
		for x := area.Min.X; x < area.Max.X; x++ {
			binary.LittleEndian.PutUint32(row[4*x:], binary.LittleEndian.Uint32(under[x/scale*4:]))
		}
	}
}

// paint is called after a stage has put its background in a part of dst.
func (f *fade) paint(owner *Stage, dst *image.RGBA, area image.Rectangle) {
	if f == nil || f.owner == nil || dst != f.frame {
		return
	}
	if f.owner != owner {
		f.end() // another page has the screen
		return
	}
	area = area.Intersect(f.old.Rect)
	if f.opening || area.Empty() {
		return // all of the page is new
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		from, to := f.old.PixOffset(area.Min.X, y), f.old.PixOffset(area.Max.X, y)
		copy(f.new.Pix[from:to], dst.Pix[from:to])
	}
	if !f.keep {
		f.lay(area)
	}
	f.painted = append(f.painted, area)
}

// settle takes in what was drawn on the frame and shows it at the weight of now.
// Drawn names the areas of which some part was drawn without a stage.
func (f *fade) settle(drawn ...image.Rectangle) {
	if f == nil || f.owner == nil {
		return
	}
	dst := f.frame
	if f.opening {
		f.opening = false
		copy(f.new.Pix, dst.Pix)
		f.sortArea(f.old.Rect)
		copy(dst.Pix, f.old.Pix)
		return
	}
	// Painted areas can overlap. So first take in all that the page drew, and
	// only then mix: both steps give the same when they are done twice.
	for _, area := range f.painted {
		f.take(area, false)
	}
	for _, area := range f.painted {
		f.show(area)
		f.sortArea(area)
	}
	// Elsewhere the frame shows the mix of the two pictures. A pixel that does
	// not was drawn straight on it.
	for _, area := range drawn {
		area = area.Intersect(f.old.Rect)
		if !slices.ContainsFunc(f.painted, area.In) && f.take(area, true) {
			f.sortArea(area)
		}
	}
	if len(f.painted) > 0 {
		f.keep = false
	}
	f.painted = f.painted[:0]
}

// take puts the pixels that were drawn on the frame in both pictures, and says
// whether there were any. In a painted area they differ from the bare new
// background, elsewhere from the mix.
//
//go:norace
func (f *fade) take(area image.Rectangle, mixed bool) (any bool) {
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for i, end := f.old.PixOffset(area.Min.X, y), f.old.PixOffset(area.Max.X, y); i < end; i += 4 {
			// Most of a painted area is bare, so it goes two pixels at a time.
			for !mixed && i+8 <= end && binary.LittleEndian.Uint64(f.frame.Pix[i:]) == binary.LittleEndian.Uint64(f.new.Pix[i:]) {
				i += 8
			}
			if i == end {
				break
			}
			pixel, bare := binary.LittleEndian.Uint32(f.frame.Pix[i:]), binary.LittleEndian.Uint32(f.new.Pix[i:])
			if mixed {
				bare = mix32(binary.LittleEndian.Uint32(f.old.Pix[i:]), bare, f.weight)
			}
			if pixel != bare {
				binary.LittleEndian.PutUint32(f.old.Pix[i:], pixel)
				binary.LittleEndian.PutUint32(f.new.Pix[i:], pixel)
				any = true
			}
		}
	}
	return any
}

// show puts the mix of the two pictures in an area of the frame.
//
//go:norace
func (f *fade) show(area image.Rectangle) {
	for y := area.Min.Y; y < area.Max.Y; y++ {
		i, end := f.old.PixOffset(area.Min.X, y), f.old.PixOffset(area.Max.X, y)
		if f.weight == 0 { // the first picture is the old one
			copy(f.frame.Pix[i:end], f.old.Pix[i:])
			continue
		}
		for ; i < end; i += 4 {
			pixel := mix32(binary.LittleEndian.Uint32(f.old.Pix[i:]), binary.LittleEndian.Uint32(f.new.Pix[i:]), f.weight)
			binary.LittleEndian.PutUint32(f.frame.Pix[i:], pixel)
		}
	}
}

// sortArea says what a fade has to do with the canvas pixels of an area, and
// keeps the box around all that it has to draw.
//
//go:norace
func (f *fade) sortArea(area image.Rectangle) {
	reach := blocks(area)
	for y := reach.Min.Y; y < reach.Max.Y; y++ {
		for x := reach.Min.X; x < reach.Max.X; x++ {
			at, i := y*width+x, y*scale*screenRow+x*scale*4
			a, b := f.old.Pix[i:], f.new.Pix[i:]
			from, into := binary.LittleEndian.Uint32(a), binary.LittleEndian.Uint32(b)
			// A canvas pixel is scale by scale screen pixels, compared two at a time.
			first, last := uint64(from)|uint64(from)<<32, uint64(into)|uint64(into)<<32
			same, plain := true, true
			for row := range scale {
				for n := 0; n < 4*scale; n += 8 {
					one := binary.LittleEndian.Uint64(a[row*screenRow+n:])
					other := binary.LittleEndian.Uint64(b[row*screenRow+n:])
					same = same && one == other
					plain = plain && one == first && other == last
				}
			}
			kind := mixed
			if same {
				kind = still
			} else {
				if plain {
					kind = flat
				}
				f.box = f.box.Union(image.Rect(x, y, x+1, y+1))
			}
			f.kinds[at], f.from[at], f.into[at] = kind, from, into
		}
	}
}

// blocks gives the canvas pixels of all of the screen that an area touches.
func blocks(area image.Rectangle) image.Rectangle {
	return image.Rect(area.Min.X/scale, area.Min.Y/scale, (area.Max.X+scale-1)/scale, (area.Max.Y+scale-1)/scale)
}

// advance draws the next step and gives the part of the screen that it changed.
func (f *fade) advance(passed time.Duration) image.Rectangle {
	f.settle()
	if f.spent == 0 {
		// The page and the start of the fade take longer than a frame. The
		// time counts from when their picture was ready.
		passed = min(passed, theme.GameChangeFrame)
	}
	f.spent += min(max(0, passed), theme.GameChange)
	f.weight = ease(f.spent)
	f.draw()
	box := screen(f.box)
	if f.spent >= theme.GameChange {
		f.end()
	}
	return box
}

//go:norace
func (f *fade) draw() {
	if f.box.Empty() {
		return
	}
	dst, a, b, weight := f.frame.Pix, f.old.Pix, f.new.Pix, f.weight
	var last, lastInto uint32
	var colour uint64
	for y := f.box.Min.Y; y < f.box.Max.Y; y++ {
		top := y * scale * screenRow
		for x := f.box.Min.X; x < f.box.Max.X; x++ {
			at := y*width + x
			switch f.kinds[at] {
			case flat:
				// A run of flat pixels takes one line, copied to the lines below.
				left := x
				for ; x < f.box.Max.X && f.kinds[y*width+x] == flat; x++ {
					at := y*width + x
					if from, into := f.from[at], f.into[at]; from != last || into != lastInto || colour == 0 {
						pixel := uint64(mix32(from, into, weight))
						last, lastInto, colour = from, into, pixel|pixel<<32
					}
					i := top + x*scale*4
					binary.LittleEndian.PutUint64(dst[i:], colour)
					binary.LittleEndian.PutUint64(dst[i+8:], colour)
				}
				first := dst[top+left*scale*4 : top+x*scale*4]
				for row := 1; row < scale; row++ {
					copy(dst[top+row*screenRow+left*scale*4:], first)
				}
				x--
			case mixed:
				for row := range scale {
					i := top + row*screenRow + x*scale*4
					one, other, out := a[i:i+4*scale], b[i:i+4*scale], dst[i:i+4*scale]
					for n := 0; n < 4*scale; n += 4 {
						binary.LittleEndian.PutUint32(out[n:], mix32(binary.LittleEndian.Uint32(one[n:]), binary.LittleEndian.Uint32(other[n:]), weight))
					}
				}
			}
		}
	}
}

// Settle is for the moment before a frame goes to the display, with the areas
// that go there. A page that drew during a fade then shows the step that the
// fade has come to, and what it drew stays.
func (s *Stills) Settle(frame *image.RGBA, drawn ...image.Rectangle) {
	if s.fading != nil && s.fading.frame == frame {
		s.fading.settle(drawn...)
	}
}

// Finish ends a fade on a frame at once, with all of it drawn. It gives the area
// to send to the display, which is empty when nothing faded.
func (s *Stills) Finish(frame *image.RGBA) image.Rectangle {
	f := s.fading
	if f == nil || f.owner == nil || f.frame != frame {
		return image.Rectangle{}
	}
	f.settle()
	f.spent = theme.GameChange
	return f.advance(0)
}
