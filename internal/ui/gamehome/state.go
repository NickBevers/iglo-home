// Package gamehome draws the start page of Games: the games played last, the
// consoles under them, and the scene of the one that has the focus.
package gamehome

import (
	"slices"

	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

type Row int

const (
	Recent Row = iota
	Consoles
	Choices // what is left when the service gives no consoles
	rows
)

var headings = [rows]string{"Recently played", "Consoles", "Choose"}

// Item is a game, a console or another thing to open.
type Item struct {
	Key           string // names the item across reloads
	Title, Detail string
	Headline      string // the large title, when that is not Title
	Note          string
	Action        string
	System        string         // of the games catalog
	Look          gamescene.Look // in the colours of the console
	Art           string         // names the box art, empty without any
	Save          string         // stands on the tile
	EventSave     bool
}

type State struct {
	Rows [rows][]Item
	// Partial says that the recent games did not load, though there may be some.
	Partial bool
}

// Place is where the remote is. It outlives a reload and a page without answer.
// The zero value opens on the first recent game.
type Place struct {
	Search bool // Search in the header has the keys
	row    Row
	at     [rows]int
	keys   [rows]string
}

// At is the position in a row, also in the one that is not on screen.
func (p Place) At(row Row) int { return p.at[row] }

// Row is the one on screen. The row that the player left may be empty now.
func (s *State) Row(p Place) Row {
	switch {
	case len(s.Rows[Choices]) > 0:
		return Choices
	case len(s.Rows[p.row]) > 0:
		return p.row
	case p.row == Recent:
		return Consoles
	}
	return Recent
}

func (s *State) Selected(p Place) *Item {
	row := s.Row(p)
	return &s.Rows[row][p.at[row]]
}

// Index is the selection among the entries of the page. Search comes first,
// then the rows from top to bottom.
func (s *State) Index(p Place) int {
	if p.Search {
		return 0
	}
	first, _ := s.Range(p)
	return first + p.at[s.Row(p)]
}

// Range is where the entries of the row on screen begin and end.
func (s *State) Range(p Place) (first, end int) {
	first = 1
	row := s.Row(p)
	for _, before := range s.Rows[:row] {
		first += len(before)
	}
	return first, first + len(s.Rows[row])
}

// Follow finds the place again in a page that has just loaded. When an item is
// gone, the one that took its position gets the focus.
func (s *State) Follow(p Place) Place {
	for row, items := range s.Rows {
		if len(items) == 0 {
			continue
		}
		if i := slices.IndexFunc(items, func(item Item) bool { return item.Key == p.keys[row] }); i >= 0 {
			p.at[row] = i
		}
		p.at[row] = min(p.at[row], len(items)-1)
		p.keys[row] = items[p.at[row]].Key
	}
	if !s.Partial {
		p = s.Stay(p)
	}
	return p
}

// Stay makes the row on screen the one to return to.
func (s *State) Stay(p Place) Place {
	if row := s.Row(p); row != Choices {
		p.row = row
	}
	return p
}

// Select moves to an entry of the row on screen.
func (s *State) Select(p Place, index int) Place {
	first, _ := s.Range(p)
	row := s.Row(p)
	p.at[row] = index - first
	p.keys[row] = s.Rows[row][index-first].Key
	return s.Stay(p)
}

// Other is the row that Up or Down leads to.
func (s *State) Other(p Place) (row Row, down, ok bool) {
	switch s.Row(p) {
	case Recent:
		return Consoles, true, len(s.Rows[Consoles]) > 0
	case Consoles:
		return Recent, false, len(s.Rows[Recent]) > 0
	}
	return 0, false, false
}

// Switch moves to the other row, when it lies in that direction.
func (s *State) Switch(p Place, down bool) (Place, bool) {
	row, lower, ok := s.Other(p)
	if !ok || lower != down {
		return p, false
	}
	p.row = row
	return p, true
}
