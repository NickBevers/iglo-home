package jellyfin

import (
	"encoding/json"
	"testing"

	"github.com/NickBevers/iglo-home/internal/video"
)

func TestCataloguePageRetainsSeriesAndSeasonIdentity(t *testing.T) {
	const payload = `[
	  {"Id":"season","Type":"Season","SeriesId":"show","IndexNumber":2},
	  {"Id":"episode","Type":"Episode","SeriesId":"show","SeasonId":"season","ParentIndexNumber":2,"IndexNumber":12}
	]`
	var response []Item
	if err := json.Unmarshal([]byte(payload), &response); err != nil {
		t.Fatal(err)
	}
	got := page(response).Items
	if got[0].Kind != video.Season || got[0].SeriesID != "show" || got[0].Season != 2 || got[0].Episode != 0 {
		t.Fatalf("season = %+v", got[0])
	}
	if got[1].SeriesID != "show" || got[1].SeasonID != "season" || got[1].Season != 2 || got[1].Episode != 12 || !got[1].Numbered {
		t.Fatalf("episode = %+v", got[1])
	}
}
