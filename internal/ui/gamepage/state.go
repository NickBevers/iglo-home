// Package gamepage draws the page of one game: its cards, the lists of its
// checkpoints and save backups, and the questions over them.
package gamepage

import (
	"image/color"
	"math"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/viewport"
)

// Subject is the game. All its pages share it, so box art that comes late
// reaches each of them.
type Subject struct {
	Title, Console string
	Look           gamescene.Look
	Art            *gamehome.Front // nil without any
}

// Item is a card, or a row of a list.
type Item struct {
	Icon         gamescene.Icon
	Name, Detail string
	Action       string // what OK does, in one word
	Mark         string // at the right of a row
}

// Dialog is a question or an answer over the page.
type Dialog struct {
	Meta, Heading, Text string
	Fact, Value         string // set apart in a panel, empty without one
	Error               string
	Buttons             []string // empty while a change is on its way
}

// Problem says why a game did not start. The items are what to do about it.
type Problem struct {
	Headline, Text string
	Back           string // where Back leads, in the hint
}

// Words is a page of text, such as the steps to pair.
type Words struct {
	Meta, Heading, Text string
	More                string // in small letters
	PIN                 string // large, with Text below it. It never goes to a log
	Steps               []string
	Dots                bool   // the steps are choices, in no order
	Waits               bool   // for the Wolf apps, and Text comes when that takes long
	Back                string // what Back does, when that is not Return
}

type State struct {
	*Subject
	EventSave bool   // the page is about the event save
	List      string // the heading of a list, empty on the page of the game
	Detail    string
	Items     []Item
	Dialog    *Dialog
	Problem   *Problem // in place of what else the page says
	Apps      bool     // the items are Wolf apps, in one row or a grid
	Words     *Words   // a page that tells something, with a button at most
	At        int      // the item under a dialog, or the one that is opening
	// Version names the file on the page of the game, and Versions counts them.
	// Both make a button below the title, which comes after the items.
	Version, Versions string
	Note              string // about the saves of the other versions
}

// HasVersions says that the page has the button.
func (s *State) HasVersions() bool {
	return s.Versions != "" && s.List == "" && s.Dialog == nil
}

// Header is the button in the header that has the keys.
type Header int

const (
	NoButton Header = iota
	AtSettings
	AtHome
)

// View is a state with what the screen around it knows.
type View struct {
	*State
	Focus    int  // an item, or a button of the dialog
	First    int  // the first row of a list on screen
	Opening  bool // At opens, and only Back works
	Starting Start
	Waited   int    // 1 when a load takes a moment, 2 when it takes long
	Step     int    // how far the other items have left, up to theme.GameStartSteps
	Said     string // what just happened, in place of the detail
	Section  string
	Notice   string // an error, which says what to do
	Header   Header
	Settings bool // the header has a settings button
	Now      time.Time
	Animated bool
	// Chrome draws the header buttons, which a dialog must darken too.
	Chrome func()
}

func (v *View) selected() int {
	if v.Dialog != nil || v.Opening {
		return v.At
	}
	return v.Focus
}

// Start is how far the focused item is with its game. That item stays on screen
// and says so, and the others leave.
type Start int

const (
	NotStarting Start = iota
	Pressed
	Preparing // it takes a moment
	Closing   // the game before it still has to go
	Slow
	Handover // the last picture before Moonlight has the screen
	Returned // the first one after it
)

var startWords = [...]struct{ name, detail string }{
	Pressed:   {"Starting", ""},
	Preparing: {"Getting your game ready", ""},
	Closing:   {"Closing the last game first", "Yours is next"},
	Slow:      {"This takes longer than usual", "You can wait, or press Back"},
	Handover:  {"The picture is coming", "Moonlight opens the game"},
	Returned:  {"Welcome back", "Looking at your saves"},
}

// item is what the page shows of one. A row keeps its name, which tells the
// checkpoints apart.
func (v *View) item(index int) Item {
	item := v.Items[index]
	if v.Starting == NotStarting || index != v.selected() {
		return item
	}
	words := startWords[v.Starting]
	if v.List != "" {
		item.Detail = words.name
		return item
	}
	if item.Name = words.name; words.detail != "" {
		item.Detail = words.detail
	}
	return item
}

// stays says that an item is still on screen while another one starts.
func (v *View) stays(index int) bool {
	if v.Starting == NotStarting || index == v.selected() {
		return true
	}
	if v.List != "" {
		away := max(index-v.selected(), v.selected()-index)
		return away <= theme.GameStartSteps-v.Step && v.Step < theme.GameStartSteps
	}
	leaves := theme.GamePageColumns - index%theme.GamePageColumns
	if index >= theme.GamePageColumns {
		leaves = 1 // the second row goes first
	}
	return v.Step < leaves
}

// alone says that only the item that starts is left.
func (v *View) alone() bool {
	return v.Starting != NotStarting && v.Step >= theme.GameStartSteps
}

// onVersions says that the button with the version has the focus.
func (v *View) onVersions() bool {
	return v.HasVersions() && !v.Opening && v.Focus == len(v.Items)
}

func (v *View) focused() bool { return v.Header == NoButton }

func (v *View) accent() color.RGBA { return color.RGBA(v.Look.Palette[theme.GameAccent]) }

// Reveal scrolls a list as far as the selection needs.
func (v *View) Reveal() {
	if v.Apps {
		line := v.selected() / theme.GameTilesShown
		v.First = viewport.Reveal(v.First, line, line+1, theme.GameGridRows, v.lines())
		return
	}
	if at := v.selected(); v.List != "" {
		v.First = viewport.Reveal(v.First, at, at+1, v.rows(), len(v.Items))
	}
}

// rows is how many a list shows. An error takes the place of one.
func (v *View) rows() int {
	if v.Notice != "" {
		return theme.GameListRows - 1
	}
	return theme.GameListRows
}

// Shown is the part of the items on screen. Only a list can have more than fit.
func (v *View) Shown() (first, end int) {
	if v.Apps {
		first = v.First * theme.GameTilesShown
		return first, first + theme.GameGridRows*theme.GameTilesShown
	}
	if v.List == "" || v.Dialog != nil {
		return 0, math.MaxInt
	}
	return v.First, v.end()
}

func (v *View) end() int { return min(v.First+v.rows(), len(v.Items)) }

// Columns is how many items stand beside each other.
func (s *State) Columns() int {
	if s.Apps {
		return theme.GameTilesShown
	}
	return theme.GamePageColumns
}

// Move gives the next position for an arrow. When it is false the arrow leads
// up to the header.
func (s *State) Move(at int, key input.Kind) (int, bool) {
	last := max(0, len(s.Items)-1)
	switch {
	case s.Dialog != nil:
		if last = max(0, len(s.Dialog.Buttons)-1); key == input.Left || key == input.Up {
			return max(0, at-1), true
		}
		return min(last, at+1), true
	case s.List != "":
		switch key {
		case input.Up:
			return max(0, at-1), at > 0
		case input.Down:
			return min(last, at+1), true
		}
		return at, true
	}
	if at == len(s.Items) && s.HasVersions() {
		if key == input.Down {
			return 0, true
		}
		return at, key != input.Up
	}
	columns := s.Columns()
	column, row := at%columns, at/columns
	switch key {
	case input.Left:
		return at - min(1, column), true
	case input.Right:
		if column < columns-1 {
			at = min(last, at+1)
		}
	case input.Up:
		if row == 0 && s.HasVersions() {
			return len(s.Items), true
		}
		return at - min(1, row)*columns, row > 0
	case input.Down:
		if row < last/columns {
			at = min(last, at+columns)
		}
	}
	return at, true
}
