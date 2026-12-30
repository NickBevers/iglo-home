// Package settings draws the TV settings and moves focus within it.
package settings

import (
	"image"
	"image/color"
	"time"

	"github.com/NickBevers/iglo-home/internal/display/oledcare"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
	"github.com/NickBevers/iglo-home/internal/ui/homebutton"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/settings/brightness"
	"github.com/NickBevers/iglo-home/internal/ui/settings/playbackdefaults"
	"github.com/NickBevers/iglo-home/internal/ui/settings/sidebar"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

const (
	General = iota
	Films
	Music
	Games
	sectionCount
)

var labels = [sectionCount]string{"General", "Films and series", "Music", "Games"}

type Page int

const (
	Overview Page = iota
	Appearance
	Display
	Remote
	About
	PlaybackDefaults
	PairPhone
	Brightness
	GameAutosave
)

type Row struct {
	Label, Detail, Value string
	Accent, Badge        bool
	Toggle               *bool
	Target               Page
}

type Group struct {
	Label string
	Rows  []Row
}

type Pages struct {
	Sections [sectionCount][]Group
	Details  map[Page][]Group
}

func (p Pages) Actions(section int) []Page {
	var actions []Page
	for _, group := range p.Sections[section] {
		for _, row := range group.Rows {
			if row.Target != Overview {
				actions = append(actions, row.Target)
			}
		}
	}
	return actions
}

const (
	AnimatedBackground = iota
	IdleDimming
	IdleScreen
)

type AppearanceOptions struct {
	Animated   bool
	Idle       *oledcare.Level
	Deep       bool
	MusicVideo bool
}

type View struct {
	Selected, Focus int
	Page            Page
	InContent       bool
	ContentRow      int
	EntryRow        int
	PlaybackEditing bool
	HeaderFocused   bool
	PlaybackField   int
	BrightnessLevel int
}

func (v View) Move(kind input.Kind, hasIdle bool, actions []Page) View {
	if v.PlaybackEditing {
		return v.movePlayback(kind)
	}
	if v.Page == Brightness {
		switch kind {
		case input.Left:
			v.BrightnessLevel = max(0, v.BrightnessLevel-5)
		case input.Right:
			v.BrightnessLevel = min(100, v.BrightnessLevel+5)
		case input.Back:
			v.Page, v.ContentRow = Overview, v.EntryRow
		}
		return v
	}
	if v.Page != Overview && (kind == input.Left || kind == input.Back) {
		v.Page, v.ContentRow = Overview, v.EntryRow
		return v
	}
	if v.Page == PlaybackDefaults {
		return v.movePlayback(kind)
	}
	if v.Page == Appearance {
		switch kind {
		case input.Up:
			v.ContentRow = max(AnimatedBackground, v.ContentRow-1)
		case input.Down:
			if hasIdle {
				v.ContentRow = min(IdleScreen, v.ContentRow+1)
			}
		}
		return v
	}
	if v.Page != Overview {
		return v
	}
	if v.InContent {
		switch kind {
		case input.Left:
			v.InContent = false
		case input.Up:
			v.ContentRow = max(0, v.ContentRow-1)
		case input.Down:
			v.ContentRow = min(len(actions)-1, v.ContentRow+1)
		case input.OK:
			v.Page, v.EntryRow, v.ContentRow = actions[v.ContentRow], v.ContentRow, 0
		}
		return v
	}
	switch kind {
	case input.Up:
		v.Focus = max(0, v.Focus-1)
	case input.Down:
		v.Focus = min(sectionCount-1, v.Focus+1)
	case input.OK:
		v.Selected = v.Focus
	case input.Right:
		if v.Selected == v.Focus && len(actions) > 0 {
			v.InContent, v.ContentRow = true, 0
		}
	}
	return v
}

func (v View) movePlayback(kind input.Kind) View {
	if v.PlaybackEditing {
		switch kind {
		case input.Up:
			v.PlaybackField = 0
		case input.Down:
			v.PlaybackField = 1
		case input.Back:
			v.PlaybackEditing = false
		}
		return v
	}
	switch kind {
	case input.Up:
		v.ContentRow = max(0, v.ContentRow-1)
	case input.Down:
		v.ContentRow = min(len(playbackdefaults.Categories{})-1, v.ContentRow+1)
	case input.OK:
		v.PlaybackEditing, v.PlaybackField = true, 0
	}
	return v
}

type Screen struct {
	regular, bold *text.Fonts
	sidebar       sidebar.Screen
	playback      playbackdefaults.Screen
	brightness    brightness.Screen
	icons         *brandicon.Set
}

func New() (*Screen, error) {
	regular, err := text.New()
	if err != nil {
		return nil, err
	}
	bold, err := text.NewBold()
	if err != nil {
		return nil, err
	}
	icons, err := brandicon.Load()
	if err != nil {
		return nil, err
	}
	return &Screen{regular: regular, bold: bold, icons: icons, playback: playbackdefaults.New(regular, bold), brightness: brightness.New(regular, bold), sidebar: sidebar.New(regular, bold)}, nil
}

func (s *Screen) Draw(dst *image.RGBA, pages Pages, view View, appearance AppearanceOptions, defaults playbackdefaults.Categories, now time.Time) image.Rectangle {
	paint.Fill(dst, dst.Bounds(), theme.Background)
	s.drawTitle(dst)
	s.DrawTime(dst, now)
	s.DrawHome(dst, view.HeaderFocused)
	s.DrawSidebar(dst, view)
	s.DrawContent(dst, pages, view, appearance, defaults)
	return dst.Bounds()
}

func (s *Screen) drawTitle(dst *image.RGBA) {
	baseline := theme.HeaderBaseline
	x := theme.Left
	arrow := image.Pt(x+theme.SettingsArrowSize, baseline-theme.SettingsArrowSize)
	size := theme.SettingsArrowSize
	paint.Stroke(dst, arrow, arrow.Add(image.Pt(size, -size)), theme.SettingsArrowStroke, theme.Secondary)
	paint.Stroke(dst, arrow, arrow.Add(image.Pt(size, size)), theme.SettingsArrowStroke, theme.Secondary)
	paint.Stroke(dst, arrow, arrow.Add(image.Pt(2*size, 0)), theme.SettingsArrowStroke, theme.Secondary)
	x += 3*size + theme.SettingsArrowGap
	home := "Home" + theme.Separator
	s.bold.Draw(dst, image.Pt(x, baseline), theme.SettingsHeadingText, theme.Secondary, home)
	x += s.bold.Width(theme.SettingsHeadingText, home)
	s.bold.Draw(dst, image.Pt(x, baseline), theme.SettingsHeadingText, theme.Text, "Settings")
}

func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	area := image.Rect(theme.SectionHomeLeft-theme.ClockWidth, theme.SafeY, theme.Right, theme.HeaderBaseline+theme.SettingsHeaderPad)
	paint.Fill(dst, area, theme.Background)
	clock := now.Format(theme.ClockFormat)
	x := area.Max.X - s.bold.Width(theme.SettingsClockText, clock)
	s.bold.Draw(dst, image.Pt(x, s.bold.CenteredBaseline(theme.SettingsClockText, theme.SectionHeaderCenterY, clock)), theme.SettingsClockText, theme.Text, clock)
	date := now.Format(theme.DateFormat)
	x = theme.SectionHomeLeft - theme.SettingsGearGap - s.regular.Width(theme.SettingsBodyText, date)
	s.regular.Draw(dst, image.Pt(x, s.regular.CenteredBaseline(theme.SettingsBodyText, theme.SectionHeaderCenterY, date)), theme.SettingsBodyText, theme.Secondary, date)
	return area
}

func (s *Screen) DrawHome(dst *image.RGBA, focused bool) image.Rectangle {
	return homebutton.Draw(dst, s.icons, homebutton.Bounds(), focused)
}

func (s *Screen) DrawSidebar(dst *image.RGBA, view View) image.Rectangle {
	focus := view.Focus
	if view.InContent || view.HeaderFocused {
		focus = -1
	}
	return s.sidebar.Draw(dst, labels[:], view.Selected, focus)
}

func (s *Screen) DrawContent(dst *image.RGBA, pages Pages, view View, appearance AppearanceOptions, defaults playbackdefaults.Categories) image.Rectangle {
	area := image.Rect(theme.FilmRailContentLeft-theme.FocusRing, theme.SettingsRailContentY-theme.FocusRing, theme.Right+theme.FocusRing, theme.Bottom)
	paint.Fill(dst, area, theme.Background)
	if view.Page == PlaybackDefaults {
		s.playback.Draw(dst, defaults, playbackdefaults.View{Focused: view.InContent && !view.HeaderFocused, Editing: view.PlaybackEditing, Category: view.ContentRow, Field: view.PlaybackField})
		return area
	}
	if view.Page == Brightness {
		s.brightness.Draw(dst, view.BrightnessLevel, view.InContent && !view.HeaderFocused)
		return area
	}
	if view.Page == Appearance {
		s.drawAppearance(dst, view, appearance)
		return area
	}
	y := theme.SettingsRailContentY
	groups := pages.Sections[view.Selected]
	if view.Page != Overview {
		groups = pages.Details[view.Page]
	}
	action := 0
	for _, group := range groups {
		if group.Label != "" {
			s.bold.Draw(dst, image.Pt(theme.FilmRailContentLeft, y+theme.SettingsSectionText), theme.SettingsSectionText, theme.Secondary, group.Label)
			y += theme.SettingsSectionHeight
		}
		if len(group.Rows) > 0 && group.Rows[0].Target != Overview {
			for _, row := range group.Rows {
				box := image.Rect(theme.FilmRailContentLeft, y, theme.Right, y+theme.SettingsDetailRow)
				s.preferenceRow(dst, box, view.InContent && !view.HeaderFocused && view.ContentRow == action)
				content := box.Inset(theme.SettingsRowPad)
				s.rowLabel(dst, content, row.Label, row.Detail)
				if row.Toggle != nil {
					s.toggleSwitch(dst, box, *row.Toggle)
				} else {
					s.line(s.bold, dst, content, theme.SettingsBodyText, theme.Focus, "Open", true)
				}
				y = box.Max.Y + theme.SettingsGroupGap
				action++
			}
			continue
		}
		s.drawGroup(dst, &y, group.Rows)
		y += theme.SettingsGroupGap
	}
	return area
}

func (s *Screen) drawAppearance(dst *image.RGBA, view View, appearance AppearanceOptions) {
	row := image.Rect(theme.FilmRailContentLeft, theme.SettingsRailContentY, theme.Right, theme.SettingsRailContentY+theme.SettingsToggleRow)
	focused := view.InContent && !view.HeaderFocused && view.ContentRow == AnimatedBackground
	s.preferenceRow(dst, row, focused)
	s.toggleSwitch(dst, row, appearance.Animated)
	detail := "Animate the Home dashboard and Now Playing backgrounds."
	if appearance.MusicVideo {
		detail = "Animate the Home dashboard background."
	}
	s.rowLabel(dst, row.Inset(theme.SettingsRowPad), "Animated background", detail)
	if appearance.Idle != nil {
		s.drawOLEDCare(dst, row.Max.Y+theme.SettingsGroupGap/2, appearance, view)
	}
}

func (s *Screen) toggleSwitch(dst *image.RGBA, row image.Rectangle, enabled bool) {
	at := image.Pt(row.Max.X-theme.SettingsRowPad-theme.SettingsSwitchWidth, row.Min.Y+(row.Dy()-theme.SettingsSwitchHeight)/2)
	track := image.Rectangle{Min: at, Max: at.Add(image.Pt(theme.SettingsSwitchWidth, theme.SettingsSwitchHeight))}
	trackFill, knobInk, labelInk, label := theme.SettingsSwitchOff, theme.Text, theme.Secondary, "Off"
	knob := track.Inset(theme.SettingsSwitchInset)
	knob.Max.X = knob.Min.X + knob.Dy()
	if enabled {
		trackFill, knobInk, labelInk, label = theme.Focus, theme.SettingsSwitchOnKnob, theme.Focus, "On"
		knob = knob.Add(image.Pt(track.Max.X-theme.SettingsSwitchInset-knob.Max.X, 0))
	}
	paint.Outlined(dst, track, track.Dy()/2, theme.HintCapBorder, theme.KeyBorder, trackFill)
	paint.Rounded(dst, knob, knob.Dy()/2, knobInk)
	status := image.Rect(track.Min.X-theme.SettingsSwitchLabelWidth, row.Min.Y, track.Min.X-theme.SettingsSwitchLabelGap, row.Max.Y)
	s.line(s.bold, dst, status, theme.SettingsBodyText, labelInk, label, true)
}

func (s *Screen) preferenceRow(dst *image.RGBA, row image.Rectangle, focused bool) {
	fill, border, stroke := theme.SettingsPanel, theme.DashboardBorder, theme.HintCapBorder
	if focused {
		fill, border, stroke = theme.FocusSurface, theme.Focus, theme.FocusRing
	}
	paint.Outlined(dst, row, theme.SettingsRadius, stroke, border, fill)
}

func (s *Screen) drawOLEDCare(dst *image.RGBA, bottom int, appearance AppearanceOptions, view View) {
	level := *appearance.Idle
	focused := view.InContent && !view.HeaderFocused && view.ContentRow == IdleDimming
	y := bottom + theme.SettingsOLEDGap
	s.bold.Draw(dst, image.Pt(theme.FilmRailContentLeft, y+theme.SettingsSectionText), theme.SettingsSectionText, theme.Text, "OLED care")
	y += theme.SettingsSectionHeight
	row := image.Rect(theme.FilmRailContentLeft, y, theme.Right, y+theme.SettingsToggleRow)
	s.preferenceRow(dst, row, focused)
	content := row.Inset(theme.SettingsRowPad)
	content.Max.X -= theme.SettingsOLEDLevelWidth
	s.rowLabel(dst, content, "Dim when idle", "Dims after 1 minute. Press an arrow to restore brightness.")
	levelArea := image.Rect(content.Max.X, row.Min.Y, row.Max.X-theme.SettingsRowPad, row.Max.Y)
	ink := theme.Focus
	if level == oledcare.Off {
		ink = theme.Secondary
	}
	s.line(s.bold, dst, levelArea, theme.SettingsLabelText, ink, level.String(), true)
	row = row.Add(image.Pt(0, row.Dy()+theme.SettingsGroupGap/2))
	s.preferenceRow(dst, row, view.InContent && !view.HeaderFocused && view.ContentRow == IdleScreen)
	content = row.Inset(theme.SettingsRowPad)
	content.Max.X -= theme.SettingsSwitchWidth + theme.SettingsSwitchLabelWidth
	s.rowLabel(dst, content, "Dark idle screen", "After 5 minutes, show a faint moving Iglo mark. Music keeps playing.")
	s.toggleSwitch(dst, row, appearance.Deep)
	if focused {
		s.regular.Draw(dst, image.Pt(row.Min.X+theme.SettingsHintInset, row.Max.Y+theme.SettingsHintY), theme.SettingsBodyText, theme.Secondary, "Press OK to change dimming strength.")
	}
}

func (s *Screen) drawGroup(dst *image.RGBA, y *int, rows []Row) {
	if len(rows) == 0 {
		return
	}
	heights := theme.SettingsValueRow * len(rows)
	for _, row := range rows {
		if row.Detail != "" {
			heights += theme.SettingsDetailRow - theme.SettingsValueRow
		}
	}
	box := image.Rect(theme.FilmRailContentLeft, *y, theme.Right, *y+heights)
	paint.Outlined(dst, box, theme.SettingsRadius, theme.HintCapBorder, theme.DashboardBorder, theme.SettingsPanel)
	for index, row := range rows {
		height := theme.SettingsValueRow
		if row.Detail != "" {
			height = theme.SettingsDetailRow
		}
		rect := image.Rect(box.Min.X+theme.SettingsRowPad, *y, box.Max.X-theme.SettingsRowPad, *y+height)
		valueWidth := rect.Dx() / 2
		if row.Badge {
			valueWidth = s.bold.Width(theme.SettingsBodyText, row.Value) + 2*theme.SettingsBadgePad
		}
		value := image.Rect(rect.Max.X-valueWidth, rect.Min.Y, rect.Max.X, rect.Max.Y)
		label := image.Rect(rect.Min.X, rect.Min.Y, value.Min.X-theme.SettingsRowPad, rect.Max.Y)
		s.rowLabel(dst, label, row.Label, row.Detail)
		s.drawValue(dst, value, row)
		*y += height
		if index+1 < len(rows) {
			paint.Fill(dst, image.Rect(box.Min.X+theme.HintCapBorder, *y, box.Max.X-theme.HintCapBorder, *y+theme.HintCapBorder), theme.DashboardBorder)
		}
	}
}

func (s *Screen) rowLabel(dst *image.RGBA, rect image.Rectangle, label, detail string) {
	if detail == "" {
		s.line(s.regular, dst, rect, theme.SettingsBodyText, theme.Secondary, label, false)
		return
	}
	center := (rect.Min.Y + rect.Max.Y) / 2
	title := image.Rect(rect.Min.X, center-2*theme.SettingsLabelGap, rect.Max.X, center)
	body := image.Rect(rect.Min.X, center, rect.Max.X, center+2*theme.SettingsLabelGap)
	s.line(s.bold, dst, title, theme.SettingsLabelText, theme.Text, label, false)
	s.line(s.regular, dst, body, theme.SettingsBodyText, theme.Secondary, detail, false)
}

func (s *Screen) drawValue(dst *image.RGBA, rect image.Rectangle, row Row) {
	if row.Badge {
		center := (rect.Min.Y + rect.Max.Y) / 2
		box := image.Rect(rect.Min.X, center-theme.SettingsBadgeHeight/2, rect.Max.X, center+theme.SettingsBadgeHeight/2)
		fill, border, ink := theme.SettingsSwitchOff, theme.KeyBorder, theme.Text
		if row.Accent {
			fill, border, ink = theme.SettingsReadyFill, theme.SettingsReadyFill, theme.SettingsReadyText
		}
		paint.Outlined(dst, box, theme.SettingsTabRadius, theme.HintCapBorder, border, fill)
		box.Min.X += theme.SettingsBadgePad
		box.Max.X -= theme.SettingsBadgePad
		s.line(s.bold, dst, box, theme.SettingsBodyText, ink, row.Value, true)
	} else if row.Accent {
		s.line(s.bold, dst, rect, theme.SettingsBodyText, theme.Focus, row.Value, true)
	} else {
		s.line(s.regular, dst, rect, theme.SettingsBodyText, theme.Text, row.Value, true)
	}
}

func (s *Screen) line(fonts *text.Fonts, dst *image.RGBA, rect image.Rectangle, size int, ink color.RGBA, label string, right bool) {
	if rect.Empty() || label == "" {
		return
	}
	x := rect.Min.X
	if right {
		x = max(x, rect.Max.X-fonts.Width(size, label))
	}
	baseline := fonts.CenteredBaseline(size, (rect.Min.Y+rect.Max.Y)/2, label)
	fonts.Draw(dst.SubImage(rect).(*image.RGBA), image.Pt(x, baseline), size, ink, label)
}
