package gamescene

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/vector"

	"github.com/NickBevers/iglo-home/internal/theme"
)

type Icon int

const (
	GameBoyIcon Icon = iota
	ColorIcon
	AdvanceIcon
	Nintendo64Icon
	GameCubeIcon
	DSIcon
	SuperNintendoIcon
	NintendoIcon
	DiskIcon
	FoldIcon
	AppsIcon // Wolf apps and unknown consoles
	StartIcon
	CheckpointsIcon
	EventSaveIcon
	EventsIcon
	BackupsIcon
	RemoveIcon
	SearchIcon
	SaveIcon
	ClockIcon
	ArrowIcon
	RefreshIcon
	VersionsIcon
	DiceIcon
	KeyIcon
	PadIcon
	DeskIcon
	GlobeIcon
	FilmIcon
	BrickIcon
	icons
)

// Icon belongs to the console that lives at a place.
func (p Place) Icon() Icon {
	if p < 0 || p > Igloo {
		return AppsIcon
	}
	return Icon(p)
}

type point struct{ x, y float64 }

// shape is a set of closed outlines in one colour. All of them run the same
// way round, so places where they overlap stay filled.
type shape struct {
	mark     bool // uses the detail colour
	outlines [][]point
}

const iconSide = 60 // the shapes are drawn on a square of this size

func body(outlines ...[][]point) shape   { return shape{outlines: join(outlines...)} }
func detail(outlines ...[][]point) shape { return shape{mark: true, outlines: join(outlines...)} }

var shapes = [icons][]shape{
	GameBoyIcon: {body(slab(15, 3, 30, 54, 4)),
		detail(slab(20, 9, 20, 17, 0), cross(26, 39, 2, 6), circle(40, 36, 3), circle(35, 42, 3))},
	ColorIcon: {body(slab(15, 3, 30, 54, 8)),
		detail(slab(19, 8, 22, 18, 3), cross(25, 38, 2, 6), circle(40, 35, 3), circle(35, 41, 3),
			stroke(2, point{31, 48}, point{40, 48}), stroke(2, point{31, 52}, point{40, 52}))},
	AdvanceIcon: {body([][]point{chain([]point{{8, 16}, {52, 16}}, curve(point{52, 16}, point{58, 18}, point{58, 26}), curve(point{58, 36}, point{58, 45}, point{49, 45}),
		curve(point{11, 45}, point{2, 45}, point{2, 36}), curve(point{2, 26}, point{2, 18}, point{8, 16}))}),
		detail(slab(17, 20, 26, 19, 2), cross(9.5, 29.5, 1.5, 4.5), circle(53, 27, 2.4), circle(48, 32, 2.4))},
	Nintendo64Icon: {body([][]point{chain(curve(point{4, 26}, point{7, 17}, point{16, 17}), curve(point{44, 17}, point{53, 17}, point{56, 26}), []point{{58, 42}, {49, 42}, {46, 37}, {14, 37}, {11, 42}, {2, 42}})},
		slab(21, 13, 18, 10, 1)),
		detail(stroke(2.4, point{20, 23}, point{40, 23}), circle(15, 31, 2.6), circle(25, 31, 2.6), circle(35, 31, 2.6), circle(45, 31, 2.6))},
	GameCubeIcon: {body([][]point{{{30, 5}, {54, 17}, {54, 43}, {30, 55}, {6, 43}, {6, 17}}}),
		detail(stroke(2.6, point{7, 18}, point{30, 29}, point{53, 18}), stroke(2.6, point{30, 29}, point{30, 53}), stroke(2.6, arc(30, 17, 5, 0, 2*math.Pi)...))},
	DSIcon: {body(slab(8, 4, 44, 25, 4), slab(8, 31, 44, 25, 4)),
		detail(slab(18, 8, 24, 17, 0), slab(18, 35, 24, 17, 0), cross(13, 43, 1, 3), circle(47, 43, 2))},
	SuperNintendoIcon: {body(circle(15.5, 30, 14.5), circle(44.5, 30, 14.5), slab(15, 17, 30, 21, 0)),
		detail(cross(14.5, 30, 2.2, 6.5), stroke(2.8, point{24.5, 32}, point{27, 28}), stroke(2.8, point{30, 32}, point{32.5, 28}),
			circle(44.5, 23.5, 2.9), circle(44.5, 36.5, 2.9), circle(38, 30, 2.9), circle(51, 30, 2.9))},
	NintendoIcon: {body(slab(2, 16, 56, 28, 2)),
		detail(cross(12.5, 31, 2.2, 6.5), slab(22, 20, 13, 3, 0), slab(22, 26, 13, 3, 0), slab(22, 32, 13, 7, 1.5), circle(42, 34, 3.6), circle(51.5, 34, 3.6))},
	DiskIcon: {body([][]point{{{11, 4}, {46, 4}, {50, 8}, {50, 56}, {11, 56}}}),
		detail(slab(17, 9, 27, 16, 1.5), circle(30.5, 40, 9.5)), body(circle(30.5, 40, 4), slab(20, 13, 21, 2.5, 0), slab(20, 18.5, 13, 2.5, 0))},
	// Open and seen a little from above, with the wide screen only at the top.
	FoldIcon: {body(slab(6, 3, 48, 25, 3.5), slab(13, 27, 34, 5, 0), [][]point{{{6, 31}, {54, 31}, {59, 53}, {56.5, 57}, {3.5, 57}, {1, 53}}}),
		detail(slab(10, 7, 40, 17, 0), [][]point{{{20, 35}, {40, 35}, {42, 50}, {18, 50}}}, circle(12, 39, 3.6), cross(10.5, 49, 1.2, 3.6), circle(48, 39, 2), circle(49.5, 47, 2))},
	AppsIcon: {body(slab(5, 9, 50, 34, 4), stroke(4, point{20, 51}, point{40, 51})),
		detail([][]point{{{25, 18}, {39, 26}, {25, 34}}})},
	StartIcon: {body(circle(30, 30, 25)), detail([][]point{{{24, 18}, {43, 30}, {24, 42}}})},
	CheckpointsIcon: {body(stroke(5, point{14, 8}, point{14, 53}), [][]point{{{15, 8}, {51, 8}, {43, 20}, {51, 32}, {15, 32}}}),
		detail(star(30, 20, 6.4))},
	EventSaveIcon: {body([][]point{{{8, 8}, {44, 8}, {52, 16}, {52, 52}, {8, 52}}}),
		detail(slab(17, 8, 22, 15, 0), [][]point{{{30, 29}, {33, 36}, {40, 39}, {33, 42}, {30, 49}, {27, 42}, {20, 39}, {27, 36}}}),
		body(slab(31, 10, 5, 10, 0))},
	EventsIcon: {body(slab(5, 18, 50, 11, 0), slab(8, 32, 44, 23, 0), stroke(4, arc(21.5, 11, 6.5, 0, 2*math.Pi)...), stroke(4, arc(38.5, 11, 6.5, 0, 2*math.Pi)...)),
		detail(slab(26, 18, 8, 11, 0), slab(26, 32, 8, 23, 0))},
	BackupsIcon: {body(stroke(6, arc(31, 31, 21, -2.45, math.Pi+.05)...), [][]point{{{5, 7}, {24, 17}, {9, 25}}},
		stroke(5, point{31, 19}, point{31, 32}, point{40, 37}))},
	RemoveIcon: {body(slab(6, 6, 48, 48, 10)), detail(stroke(6, point{21, 21}, point{39, 39}), stroke(6, point{39, 21}, point{21, 39}))},
	SearchIcon: {body(stroke(5, arc(26, 26, 16.5, 0, 2*math.Pi)...), stroke(5, point{39, 39}, point{52, 52}))},
	SaveIcon: {body(stroke(4.5, point{10, 7.5}, point{40, 7.5}, point{50, 17.5}, point{50, 52.5}, point{10, 52.5}, point{10, 7.5}),
		stroke(4.5, point{20, 7.5}, point{20, 25}, point{40, 25}, point{40, 7.5}), stroke(4.5, point{20, 52.5}, point{20, 35}, point{40, 35}, point{40, 52.5}))},
	ClockIcon:    {body(stroke(4.5, arc(30, 30, 22, 0, 2*math.Pi)...), stroke(4.5, point{30, 17}, point{30, 30}, point{40, 35}))},
	RefreshIcon:  {body(stroke(6, arc(31, 31, 21, -2.45, math.Pi+.05)...), [][]point{{{5, 7}, {24, 17}, {9, 25}}})},
	VersionsIcon: {body(frame(20, 20, 32.5, 32.5, 4.5), stroke(4.5, point{40, 10}, point{12.5, 10}, point{8.5, 11.5}, point{7.5, 15}, point{7.5, 40}))},
	KeyIcon: {body(circle(19, 30, 14), [][]point{{{30, 26}, {57, 26}, {57, 34}, {52, 34}, {52, 41}, {45, 41}, {45, 34}, {30, 34}}}),
		detail(circle(16, 30, 5))},
	PadIcon: {body([][]point{chain([]point{{17, 15}, {43, 15}}, curve(point{43, 15}, point{55, 15}, point{57, 29}), curve(point{59, 40}, point{60, 50}, point{52, 50}),
		curve(point{52, 50}, point{47, 50}, point{43, 42}), []point{{17, 42}}, curve(point{17, 42}, point{13, 50}, point{8, 50}),
		curve(point{8, 50}, point{0, 50}, point{1, 40}), curve(point{3, 29}, point{5, 15}, point{17, 15}))}),
		detail(cross(17, 29, 2, 6), circle(41, 24, 2.8), circle(46, 30, 2.8), circle(37, 30, 2.8))},
	DeskIcon: {body(slab(4, 8, 52, 35, 4), [][]point{{{22, 43}, {38, 43}, {41, 52}, {19, 52}}}), detail(slab(9, 13, 42, 25, 0)),
		body(slab(13, 17, 15, 11, 0), slab(32, 22, 15, 12, 0))},
	GlobeIcon: {body(circle(30, 30, 26)), detail(stroke(2.6, oval(30, 30, 11, 26)...), stroke(2.6, point{4, 30}, point{56, 30}),
		stroke(2.6, point{8, 17}, point{52, 17}), stroke(2.6, point{8, 43}, point{52, 43}))},
	FilmIcon: {body(slab(4, 11, 52, 38, 4)), detail([][]point{{{24, 20}, {41, 30}, {24, 40}}}, slab(8, 15, 5, 5, 0), slab(8, 25, 5, 5, 0), slab(8, 35, 5, 5, 0),
		slab(47, 15, 5, 5, 0), slab(47, 25, 5, 5, 0), slab(47, 35, 5, 5, 0))},
	BrickIcon: {body([][]point{{{30, 4}, {55, 17}, {55, 44}, {30, 57}, {5, 44}, {5, 17}}}), detail(stroke(3, point{6, 18}, point{30, 30}, point{54, 18}), stroke(3, point{30, 30}, point{30, 56}))},
	DiceIcon:  {body(frame(7.5, 7.5, 45, 45, 4.5), circle(20, 20, 4), circle(40, 20, 4), circle(30, 30, 4), circle(20, 40, 4), circle(40, 40, 4))},
	ArrowIcon: {body(stroke(6, point{7.5, 30}, point{50, 30}), stroke(6, point{32.5, 12.5}, point{50, 30}, point{32.5, 47.5}))},
}

func join(sets ...[][]point) (all [][]point) {
	for _, set := range sets {
		all = append(all, set...)
	}
	return all
}

func chain(parts ...[]point) (all []point) {
	for _, part := range parts {
		all = append(all, part...)
	}
	return all
}

func slab(x, y, w, h, r float64) [][]point {
	if r == 0 {
		return [][]point{{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}}
	}
	const q = math.Pi / 2
	return [][]point{chain(arc(x+w-r, y+r, r, -q, 0), arc(x+w-r, y+h-r, r, 0, q), arc(x+r, y+h-r, r, q, 2*q), arc(x+r, y+r, r, 2*q, 3*q))}
}

func cross(x, y, half, reach float64) [][]point {
	return join(slab(x-half, y-reach, 2*half, 2*reach, 0), slab(x-reach, y-half, 2*reach, 2*half, 0))
}

func star(x, y, r float64) [][]point {
	points := make([]point, 10)
	for i := range points {
		size := r
		if i%2 == 1 {
			size *= .45
		}
		sin, cos := math.Sincos(float64(i)*math.Pi/5 - math.Pi/2)
		points[i] = point{x + size*cos, y + size*sin}
	}
	return [][]point{points}
}

func arc(cx, cy, r, from, to float64) []point {
	const steps = 40
	points := make([]point, steps+1)
	for i := range points {
		sin, cos := math.Sincos(from + (to-from)*float64(i)/steps)
		points[i] = point{cx + r*cos, cy + r*sin}
	}
	return points
}

// oval is a closed outline.
func oval(cx, cy, rx, ry float64) (all []point) {
	for _, p := range arc(0, 0, 1, 0, 2*math.Pi) {
		all = append(all, point{cx + rx*p.x, cy + ry*p.y})
	}
	return all
}

func circle(x, y, r float64) [][]point { return [][]point{arc(x, y, r, 0, 2*math.Pi)} }

func curve(a, control, b point) []point {
	const steps = 12
	points := make([]point, steps+1)
	for i := range points {
		t := float64(i) / steps
		u := 1 - t
		points[i] = point{u*u*a.x + 2*u*t*control.x + t*t*b.x, u*u*a.y + 2*u*t*control.y + t*t*b.y}
	}
	return points
}

// stroke turns a line into outlines with round ends.
func stroke(width float64, points ...point) (outlines [][]point) {
	for i, p := range points {
		outlines = append(outlines, circle(p.x, p.y, width/2)...)
		if i == 0 {
			continue
		}
		q := points[i-1]
		length := math.Hypot(p.x-q.x, p.y-q.y)
		if length == 0 {
			continue
		}
		nx, ny := (p.y-q.y)/length*width/2, -(p.x-q.x)/length*width/2
		outlines = append(outlines, []point{{q.x + nx, q.y + ny}, {p.x + nx, p.y + ny}, {p.x - nx, p.y - ny}, {q.x - nx, q.y - ny}})
	}
	return outlines
}

// frame is the outline of a square with small corners.
func frame(x, y, w, h, width float64) [][]point {
	const cut = 3
	return stroke(width, point{x + cut, y}, point{x + w - cut, y}, point{x + w, y + cut}, point{x + w, y + h - cut}, point{x + w - cut, y + h},
		point{x + cut, y + h}, point{x, y + h - cut}, point{x, y + cut}, point{x + cut, y})
}

// Stencil draws icons. It reuses its buffers and belongs to one goroutine.
type Stencil struct {
	raster vector.Rasterizer
	mask   image.Alpha
}

// Tilt is the angle of the icons on a card, in radians.
const Tilt = theme.GameIconTilt * math.Pi / 180

// Draw paints an icon around the middle, within clip.
func (s *Stencil) Draw(dst *image.RGBA, clip image.Rectangle, icon Icon, middle image.Point, size, angle float64, ink, mark color.RGBA) {
	if icon < 0 || icon >= icons || size <= 0 {
		return
	}
	side := int(math.Ceil(size*1.5)) + 2
	if need := side * side; cap(s.mask.Pix) < need {
		s.mask.Pix = make([]uint8, need)
	}
	s.mask.Pix, s.mask.Stride, s.mask.Rect = s.mask.Pix[:side*side], side, image.Rect(0, 0, side, side)
	origin := middle.Sub(image.Pt(side/2, side/2))
	area := s.mask.Rect.Add(origin).Intersect(clip).Intersect(dst.Rect)
	sin, cos := math.Sincos(angle)
	half, unit := float64(side)/2, size/iconSide
	place := func(p point) (float32, float32) {
		x, y := unit*(p.x-iconSide/2), unit*(p.y-iconSide/2)
		return float32(half + x*cos - y*sin), float32(half + x*sin + y*cos)
	}
	for _, l := range shapes[icon] {
		s.raster.Reset(side, side)
		for _, outline := range l.outlines {
			s.raster.MoveTo(place(outline[0]))
			for _, p := range outline[1:] {
				s.raster.LineTo(place(p))
			}
			s.raster.ClosePath()
		}
		clear(s.mask.Pix)
		s.raster.Draw(&s.mask, s.mask.Rect, image.Opaque, image.Point{})
		colour := color.NRGBA(ink)
		if l.mark {
			colour = color.NRGBA(mark)
		}
		for y := area.Min.Y; y < area.Max.Y; y++ {
			row := dst.Pix[dst.PixOffset(area.Min.X, y):]
			cover := s.mask.Pix[s.mask.PixOffset(area.Min.X-origin.X, y-origin.Y):]
			for x := range area.Dx() {
				if cover[x] != 0 {
					mix(row[4*x:4*x+4], colour, int(cover[x]))
				}
			}
		}
	}
}
