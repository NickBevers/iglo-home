package jellyfin

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/NickBevers/iglo-home/internal/video"
)

type matchCandidate struct {
	Item
	ProviderIDs    map[string]string
	IndexNumberEnd *int
}

const (
	noMatch = iota
	metadataMatch
	providerMatch
)

// Match reads every candidate page before accepting a unique match.
// Jellyfin v12.4 ItemsController uses parentId and recursive to scope an
// episode query under a series, and parentIndexNumber to select its season.
// Checked against the v12.4 source on 2026-12-12.
func (c catalog) Match(ctx context.Context, source, series video.Item) (video.Item, error) {
	var query url.Values
	switch source.Kind {
	case video.Film:
		query = matchQuery("Movie")
	case video.Episode:
		series.Kind = video.Series
		parent, err := c.match(ctx, series, matchQuery("Series"))
		if err != nil || parent.ID == "" {
			return video.Item{}, err
		}
		query = matchQuery("Episode")
		query.Set("parentId", parent.ID)
		if source.Numbered {
			query.Set("parentIndexNumber", strconv.Itoa(source.Season))
		}
	default:
		return video.Item{}, nil
	}
	return c.match(ctx, source, query)
}

func matchQuery(kind string) url.Values {
	return url.Values{
		"recursive": {"true"}, "includeItemTypes": {kind}, "fields": {"ProviderIds"},
		"enableUserData": {"true"}, "enableImages": {"false"}, "collapseBoxSetItems": {"false"},
		"sortBy": {"SortName"}, "limit": {"200"},
	}
}

func (c catalog) match(ctx context.Context, source video.Item, query url.Values) (video.Item, error) {
	kind := query.Get("includeItemTypes")
	if source.Kind == video.Series {
		query.Set("enableUserData", "false")
	}
	if len(source.ProviderIDs) == 0 {
		if strings.TrimSpace(source.Title) == "" || (source.Kind != video.Series && source.Year <= 0) ||
			(source.Kind == video.Episode && !source.Numbered) {
			return video.Item{}, nil
		}
		if source.Kind != video.Series {
			query.Set("years", strconv.Itoa(source.Year))
		}
	}
	var best video.Item
	var rank int
	var ambiguous bool
	total := -1
	for start := 0; ; {
		query.Set("startIndex", strconv.Itoa(start))
		var page struct {
			Items            []matchCandidate
			TotalRecordCount int
		}
		if err := c.client.get(ctx, "/Items", query, &page); err != nil {
			return video.Item{}, err
		}
		if total == -1 {
			total = page.TotalRecordCount
		}
		if total != page.TotalRecordCount || start+len(page.Items) > total ||
			(len(page.Items) == 0 && start < total) {
			return video.Item{}, errors.New("Jellyfin results changed during the title lookup")
		}
		for _, candidate := range page.Items {
			if candidate.Type != kind || !validSegment(candidate.ID) {
				continue
			}
			score, unsafe := matchScore(source, candidate)
			switch {
			case score > rank:
				best, rank, ambiguous = convert(candidate.Item), score, unsafe
			case score == rank && score != noMatch:
				ambiguous = ambiguous || unsafe || best.ID != candidate.ID
			}
		}
		start += len(page.Items)
		if start == total {
			break
		}
	}
	if ambiguous {
		return video.Item{}, nil
	}
	return best, nil
}

func matchScore(source video.Item, item matchCandidate) (score int, unsafe bool) {
	shared, conflict := false, false
	for key, id := range source.ProviderIDs {
		for provider, other := range item.ProviderIDs {
			if id == "" || other == "" || !strings.EqualFold(key, provider) {
				continue
			}
			if strings.EqualFold(id, other) {
				shared = true
			} else {
				conflict = true
			}
		}
	}
	// A grouped episode can open a different episode in the same file.
	grouped := source.Kind == video.Episode && item.IndexNumberEnd != nil &&
		(item.IndexNumber == nil || *item.IndexNumberEnd > *item.IndexNumber)
	if shared {
		return providerMatch, conflict || grouped
	}
	if conflict || strings.TrimSpace(source.Title) == "" || !sameTitle(source.Title, item.Name) {
		return noMatch, false
	}
	if source.Kind == video.Series {
		return metadataMatch, false
	}
	if source.Year <= 0 || source.Year != item.ProductionYear {
		return noMatch, false
	}
	if source.Kind == video.Episode && (!source.Numbered || item.IndexNumber == nil ||
		item.ParentIndexNumber == nil || source.Episode != *item.IndexNumber ||
		source.Season != *item.ParentIndexNumber || strings.TrimSpace(source.SeriesTitle) == "" ||
		!sameTitle(source.SeriesTitle, item.SeriesName)) {
		return noMatch, false
	}
	return metadataMatch, grouped
}

func sameTitle(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}
