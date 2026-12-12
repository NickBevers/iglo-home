package jellyfin

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/NickBevers/iglo-home/internal/video"
)

func TestMatch(t *testing.T) {
	const metadata = `{"Id":"movie","Type":"Movie","Name":"Quiet Harbor","ProductionYear":2024}`
	const provider = `{"Id":"by_id","Type":"Movie","Name":"Port tranquille","ProviderIds":{"Tmdb":"123"}}`
	const otherProvider = `{"Id":"by_id_2","Type":"Movie","Name":"Quiet Harbor","ProviderIds":{"Tmdb":"123"}}`
	const wrongYear = `{"Id":"other","Type":"Movie","Name":"Quiet Harbor","ProductionYear":2025}`
	const conflicting = `{"Id":"other","Type":"Movie","Name":"Quiet Harbor","ProductionYear":2024,"ProviderIds":{"Tmdb":"456"}}`
	const episode = `{"Id":"episode","Type":"Episode","Name":"Pilot","ProductionYear":2024,"SeriesName":"The Orchard","ParentIndexNumber":0,"IndexNumber":1}`
	const unknownSeason = `{"Id":"episode","Type":"Episode","Name":"Pilot","ProductionYear":2024,"SeriesName":"The Orchard","IndexNumber":1}`
	const grouped = `{"Id":"episode","Type":"Episode","Name":"Pilot","ProductionYear":2024,"SeriesName":"The Orchard","ParentIndexNumber":0,"IndexNumber":1,"IndexNumberEnd":2}`
	film := video.Item{Kind: video.Film, Title: "Quiet Harbor", Year: 2024, ProviderIDs: map[string]string{"tmdb": "123"}}
	special := video.Item{Kind: video.Episode, Title: "Pilot", Year: 2024, SeriesTitle: "The Orchard", Season: 0, Episode: 1, Numbered: true}

	for _, tt := range []struct {
		name        string
		item        video.Item
		pages       []string
		series      video.Item
		seriesRows  string
		seriesCount int
		want        string
	}{
		{name: "provider ID before metadata", item: film, pages: []string{metadata, provider}, want: "by_id"},
		{name: "ambiguous provider IDs", item: film, pages: []string{provider, otherProvider, metadata}},
		{name: "title and year", item: film, pages: []string{wrongYear, metadata}, want: "movie"},
		{name: "ambiguous metadata", item: film, pages: []string{metadata, `{"Id":"dup","Type":"Movie","Name":"Quiet Harbor","ProductionYear":2024}`}},
		{name: "conflicting provider ID", item: film, pages: []string{conflicting}},
		{name: "none", item: film, pages: []string{wrongYear}},
		{name: "special episode", item: special, pages: []string{episode}, want: "episode"},
		{name: "unknown season", item: special, pages: []string{unknownSeason}},
		{name: "grouped episodes", item: special, pages: []string{grouped}},
		{
			name: "series provider ID before name", item: special, pages: []string{episode}, want: "episode",
			series:      video.Item{Title: "The Orchard", ProviderIDs: map[string]string{"tvdb": "880"}},
			seriesRows:  `{"Id":"wrong","Type":"Series","Name":"The Orchard"},{"Id":"orchard","Type":"Series","Name":"Localized Name","ProviderIds":{"Tvdb":"880"}}`,
			seriesCount: 2,
		},
		{
			name: "ambiguous series name", item: special,
			seriesRows:  `{"Id":"wrong","Type":"Series","Name":"The Orchard"},{"Id":"orchard","Type":"Series","Name":"The Orchard"}`,
			seriesCount: 2,
		},
		{
			name:  "unnumbered episode provider ID",
			item:  video.Item{Kind: video.Episode, SeriesTitle: "The Orchard", ProviderIDs: map[string]string{"tvdb": "111"}},
			pages: []string{`{"Id":"episode","Type":"Episode","ProviderIds":{"Tvdb":"111"}}`},
			want:  "episode",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			series := tt.series
			if series.Title == "" {
				series.Title = tt.item.SeriesTitle
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query()
				start, err := strconv.Atoi(query.Get("startIndex"))
				if r.Method != http.MethodGet || r.URL.Path != "/Items" || query.Get("fields") != "ProviderIds" ||
					query.Get("recursive") != "true" || query.Get("userId") != "viewer" || err != nil || start < 0 {
					t.Errorf("unexpected Jellyfin lookup %s %s", r.Method, r.URL)
					http.NotFound(w, r)
					return
				}
				if tt.item.Kind == video.Episode && query.Get("includeItemTypes") == "Series" && start == 0 {
					rows, count := tt.seriesRows, tt.seriesCount
					if count == 0 {
						rows, count = `{"Id":"orchard","Type":"Series","Name":"The Orchard"}`, 1
					}
					fmt.Fprintf(w, `{"Items":[%s],"TotalRecordCount":%d}`, rows, count)
					return
				}
				season := ""
				if tt.item.Numbered {
					season = strconv.Itoa(tt.item.Season)
				}
				if tt.item.Kind == video.Episode && (query.Get("includeItemTypes") != "Episode" ||
					query.Get("parentId") != "orchard" || query.Get("parentIndexNumber") != season) {
					t.Errorf("episode lookup must be scoped to its series and season: %s", r.URL)
				}
				if start >= len(tt.pages) {
					t.Errorf("unexpected candidate page %s", r.URL)
					http.NotFound(w, r)
					return
				}
				fmt.Fprintf(w, `{"Items":[%s],"TotalRecordCount":%d}`, tt.pages[start], len(tt.pages))
			}))
			defer server.Close()
			client, err := New(server.URL, "tv", "test")
			if err != nil {
				t.Fatal(err)
			}
			client, err = client.Authenticated(Session{Server: server.URL, DeviceID: "tv", UserID: "viewer", Token: "test-token"})
			if err != nil {
				t.Fatal(err)
			}
			match, err := (catalog{client}).Match(t.Context(), tt.item, series)
			if err != nil || match.ID != tt.want {
				t.Fatalf("matched %q, want %q, error %v", match.ID, tt.want, err)
			}
		})
	}
}
