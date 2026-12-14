package app

import "github.com/NickBevers/iglo-home/internal/input"

const catalogVerticalBatch = 4

type catalogNavigation struct {
	source <-chan input.Action
	replay chan input.Action
}

// move advances through rows in order. Only already queued presses can share
// a redraw. Leave a different key in front of the rest of the input stream.
func (n *catalogNavigation) move(route *catalogRoute, action input.Action, next func(int) int, first, end int) int {
	moved := 0
	inside := func(index int) bool { return index >= first && index < end }
	batch := inside(route.focus) && (action.Kind == input.Up || action.Kind == input.Down)
	for i := 0; i < catalogVerticalBatch; i++ {
		for range max(1, min(3, int(action.VerticalSteps))) {
			target := next(route.focus)
			if target == route.focus || moved > 0 && (!inside(route.focus) || !inside(target)) {
				return moved
			}
			route.moveFocus(target)
			moved++
			if !batch || !inside(route.focus) {
				return moved
			}
		}
		if i+1 == catalogVerticalBatch || !inside(route.focus) {
			break
		}
		target := next(route.focus)
		if target == route.focus || !inside(target) {
			break
		}
		select {
		case queued, ok := <-n.source:
			if !ok {
				return moved
			}
			if queued.Kind != action.Kind {
				n.replay <- queued
				n.source = n.replay
				return moved
			}
			action = queued
		default:
			return moved
		}
	}
	return moved
}
