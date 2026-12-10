// Package scene projects and draws small 3D scenes into the menu framebuffer.
package scene

import (
	"image"
	"image/color"
	"math"
)

type Point struct{ X, Y, Z float32 }

type Triangle struct {
	Points [3]Point
	Color  color.RGBA
}

type Mesh []Triangle

func (m *Mesh) Add(a, b, c Point, ink color.RGBA) {
	*m = append(*m, Triangle{Points: [3]Point{a, b, c}, Color: ink})
}

func (m *Mesh) Quad(a, b, c, d Point, ink color.RGBA) {
	m.Add(a, b, c, ink)
	m.Add(a, c, d, ink)
}

// Camera faces the origin from the positive Z direction. Yaw turns it around
// the model and pitch raises it above the ground.
type Camera struct {
	center                   image.Point
	targetY, distance, focal float32
	sinYaw, cosYaw           float32
	sinPitch, cosPitch       float32
}

func Orbit(center image.Point, targetY, distance, focal float32, yaw, pitch float64) Camera {
	sy, cy := math.Sincos(yaw)
	sp, cp := math.Sincos(pitch)
	return Camera{center, targetY, distance, focal, float32(sy), float32(cy), float32(sp), float32(cp)}
}

type vertex struct{ x, y, depth float32 }

func (c Camera) project(p Point) vertex {
	x := c.cosYaw*p.X + c.sinYaw*p.Z
	z := c.cosYaw*p.Z - c.sinYaw*p.X
	y := p.Y - c.targetY
	viewY := c.cosPitch*y - c.sinPitch*z
	depth := c.distance - (c.sinPitch*y + c.cosPitch*z)
	if depth <= 0 {
		return vertex{}
	}
	inverse := 1 / depth
	return vertex{float32(c.center.X) + c.focal*x*inverse, float32(c.center.Y) - c.focal*viewY*inverse, inverse}
}

// Renderer keeps a depth buffer for its viewport. Draw leaves the pixels
// outside the projected geometry untouched.
type Renderer struct {
	bounds image.Rectangle
	depth  []float32
}

func New(bounds image.Rectangle) *Renderer {
	return &Renderer{bounds: bounds, depth: make([]float32, bounds.Dx()*bounds.Dy())}
}

func (r *Renderer) Draw(dst *image.RGBA, model Mesh, camera Camera) {
	clear(r.depth)
	clip := r.bounds.Intersect(dst.Bounds())
	for _, face := range model {
		a := camera.project(face.Points[0])
		b := camera.project(face.Points[1])
		c := camera.project(face.Points[2])
		if min(a.depth, b.depth, c.depth) > 0 {
			r.triangle(dst, clip, a, b, c, face.Color)
		}
	}
}

func edge(a, b vertex, x, y float32) float32 {
	return (b.x-a.x)*(y-a.y) - (b.y-a.y)*(x-a.x)
}

func (r *Renderer) triangle(dst *image.RGBA, clip image.Rectangle, a, b, c vertex, ink color.RGBA) {
	area := edge(a, b, c.x, c.y)
	if area == 0 {
		return
	}
	if area < 0 {
		b, c = c, b
		area = -area
	}
	left := max(clip.Min.X, int(min(a.x, b.x, c.x)))
	right := min(clip.Max.X, int(max(a.x, b.x, c.x))+1)
	top := max(clip.Min.Y, int(min(a.y, b.y, c.y)))
	bottom := min(clip.Max.Y, int(max(a.y, b.y, c.y))+1)
	xStepA, xStepB, xStepC := b.y-c.y, c.y-a.y, a.y-b.y
	depthA, depthB, depthC := a.depth/area, b.depth/area, c.depth/area
	for y := top; y < bottom; y++ {
		startX, startY := float32(left)+0.5, float32(y)+0.5
		wa, wb, wc := edge(b, c, startX, startY), edge(c, a, startX, startY), edge(a, b, startX, startY)
		depthIndex := (y-r.bounds.Min.Y)*r.bounds.Dx() + left - r.bounds.Min.X
		pixel := dst.PixOffset(left, y)
		for x := left; x < right; x++ {
			if wa >= 0 && wb >= 0 && wc >= 0 {
				depth := wa*depthA + wb*depthB + wc*depthC
				if depth > r.depth[depthIndex] {
					r.depth[depthIndex] = depth
					dst.Pix[pixel+0] = ink.R
					dst.Pix[pixel+1] = ink.G
					dst.Pix[pixel+2] = ink.B
					dst.Pix[pixel+3] = ink.A
				}
			}
			wa, wb, wc = wa+xStepA, wb+xStepB, wc+xStepC
			pixel += 4
			depthIndex++
		}
	}
}
