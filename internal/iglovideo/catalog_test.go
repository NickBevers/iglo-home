package iglovideo

import (
	"encoding/json"
	"testing"

	"github.com/NickBevers/iglo-home/internal/video"
)

func TestCataloguePageRetainsSeriesAndSeasonIdentity(t *testing.T) {
	const payload = `{
	  "state": "ok",
	  "items": [
	    {"id":"season","kind":"season","numbering":{"series_id":"show","season_number":2}},
	    {"id":"episode","kind":"episode","numbering":{"series_id":"show","season_id":"season","season_number":2,"episode_number":12}},
	    {"id":"special","kind":"episode","numbering":{"series_id":"show","season_id":"absolute","absolute_number":126}}
	  ]
	}`
	var response Collection[Item]
	if err := json.Unmarshal([]byte(payload), &response); err != nil {
		t.Fatal(err)
	}
	got := page(response).Items
	if got[0].Kind != video.Season || got[0].SeriesID != "show" || got[0].Season != 2 {
		t.Fatalf("season = %+v", got[0])
	}
	if got[1].SeriesID != "show" || got[1].SeasonID != "season" || got[1].Season != 2 || got[1].Episode != 12 || !got[1].Numbered {
		t.Fatalf("episode = %+v", got[1])
	}
	if got[2].SeasonID != "absolute" || got[2].Episode != 126 || got[2].Numbered {
		t.Fatalf("absolute episode = %+v", got[2])
	}
}
