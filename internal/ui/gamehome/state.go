// Package gamehome draws the pages where a game is chosen: the start page of
// Games, the list of a console and the search. The scene of the one that has the
// focus lies behind them.
package gamehome

import (
	"slices"
	"strconv"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/viewport"
)

type Row int

const (
	Recent Row = iota
	Consoles
	Choices // what is left when the service gives no consoles
	Games   // of one console, a grid with several lines
	Matches // of a search
	rows
)

var headings = [Games]string{"Recently played", "Consoles", "Choose"}

// MoreKey is the key of the last item, which loads more games.
const MoreKey = "more"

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
	// Name is the console of a list, and of a page that takes its place.
	Name  string
	Total int  // of games or matches, as far as known
	More  bool // the service has more than these
	Part  int  // where the part that loaded last begins
	// Names are those of all consoles, which share one size.
	Names []string
	// Groups are the categories of the console, nil for a list without any. The
	// grid has the games of the one at Group.
	Groups  []Group
	Group   int
	Loading bool           // its games are on their way
	Failed  bool           // they did not come
	Look    gamescene.Look // of the console
}

// NearEnd says that the next part is worth loading. The one that loaded last has
// to be in use first, so at most one waits ahead. On the last line it can be out
// of reach for Down, and then the next one is due as well.
func (s *State) NearEnd(p Place) bool {
	row := s.Row(p)
	at, count := p.at[row], 0
	if count, _ = s.loaded(row); at < s.Part && (row != Games || at/theme.GameTilesShown < lines(count)-1) {
		return false
	}
	switch row {
	case Games:
		return lines(count)-1-at/theme.GameTilesShown <= theme.GameMoreRows
	case Matches:
		return count-1-at <= theme.GameMoreRows*theme.GameTilesShown
	}
	return false
}

// loaded counts the games or matches without the item that loads more.
func (s *State) loaded(row Row) (count int, more bool) {
	count = len(s.Rows[row])
	if count > 0 && s.Rows[row][count-1].Key == MoreKey {
		return count - 1, true
	}
	return count, false
}

func (s *State) total(row Row) string {
	count, tile := s.loaded(row)
	more := tile || s.More
	switch {
	case more && s.Total > count:
		return Number(s.Total)
	case more:
		return Number(count) + "+"
	}
	return Number(count)
}

// Number writes a count with a comma for the thousands.
func Number(count int) string {
	digits := strconv.Itoa(count)
	for at := len(digits) - 3; at > 0; at -= 3 {
		digits = digits[:at] + "," + digits[at:]
	}
	return digits
}

// Found says how many matches a search has.
func (s *State) Found() string {
	count, tile := s.loaded(Matches)
	label := strconv.Itoa(count) + " matches"
	if count == 1 {
		label = "1 match"
	}
	if tile || s.More {
		return "More than " + label
	}
	return label
}

// Place is where the remote is. It outlives a reload and a page without answer.
// The zero value opens on the first recent game.
type Place struct {
	Search bool // Search in the header has the keys
	Level  Level
	row    Row
	at     [rows]int
	keys   [rows]string
	first  int // line of the grid at the top
	held   int // the first match on screen plus one, when others joined them
}

// At is the position in a row, also in the one that is not on screen.
func (p Place) At(row Row) int { return p.at[row] }

// Row is the one on screen. The row that the player left may be empty now.
func (s *State) Row(p Place) Row {
	if s.Groups != nil {
		return Games
	}
	for row := Choices; row < rows; row++ {
		if len(s.Rows[row]) > 0 {
			return row
		}
	}
	switch {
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
	if p.Search || s.Groups != nil && len(s.Rows[Games]) == 0 {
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
		// The games that were asked for take the place of the item that loads them.
		if key := p.keys[row]; key != MoreKey {
			if i := slices.IndexFunc(items, func(item Item) bool { return item.Key == key }); i >= 0 {
				p.at[row] = i
			}
		}
		p.at[row] = min(p.at[row], len(items)-1)
		p.keys[row] = items[p.at[row]].Key
	}
	if s.Groups != nil && len(s.Rows[Games]) == 0 {
		p.Level = OnGroups
	} else if len(s.Groups) == 1 && p.Level == OnGroups {
		p.Level = InGames // one category needs no names
	}
	p = s.reveal(p)
	if !s.Partial {
		p = s.Stay(p)
	}
	return p
}

// Hold keeps the matches on screen in their place when others have joined them.
func (s *State) Hold(p Place, before *State, was Place) Place {
	old, now := View{State: before, Place: was}, View{State: s, Place: p}
	first, _ := old.window()
	if at, _ := now.window(); at != first && now.row() == Matches {
		p.held = first + 1
	}
	return p
}

func lines(count int) int { return (count + theme.GameTilesShown - 1) / theme.GameTilesShown }

func (s *State) reveal(p Place) Place {
	line := p.at[Games] / theme.GameTilesShown
	p.first = viewport.Reveal(p.first, line, line+1, theme.GameGridRows, lines(len(s.Rows[Games])))
	return p
}

// Step is where an arrow leads in a grid. Up on the first line stays, as the
// other arrows do at their end.
func (s *State) Step(index int, key input.Kind) int {
	const columns = theme.GameTilesShown
	at, count := index-1, len(s.Rows[Games])
	switch {
	case key == input.Left && at%columns > 0:
		at--
	case key == input.Right && at%columns < columns-1:
		at = min(at+1, count-1)
	case key == input.Up && at >= columns:
		at -= columns
	case key == input.Down && at/columns < (count-1)/columns:
		at = min(at+columns, count-1)
	}
	return at + 1
}

// FirstLine says that Up leaves the grid.
func (s *State) FirstLine(p Place) bool { return p.at[Games] < theme.GameTilesShown }

// Near gives the items that need box art with their place among the entries of
// the page, the closest first, until yield returns false.
func (s *State) Near(p Place, yield func(index int, item *Item) bool) {
	const columns = theme.GameTilesShown
	row := Recent
	for _, other := range [...]Row{Games, Matches} {
		if len(s.Rows[other]) > 0 {
			row = other
		}
	}
	items, first := s.Rows[row], 1
	for _, before := range s.Rows[:row] {
		first += len(before)
	}
	// around goes outward from a position between two others.
	around := func(at, from, end, reach int) bool {
		for away := range reach {
			for _, i := range [...]int{at + away, at - away} {
				if i >= from && i < min(end, len(items)) && !yield(first+i, &items[i]) {
					return false
				}
				if away == 0 {
					break
				}
			}
		}
		return true
	}
	at := p.at[row]
	if row != Games {
		around(at, 0, len(items), theme.GameReach)
		return
	}
	line := func(line int) bool {
		start := line * columns
		return line < 0 || around(start+at%columns, start, start+columns, columns)
	}
	// The line of the selection, then the rest of the screen, then beyond it.
	if !line(at / columns) {
		return
	}
	for shown := p.first; shown < p.first+theme.GameGridRows; shown++ {
		if shown != at/columns && !line(shown) {
			return
		}
	}
	for away := range theme.GameRowsReach {
		if !line(p.first+theme.GameGridRows+away) || !line(p.first-1-away) {
			return
		}
	}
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
	if at := p.at[Matches]; at < p.held-1 || at >= p.held-1+theme.GameTilesShown {
		p.held = 0
	}
	return s.Stay(s.reveal(p))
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
