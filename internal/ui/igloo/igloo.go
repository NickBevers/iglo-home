// Package igloo draws the original ice shelter and its snow covered floe.
package igloo

import (
	"image"
	"image/color"
	"math"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/scene"
)

type View struct {
	Bounds image.Rectangle
	mesh   scene.Mesh
	draw   *scene.Renderer
}

func New() *View {
	bounds := image.Rect(theme.SceneLeft, theme.SceneTop, theme.SceneRight, theme.SceneBottom)
	var mesh scene.Mesh
	addFloe(&mesh)
	addDome(&mesh)
	addEntrance(&mesh)
	return &View{Bounds: bounds, mesh: mesh, draw: scene.New(bounds)}
}

func (v *View) Draw(dst *image.RGBA, selection float64) {
	center := v.Bounds.Min.Add(image.Pt(v.Bounds.Dx()/2, v.Bounds.Dy()/2))
	yaw := -0.48 + 0.32*selection
	camera := scene.Orbit(center, 0.48, 13.2, 1340, yaw, 0.30)
	v.draw.Draw(dst, v.mesh, camera)
}

func addFloe(mesh *scene.Mesh) {
	// An irregular edge and a lower ring give the floe a broken ice profile.
	edge := [...]struct{ x, z float32 }{
		{-3.9, -1.2}, {-3.35, -2.55}, {-1.72, -3.1}, {0.25, -3.35},
		{1.95, -2.96}, {3.4, -2.2}, {4.0, -0.75}, {3.85, 0.95},
		{3.2, 2.45}, {2.35, 3.47}, {0.4, 3.88}, {-1.45, 3.68},
		{-2.82, 2.85}, {-3.78, 1.65}, {-4.03, 0.35},
	}
	for i, p := range edge {
		q := edge[(i+1)%len(edge)]
		a := scene.Point{X: p.x, Y: -0.08, Z: p.z}
		b := scene.Point{X: q.x, Y: -0.08, Z: q.z}
		c := scene.Point{X: q.x * .91, Y: -.56, Z: q.z * .91}
		d := scene.Point{X: p.x * .91, Y: -.56, Z: p.z * .91}
		mesh.Add(scene.Point{Y: -.06}, a, b, mix(theme.SnowDark, theme.SnowLight, .45+float64(i%5)*.11))
		mesh.Add(a, b, c, mix(theme.FloeDark, theme.SnowDark, .26+float64(i%4)*.08))
		mesh.Add(a, c, d, mix(theme.FloeDark, theme.SnowDark, .1+float64(i%3)*.10))
	}
	for i := range 24 {
		a, b := float64(i)*math.Pi/12, float64(i+1)*math.Pi/12
		shadow := func(angle float64) scene.Point {
			return scene.Point{X: -.36 + 2.62*float32(math.Cos(angle)), Y: -.052, Z: -.24 + 2.22*float32(math.Sin(angle))}
		}
		mesh.Add(scene.Point{X: -.36, Y: -.052, Z: -.24}, shadow(a), shadow(b), mix(theme.IceDark, theme.SnowDark, .57))
	}
	// The entrance light catches a small patch of snow outside the door.
	for i := range 3 {
		near := float32(2.95) + float32(i)*.23
		far := near + .23
		width := float32(.43) + float32(i)*.10
		mesh.Quad(scene.Point{X: -width, Y: -.049, Z: near}, scene.Point{X: width, Y: -.049, Z: near},
			scene.Point{X: width + .1, Y: -.049, Z: far}, scene.Point{X: -width - .1, Y: -.049, Z: far},
			mix(theme.SnowDark, theme.TunnelLight, .65-float64(i)*.19))
	}
}

func addDome(mesh *scene.Mesh) {
	const courses = 7
	const blocks = 24
	const course = math.Pi / 2 / courses
	const width = 2 * math.Pi / blocks
	const joint = .009
	for ring := range courses {
		lower, upper := float64(ring)*course, float64(ring+1)*course
		for i := range blocks {
			center := (float64(i) + float64(ring%2)*.5) * width
			left, right := center-width/2, center+width/2
			mesh.Quad(domePoint(lower, left, 2.11), domePoint(lower, right, 2.11), domePoint(upper, right, 2.11), domePoint(upper, left, 2.11), theme.IceSeam)
			light := .33 + .36*math.Sin(center+.56) + .22*math.Sin(upper) + .027*float64((i+ring*3)%5)
			if ring == courses-1 {
				mesh.Add(domePoint(lower+joint, left, 2.17), domePoint(lower+joint, right, 2.17), scene.Point{Y: 2.17}, mix(theme.IceDark, theme.IceLight, .82))
				continue
			}
			mesh.Quad(domePoint(lower+joint, left+joint, 2.17), domePoint(lower+joint, right-joint, 2.17),
				domePoint(upper-joint, right-joint, 2.17), domePoint(upper-joint, left+joint, 2.17),
				mix(theme.IceDark, theme.IceLight, light))
		}
	}
}

func domePoint(latitude, bearing, radius float64) scene.Point {
	return scene.Point{
		X: float32(radius * math.Cos(latitude) * math.Sin(bearing)),
		Y: float32(radius * math.Sin(latitude)),
		Z: float32(radius * math.Cos(latitude) * math.Cos(bearing)),
	}
}

func addEntrance(mesh *scene.Mesh) {
	const segments = 10
	const front = 2.94
	const middle = 2.57
	const back = 2.22
	for i := range segments {
		a, b := float64(i)*math.Pi/segments, float64(i+1)*math.Pi/segments
		outerA, outerB := arch(a, front, true), arch(b, front, true)
		innerA, innerB := arch(a, front, false), arch(b, front, false)
		mesh.Quad(outerA, outerB, innerB, innerA, mix(theme.IceDark, theme.IceLight, .58+float64(i)*.035))
		mesh.Quad(outerA, outerB, arch(b, middle, true), arch(a, middle, true), mix(theme.IceDark, theme.IceLight, .35+float64(i)*.05))
		mesh.Quad(arch(a, middle, true), arch(b, middle, true), arch(b, back, true), arch(a, back, true), mix(theme.IceDark, theme.IceLight, .25+float64(i)*.053))
		mesh.Quad(innerA, innerB, arch(b, back, false), arch(a, back, false), mix(theme.TunnelDark, theme.TunnelLight, .18+float64(i)*.054))
		mesh.Add(scene.Point{Y: .46, Z: back}, arch(a, back, false), arch(b, back, false), mix(theme.TunnelDark, theme.TunnelLight, .54+float64(i%3)*.07))
	}
	for _, angle := range []float64{0, math.Pi} {
		outer, inner := arch(angle, front, true), arch(angle, front, false)
		mesh.Quad(outer, inner, floor(inner), floor(outer), mix(theme.IceDark, theme.IceLight, .66))
		mesh.Quad(outer, arch(angle, back, true), floor(arch(angle, back, true)), floor(outer), theme.IceDark)
		mesh.Quad(inner, arch(angle, back, false), floor(arch(angle, back, false)), floor(inner), theme.TunnelDark)
	}
	a, b := arch(0, back, false), arch(math.Pi, back, false)
	mesh.Quad(a, b, floor(b), floor(a), mix(theme.TunnelDark, theme.TunnelLight, .75))
	for i := range 3 {
		z := float32(back) + float32(i)*.24
		mesh.Quad(scene.Point{X: -.61, Y: .013, Z: z}, scene.Point{X: .61, Y: .013, Z: z},
			scene.Point{X: .61, Y: .013, Z: z + .24}, scene.Point{X: -.61, Y: .013, Z: z + .24},
			mix(theme.TunnelDark, theme.TunnelLight, .87-float64(i)*.19))
	}
}

func arch(angle float64, z float32, outer bool) scene.Point {
	radius := .62
	if outer {
		radius = .83
	}
	return scene.Point{X: float32(radius * math.Cos(angle)), Y: float32(.46 + radius*math.Sin(angle)), Z: z}
}

func floor(p scene.Point) scene.Point {
	p.Y = -.055
	return p
}

func mix(low, high color.RGBA, factor float64) color.RGBA {
	factor = min(max(factor, 0), 1)
	channel := func(a, b uint8) uint8 { return uint8(float64(a) + factor*(float64(b)-float64(a))) }
	return color.RGBA{R: channel(low.R, high.R), G: channel(low.G, high.G), B: channel(low.B, high.B), A: 255}
}
