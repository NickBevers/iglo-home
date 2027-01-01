package app

import (
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

const catalogVerticalBatch = 4

type catalogNavigation struct {
	source <-chan input.Action
	replay chan input.Action
	held   int // repeats of one arrow over events or games
	last   input.Kind
}

// pace counts a key over events or games and sets the step of a held arrow. A TV
// remote repeats slowly, so a long list needs larger steps.
func (n *catalogNavigation) pace(action input.Action) input.Action {
	if !action.Repeat || action.Kind != n.last {
		n.held, n.last = 0, action.Kind
	}
	n.held++
	if action.PossibleTap {
		action.VerticalSteps = uint8(min(3, 1+n.held/theme.EventHoldSteps))
	}
	return action
}

// moveEvent handles the arrows, and OK on the tabs, on the page of events.
func (n *catalogNavigation) moveEvent(route *catalogRoute, action input.Action) (handled, changed bool) {
	scene, tabs := route.page.scene, route.tabsFocused()
	action = n.pace(action)
	step := 1
	if action.Kind == input.Left {
		step = -1
	}
	switch action.Kind {
	case input.Up:
		if tabs || action.Repeat || !scene.Tabs() {
			return true, false
		}
		route.onTabs = true
		return true, true
	case input.Down, input.OK:
		if !tabs {
			// The OK that left the tabs must not also open the event.
			return action.Kind == input.Down || action.Repeat && scene.Tabs(), false
		}
		if action.Repeat {
			return true, false
		}
		route.onTabs = false
		return true, true
	case input.Left, input.Right:
		if tabs {
			if action.Repeat && !action.PossibleTap {
				return true, false
			}
			if route.places == nil {
				route.places = map[string]string{}
			}
			route.places[scene.TabOf(route.focus)] = route.page.entries[route.focus].key
			next := scene.Switch(route.focus, step, route.places)
			return true, route.moveFocus(next) != next
		}
		return true, n.move(route, action, func(focus int) int { return scene.Beside(focus, step) }, 0, len(route.page.entries)) > 0
	}
	return false, false
}

// move advances through rows in order. Only already queued presses can share
// a redraw. Leave a different key in front of the rest of the input stream.
func (n *catalogNavigation) move(route *catalogRoute, action input.Action, next func(int) int, first, end int) int {
	moved := 0
	inside := func(index int) bool { return index >= first && index < end }
	// Here one row runs from left to right.
	paced := route.page.scene != nil || route.page.gameHome != nil || route.page.game != nil
	// The names above a shelf of Films and series are a row too.
	named := route.page.gallery != nil && route.page.gallery.Pills && route.focus < route.page.gallery.Navigation
	batch := inside(route.focus) && (action.Kind == input.Up || action.Kind == input.Down || paced || named)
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
			if paced {
				action = n.pace(action)
			}
		default:
			return moved
		}
	}
	return moved
}
