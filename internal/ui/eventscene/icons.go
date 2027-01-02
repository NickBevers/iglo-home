package eventscene

import (
	"image"
	"image/color"
	"math"
	"strings"

	"golang.org/x/image/vector"
)

type icon int

const (
	triangleTicket icon = iota
	starTicket
	treasureMap
	flute
	ball
	egg
	gift
	save
	arrow
	ring
	icons
)

func iconOf(event Event) icon {
	switch event.Group {
	case Pokemon:
		return ball
	case Eggs:
		return egg
	}
	key := letters(event.ID + event.Title)
	for _, known := range [...]struct {
		word string
		icon icon
	}{{"aurora", triangleTicket}, {"ticket", starTicket}, {"map", treasureMap}, {"flute", flute}} {
		if strings.Contains(key, known.word) {
			return known.icon
		}
	}
	return gift
}

type point struct{ x, y float64 }

// layer is a set of closed outlines in one colour, centered on the origin and
// about one unit wide.
type layer struct {
	mark     bool // uses the detail colour
	outlines [][]point
}

var shapes = [icons][]layer{
	triangleTicket: ticket([]point{{23, 11}, {34, 31}, {12, 31}}),
	starTicket:     ticket([]point{{23, 11}, {27, 20}, {36, 24}, {27, 28}, {23, 37}, {19, 28}, {10, 24}, {19, 20}}),
	treasureMap: center(60, 48,
		layer{outlines: [][]point{{{4, 10}, {21, 5}, {39, 10}, {56, 5}, {56, 38}, {39, 43}, {21, 38}, {4, 43}}}},
		layer{mark: true, outlines: join(
			stroke(1.8, point{21, 5}, point{21, 38}), stroke(1.8, point{39, 10}, point{39, 43}),
			stroke(1.8, curve(point{10, 31}, point{21, 12}, point{33, 25})...),
			stroke(1.8, curve(point{33, 25}, point{45, 38}, point{49, 17})...),
			stroke(1.8, point{45, 14}, point{52, 20}), stroke(1.8, point{45, 20}, point{52, 14}))}),
	flute: center(60, 48,
		layer{outlines: join(stroke(13, point{9, 24}, point{51, 24}), stroke(18, point{10, 24}, point{12, 24}))},
		layer{mark: true, outlines: join(circle(15, 24, 3), circle(27, 24, 2.2), circle(34, 24, 2.2), circle(41, 24, 2.2), circle(48, 24, 2.2))}),
	// A ball with a sash and a sparkle.
	ball: center(60, 48,
		layer{outlines: circle(30, 24, 22)},
		layer{mark: true, outlines: join(
			stroke(3.4, curve(point{11, 31}, point{30, 42}, point{49, 31})...),
			[][]point{{{30, 7}, {32.8, 15.2}, {41, 18}, {32.8, 20.8}, {30, 29}, {27.2, 20.8}, {19, 18}, {27.2, 15.2}}})}),
	egg: center(60, 48,
		layer{outlines: [][]point{eggShape(30, 26, 17)}},
		layer{mark: true, outlines: join(
			stroke(3, point{15, 28}, point{20, 23}, point{25, 28}, point{30, 23}, point{35, 28}, point{40, 23}, point{45, 28}),
			circle(23, 36, 2.4), circle(36, 36.5, 2.8), circle(31, 13, 2.4))}),
	gift: center(60, 48,
		layer{outlines: join(
			[][]point{{{10, 14}, {50, 14}, {50, 23}, {10, 23}}, {{13, 25}, {47, 25}, {47, 45}, {13, 45}}},
			stroke(2.6, arc(23, 9, 6, 0, 2*math.Pi)...), stroke(2.6, arc(37, 9, 6, 0, 2*math.Pi)...))},
		layer{mark: true, outlines: [][]point{{{27, 14}, {33, 14}, {33, 23}, {27, 23}}, {{27, 25}, {33, 25}, {33, 45}, {27, 45}}}}),
	save: center(24, 24, layer{outlines: join(
		stroke(1.8, point{4, 3}, point{16, 3}, point{20, 7}, point{20, 21}, point{4, 21}, point{4, 3}),
		stroke(1.8, point{8, 3}, point{8, 10}, point{16, 10}, point{16, 3}),
		stroke(1.8, point{8, 21}, point{8, 14}, point{16, 14}, point{16, 21}))}),
	arrow: center(24, 24, layer{outlines: join(
		stroke(2.4, point{3, 12}, point{20, 12}), stroke(2.4, point{13, 5}, point{20, 12}, point{13, 19}))}),
	ring: {{outlines: [][]point{arc(0, 0, .5, 0, 2*math.Pi), arc(0, 0, .478, 2*math.Pi, 0)}}},
}

func ticket(emblem []point) []layer {
	body := []point{{3, 8}, {57, 8}}
	body = append(body, arc(57, 24, 5, -math.Pi/2, -3*math.Pi/2)...)
	body = append(body, point{57, 40}, point{3, 40})
	body = append(body, arc(3, 24, 5, math.Pi/2, -math.Pi/2)...)
	marks := [][]point{emblem}
	for y := 10.5; y < 40; y += 7 {
		marks = append(marks, stroke(1.8, point{41, y}, point{41, y + 2})...)
	}
	return center(60, 48, layer{outlines: [][]point{body}}, layer{mark: true, outlines: marks})
}

func join(sets ...[][]point) (all [][]point) {
	for _, set := range sets {
		all = append(all, set...)
	}
	return all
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

// eggShape is a circle with its upper half pulled up.
func eggShape(cx, cy, r float64) []point {
	points := arc(cx, cy, r, 0, 2*math.Pi)
	for i, p := range points {
		if p.y < cy {
			points[i].y = cy - (cy-p.y)*1.4
		}
	}
	return points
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

// stroke turns a line into outlines with round ends. All run the same way
// round, so places where they overlap stay filled.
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

func center(width, height float64, layers ...layer) []layer {
	for _, l := range layers {
		for _, outline := range l.outlines {
			for i, p := range outline {
				outline[i] = point{(p.x - width/2) / width, (p.y - height/2) / width}
			}
		}
	}
	return layers
}

// stencil reuses its buffers, so an animated icon needs no new memory.
type stencil struct {
	raster vector.Rasterizer
	mask   image.Alpha
}

const tilt = -12 * math.Pi / 180

// draw paints an icon around the middle, within clip, at a strength of 0 to 255.
func (s *stencil) draw(dst *image.RGBA, clip image.Rectangle, shape icon, middle image.Point, size, angle float64, ink, mark color.RGBA, strength int) {
	side := int(math.Ceil(size*1.2)) + 2
	if need := side * side; cap(s.mask.Pix) < need {
		s.mask.Pix = make([]uint8, need)
	}
	s.mask.Pix, s.mask.Stride, s.mask.Rect = s.mask.Pix[:side*side], side, image.Rect(0, 0, side, side)
	origin := middle.Sub(image.Pt(side/2, side/2))
	area := s.mask.Rect.Add(origin).Intersect(clip).Intersect(dst.Bounds())
	sin, cos := math.Sincos(angle)
	half := float64(side) / 2
	place := func(p point) (float32, float32) {
		return float32(half + size*(p.x*cos-p.y*sin)), float32(half + size*(p.x*sin+p.y*cos))
	}
	for _, l := range shapes[shape] {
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
		colour := ink
		if l.mark {
			colour = mark
		}
		stamp(dst, area, &s.mask, area.Min.Sub(origin), colour, strength)
	}
}

func stamp(dst *image.RGBA, area image.Rectangle, mask *image.Alpha, from image.Point, ink color.RGBA, strength int) {
	for y := range area.Dy() {
		row := dst.Pix[dst.PixOffset(area.Min.X, area.Min.Y+y):]
		cover := mask.Pix[mask.PixOffset(from.X, from.Y+y):]
		for x := range area.Dx() {
			if cover[x] != 0 {
				mix(row[4*x:4*x+4], ink, int(cover[x])*strength/255)
			}
		}
	}
}
