package app

import (
	"github.com/NickBevers/iglo-home/internal/ui/home"
	"github.com/NickBevers/iglo-home/internal/ui/settings"
)

func settingsPages(sections []home.Section, options Options) settings.Pages {
	groups := sections[home.Settings].Groups
	facts := func(items []home.Fact) []settings.Row {
		rows := make([]settings.Row, 0, len(items))
		for _, fact := range items {
			rows = append(rows, settings.Row{Label: fact.Label, Value: fact.Value})
		}
		return rows
	}
	display := groups[1].Facts
	pages := settings.Pages{
		settings.Display: {
			{Rows: []settings.Row{
				{Label: "Output", Detail: "Video output mode", Value: display[0].Value},
				{Label: "Menus drawn at", Detail: "Interface resolution", Value: display[1].Value},
			}},
			{Label: "Display details", Rows: facts(display[2:])},
		},
		settings.Remote: {{Label: "Supported input", Rows: facts(groups[2].Facts)}},
		settings.About:  {{Rows: facts(groups[0].Facts)}},
	}
	if options.Phone != "" {
		pages[settings.Remote] = append([]settings.Group{
			{Rows: []settings.Row{
				{Label: "Phone remote", Detail: "Open this address on a phone on the same local network.", Value: options.Phone, Accent: true},
			}},
		}, pages[settings.Remote]...)
	}
	videoName, videoDetail := "Iglo Video", "Set up a video provider to browse your library."
	if options.Films.Provider != nil {
		videoName = options.Films.Provider.Name()
		videoDetail = "Films and series library"
		if options.Films.Fallback != nil {
			videoDetail = "Jellyfin fallback available"
		}
	}
	gamesDetail := "Add a game streaming host in local config to enable Games."
	if options.Games != nil {
		gamesDetail = "Game streaming"
	}
	pages[settings.Services] = []settings.Group{{Rows: []settings.Row{
		settingsService(videoName, videoDetail, options.Films.Provider != nil),
		settingsService("Iglo Music", "iglo-music-player", options.Music != nil),
		settingsService("Wolf and Moonlight", gamesDetail, options.Games != nil),
	}}}
	return pages
}

func settingsService(label, detail string, configured bool) settings.Row {
	status := "Setup needed"
	if configured {
		status = "Configured"
	}
	return settings.Row{Label: label, Detail: detail, Value: status, Badge: true, Accent: configured}
}
