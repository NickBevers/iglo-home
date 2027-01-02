package gamescene

import (
	"image"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/NickBevers/iglo-home/internal/theme"
)

// Scene is a finished still with its moving parts. It never changes.
type Scene struct {
	look   Look
	still  *image.RGBA
	movers []mover
}

// paintScene gives nil when stop is set before the end.
func paintScene(look Look, stop *atomic.Bool) *Scene {
	if stop != nil && stop.Load() {
		return nil
	}
	return paintLook(look, stop)
}

func paintLook(look Look, stop *atomic.Bool) *Scene {
	p := &painter{canvas: image.NewRGBA(image.Rect(0, 0, width, height)), seed: 331 + 97*int64(look.Variant), stop: stop, frame: look.Frame}
	of := &places[look.Place]
	of.paint(p, &look.Palette, look.Variant)
	if stop != nil && stop.Load() {
		return nil
	}
	p.finish(look.Frame)
	movers := of.move(&look.Palette)
	for i := range movers {
		if movers[i].kind == balloon && look.Frame == Grid {
			movers[i].y += theme.GameGridDrop
		}
	}
	return &Scene{look: look, still: p.canvas, movers: movers}
}

// Stills keeps the scenes that were used last and paints new ones beside the
// page. One painter works at a time. Pages can share it.
type Stills struct {
	mu      sync.Mutex
	recent  []*Scene // the newest last
	next    Look     // asked for but not begun, when waiting is set
	waiting bool
	present Look // what the goroutine paints, while working is set
	working bool
	stop    atomic.Bool // of that painter
	brush   sync.Mutex  // held by whoever paints
	work    sync.WaitGroup
	paint   func(Look, *atomic.Bool) *Scene // for tests, paintScene when nil
	// Beside runs the painter, in a goroutine when nil. A test can hold it.
	Beside func(work func())
	fading *fade // of the page's goroutine, nil until a scene is asked for
}

// room takes the memory of a fade, once.
func (s *Stills) room() *fade {
	if s.fading == nil {
		s.fading = newFade()
	}
	return s.fading
}

// Get paints the scene here when it is not in the cache.
func (s *Stills) Get(look Look) *Scene {
	look = look.valid()
	s.mu.Lock()
	scene := s.find(look)
	s.waiting = false
	if scene != nil || s.present != look {
		s.stop.Store(true)
	}
	s.mu.Unlock()
	if scene != nil {
		return scene
	}
	s.brush.Lock()
	defer s.brush.Unlock()
	if scene = s.Ready(look); scene == nil {
		scene = s.draw(look, nil)
		s.keep(scene)
	}
	return scene
}

// Ready gives nil as long as the scene is not painted.
func (s *Stills) Ready(look Look) *Scene {
	look = look.valid()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.find(look)
}

func (s *Stills) find(look Look) *Scene {
	i := slices.IndexFunc(s.recent, func(scene *Scene) bool { return scene.look == look })
	if i < 0 {
		return nil
	}
	scene := s.recent[i]
	copy(s.recent[i:], s.recent[i+1:])
	s.recent[len(s.recent)-1] = scene
	return scene
}

func (s *Stills) keep(scene *Scene) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.find(scene.look) != nil {
		return
	}
	if len(s.recent) == theme.GameStills {
		s.recent = slices.Delete(s.recent, 0, 1)
	}
	s.recent = append(s.recent, scene)
}

// Request paints the scene in a goroutine and keeps only the newest request.
// It stops the painter of another scene, also when this one is ready.
func (s *Stills) Request(look Look) {
	look = look.valid()
	s.room() // here, so that no tick of a fade takes memory
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.find(look) != nil {
		s.cancel()
		return
	}
	if s.working && s.present == look && !s.stop.Load() {
		s.waiting = false
		return
	}
	s.cancel()
	s.next, s.waiting = look, true
	if !s.working {
		s.working = true
		if s.Beside != nil {
			s.Beside(s.paintBeside)
		} else {
			s.work.Go(s.paintBeside)
		}
	}
}

// Cancel stops the painter beside the page.
func (s *Stills) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancel()
}

func (s *Stills) cancel() {
	s.waiting = false
	s.stop.Store(true)
}

// paintBeside works until nobody waits for a scene.
func (s *Stills) paintBeside() {
	for s.paintNext() {
	}
}

func (s *Stills) paintNext() bool {
	s.brush.Lock()
	defer s.brush.Unlock()
	s.mu.Lock()
	if !s.waiting {
		s.working = false
		s.mu.Unlock()
		return false
	}
	look := s.next
	s.present, s.waiting = look, false
	s.stop.Store(false)
	s.mu.Unlock()
	scene := s.draw(look, &s.stop)
	if scene != nil && !s.stop.Load() {
		s.keep(scene)
	}
	return true
}

func (s *Stills) draw(look Look, stop *atomic.Bool) *Scene {
	if s.paint != nil {
		return s.paint(look, stop)
	}
	return paintScene(look, stop)
}
