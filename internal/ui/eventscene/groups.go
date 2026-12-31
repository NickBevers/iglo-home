package eventscene

import (
	"image"
	"slices"
	"strconv"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// Tickets, Pokemon and Eggs are the known values of Event.Group.
const (
	Tickets = "tickets"
	Pokemon = "pokemon"
	Eggs    = "eggs"
)

type group struct {
	id, tab string
	// The words of a dialog: over the text of the server, on a finished event
	// and what to do next.
	where, ready, start string
}

const (
	whereTicket = "Where to collect"
	readyTicket = "Ready to claim"
	startTicket = "Start the event save to collect it."
)

// groups are in the order of their tabs. The last one takes every other event.
var groups = [...]group{
	{Tickets, "Tickets", whereTicket, readyTicket, startTicket},
	{Pokemon, "Event Pokémon", "Where to find it", "Added to your box", "Start the event save to see it."},
	{Eggs, "Eggs", "Where to find it", "Egg added to your box", "Start the event save. Take the egg along to hatch it."},
	{"", "Other", whereTicket, readyTicket, startTicket},
}

func groupOf(event Event) int {
	for i, g := range groups {
		if event.Group == g.id {
			return i
		}
	}
	return len(groups) - 1
}

// wordsOf gives the dialog words of an event. The Eon Ticket goes straight into
// Key Items, so nobody hands it over.
func wordsOf(event Event) group {
	g := groups[groupOf(event)]
	if event.ID == "eon-ticket" {
		g.where, g.ready, g.start = "Where to use it", "Added to Key Items", "Start the event save to use it."
	}
	return g
}

// members are the places in Events of one group.
func (st State) members(group int) (all []int) {
	for i, event := range st.Events {
		if groupOf(event) == group {
			all = append(all, i)
		}
	}
	return all
}

// tabs are the groups with events.
func (st State) tabs() (all []int) {
	for i := range groups {
		if len(st.members(i)) > 0 {
			all = append(all, i)
		}
	}
	return all
}

// Tabs says whether the page has groups to choose from.
func (st State) Tabs() bool {
	for _, event := range st.Events {
		if groupOf(event) != groupOf(st.Events[0]) {
			return true
		}
	}
	return false
}

// Follow gives the place in a new list of the event that old had selected.
// When it is gone, the nearest one left of its group takes over. Only an empty
// group gives way to the next tab, or else to the one before it.
func (st State) Follow(old State, selected int, places map[string]string) int {
	find := func(id string) int {
		return slices.IndexFunc(st.Events, func(e Event) bool { return e.ID == id })
	}
	if i := find(old.Events[selected].ID); i >= 0 {
		return i
	}
	group := groupOf(old.Events[selected])
	before := old.members(group)
	at := slices.Index(before, selected)
	for away := 1; away < len(before); away++ {
		for _, near := range [...]int{at + away, at - away} {
			if near < 0 || near >= len(before) {
				continue
			}
			if i := find(old.Events[before[near]].ID); i >= 0 && groupOf(st.Events[i]) == group {
				return i
			}
		}
	}
	if members := st.members(group); len(members) > 0 {
		return members[min(at, len(members)-1)]
	}
	tabs := st.tabs()
	next := slices.IndexFunc(tabs, func(tab int) bool { return tab > group })
	if next < 0 {
		next = len(tabs) - 1
	}
	return st.enter(tabs[next], places)
}

// enter gives the event that places has for a group, or its first one.
func (st State) enter(group int, places map[string]string) int {
	members := st.members(group)
	for _, member := range members {
		if st.Events[member].ID == places[groups[group].tab] {
			return member
		}
	}
	return members[0]
}

// Beside gives the next event of the same group, or selected at its end.
func (st State) Beside(selected, step int) int {
	group := groupOf(st.Events[selected])
	for i := selected + step; i >= 0 && i < len(st.Events); i += step {
		if groupOf(st.Events[i]) == group {
			return i
		}
	}
	return selected
}

// Switch moves to the group beside the one of the selected event. It returns to
// the event that places has for a tab, or to the first one.
func (st State) Switch(selected, step int, places map[string]string) int {
	tabs, group := st.tabs(), groupOf(st.Events[selected])
	for i, tab := range tabs {
		if tab != group || i+step < 0 || i+step >= len(tabs) {
			continue
		}
		return st.enter(tabs[i+step], places)
	}
	return selected
}

// TabOf names the tab of an event, as a key for its place.
func (st State) TabOf(index int) string { return groups[groupOf(st.Events[index])].tab }

type tab struct {
	group, width int
	count        string
}

// measureTabs also gives the width that is left for the heading. The arrows
// keep their place at the right.
func (s *Screen) measureTabs(view View) (tabs []tab, room int) {
	room = theme.Right - theme.Left - 7*theme.EventChevron - theme.EventCardGap
	shown := view.tabs()
	if len(shown) < 2 {
		return nil, room
	}
	for _, i := range shown {
		t := tab{group: i, count: strconv.Itoa(len(view.members(i)))}
		t.width = 2*theme.EventTabPad + s.bold.Width(theme.MinText, groups[i].tab) + theme.EventTabCount + s.fonts.Width(theme.MinText, t.count)
		tabs = append(tabs, t)
		room -= t.width + theme.EventTabGap
	}
	return tabs, room
}

func (s *Screen) drawTabs(dst *image.RGBA, view View, tabs []tab, active, left int) image.Rectangle {
	middle := theme.EventShelfY - theme.EventChevron
	row := image.Rect(left, middle-theme.EventTabHeight/2, left, middle+theme.EventTabHeight/2)
	for _, t := range tabs {
		area := image.Rect(row.Max.X, row.Min.Y, row.Max.X+t.width, row.Max.Y)
		border, edge, fill, name, count := 1, theme.EventCardEdge, theme.EventCard, theme.EventMuted, theme.EventMuted
		if t.group == active {
			border, edge, fill, name = theme.EventCardBorder, s.accent, theme.EventCardChosen, theme.Text
			if view.Remote == OnTabs {
				fill, name, count = s.accent, theme.EventInk, theme.EventInk
			}
		}
		paint.Outlined(dst, area, theme.EventTabHeight/2, border, edge, fill)
		label := groups[t.group].tab
		baseline := s.bold.CenteredBaseline(theme.MinText, middle, "E")
		s.bold.Draw(dst, image.Pt(area.Min.X+theme.EventTabPad, baseline), theme.MinText, name, label)
		x := area.Min.X + theme.EventTabPad + s.bold.Width(theme.MinText, label) + theme.EventTabCount
		s.fonts.Draw(dst, image.Pt(x, baseline), theme.MinText, count, t.count)
		row.Max.X = area.Max.X + theme.EventTabGap
	}
	return row
}

func keys(view View) []hints.Hint {
	below := "Events"
	if view.Tabs() {
		below = "Groups"
	}
	back := hints.Hint{Key: "Back", Action: "Return"}
	switch {
	case view.Header == AtSettings:
		return []hints.Hint{{Key: "OK", Action: "Settings"}, {Key: "Right", Action: "Home"}, {Key: "Down or Back", Action: below}}
	case view.Header == AtHome && view.Settings:
		return []hints.Hint{{Key: "OK", Action: "Home"}, {Key: "Left", Action: "Settings"}, {Key: "Down or Back", Action: below}}
	case view.Header == AtHome:
		return []hints.Hint{{Key: "OK", Action: "Home"}, {Key: "Down or Back", Action: below}}
	case view.Remote == OnTabs:
		return []hints.Hint{{Key: "Left and Right", Action: "Change group"}, {Key: "Down or OK", Action: "Choose event"}, {Key: "Up", Action: "Header"}, back}
	case view.Tabs():
		return []hints.Hint{{Key: "Left and Right", Action: "Browse"}, {Key: "Up", Action: "Groups"}, {Key: "OK", Action: "Review"}, back}
	}
	return []hints.Hint{{Key: "Left and Right", Action: "Browse"}, {Key: "OK", Action: "Review"}, back}
}
