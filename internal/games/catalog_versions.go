package games

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"
)

// VersionCatalog joins the files of one game and sorts the games by category.
// Checked iglo-games PLAN.md, section "Categories and versions", and
// internal/tv/versions.go and library.go on 2026-12-31. An older service answers
// all of it with ErrNoRoute.
type VersionCatalog interface {
	Categories(ctx context.Context, systemID string) ([]Category, error)
	// Grouped lists one entry for each game. Without a category it leaves out the
	// extras, unless there is a query.
	Grouped(ctx context.Context, systemID, category, query, cursor string) (Page, error)
	// Versions takes the ID of any file of a game.
	Versions(ctx context.Context, gameID string) (Versions, error)
	Random(ctx context.Context, systemID, category string) (Game, error)
	// ChooseVersion makes one file the version that this TV starts.
	ChooseVersion(ctx context.Context, gameID string) error
	ForgetVersion(ctx context.Context, gameID string) error
}

type Category struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// Versions are the files of one game. The default comes first.
type Versions struct {
	List []Version
	// Start is the file to offer first. It is the choice of this TV, or else the
	// version with the newest save, or else the default.
	Start string
	// Known is false when the saves could not be read. Then no version has a time,
	// which does not mean that there is no save.
	Known bool
}

// Version is one file. Its label is in Game.Version.
type Version struct {
	Game
	Default    bool      `json:"default"`
	Chosen     bool      `json:"chosen"`
	Save       time.Time `json:"save_at"`
	EventSave  time.Time `json:"event_save_at"`
	Checkpoint time.Time `json:"checkpoint_at"`
}

const (
	maxCategories = 32
	maxVersions   = 100
	maxLabel      = 512 // bytes, the limit of the service
)

// A list that changed on the service has to start again.
var ErrCursor = errors.New("The list of games has changed")

func validLabel(text string) bool { return validName(text) && len(text) <= maxLabel }

func (c *catalogClient) Categories(ctx context.Context, systemID string) ([]Category, error) {
	if !validID(systemID) {
		return nil, errCatalogResponse
	}
	var reply struct {
		Categories []Category `json:"categories"`
	}
	if err := c.json(ctx, http.MethodGet, "/systems/"+url.PathEscape(systemID)+"/categories", nil, &reply); err != nil {
		return nil, err
	}
	if len(reply.Categories) == 0 || len(reply.Categories) > maxCategories {
		return nil, errCatalogResponse
	}
	seen := make(map[string]bool)
	for _, category := range reply.Categories {
		if !validName(category.ID) || !validLabel(category.Label) || category.Count < 0 || seen[category.ID] {
			return nil, errCatalogResponse
		}
		seen[category.ID] = true
	}
	return reply.Categories, nil
}

func (c *catalogClient) Grouped(ctx context.Context, systemID, category, query, cursor string) (Page, error) {
	params := url.Values{"grouped": {"1"}}
	for key, value := range map[string]string{"system": systemID, "category": category, "q": query, "cursor": cursor} {
		if value != "" {
			params.Set(key, value)
		}
	}
	page, err := c.gamePage(ctx, "/games?"+params.Encode(), cursor)
	if err != nil {
		return Page{}, err
	}
	// An older service ignores the question and lists its files.
	if !page.Grouped {
		return Page{}, ErrNoRoute
	}
	for _, game := range page.Games {
		if game.Save != MainSave || !validGroup(game) {
			return Page{}, errCatalogResponse
		}
	}
	return page, nil
}

func validGroup(game Game) bool { return game.Versions > 0 && validLabel(game.Version) }

func (c *catalogClient) Versions(ctx context.Context, gameID string) (Versions, error) {
	var reply struct {
		Versions []Version `json:"versions"`
		Saves    string    `json:"saves"`
		Start    string    `json:"start"`
	}
	if err := c.get(ctx, gameID, "/versions", &reply); err != nil {
		return Versions{}, err
	}
	if len(reply.Versions) == 0 || len(reply.Versions) > maxVersions || reply.Saves != "known" && reply.Saves != "unknown" {
		return Versions{}, errCatalogResponse
	}
	seen := make(map[string]bool)
	for i := range reply.Versions {
		version := &reply.Versions[i]
		if !validID(version.ID) || seen[version.ID] || !validName(version.SystemID) || version.SystemID != reply.Versions[0].SystemID ||
			!validName(version.Title) || !validLabel(version.Version) || version.Game.Save != MainSave {
			return Versions{}, errCatalogResponse
		}
		seen[version.ID] = true
		if version.FullTitle != "" && !validFullTitle(version.FullTitle) {
			version.FullTitle = ""
		}
	}
	// Any other file could start a game without its save.
	if !seen[reply.Start] {
		return Versions{}, errCatalogResponse
	}
	return Versions{List: reply.Versions, Start: reply.Start, Known: reply.Saves == "known"}, nil
}

func (c *catalogClient) Random(ctx context.Context, systemID, category string) (Game, error) {
	params := url.Values{}
	if systemID != "" {
		params.Set("system", systemID)
	}
	if category != "" {
		params.Set("category", category)
	}
	path := "/random"
	if len(params) > 0 {
		path += "?" + params.Encode()
	}
	var reply struct {
		Game Game `json:"game"`
	}
	if err := c.json(ctx, http.MethodGet, path, nil, &reply); err != nil {
		return Game{}, err
	}
	game := reply.Game
	if !validID(game.ID) || !validName(game.SystemID) || !validName(game.Title) || game.Save != MainSave || !validGroup(game) {
		return Game{}, errCatalogResponse
	}
	if game.FullTitle != "" && !validFullTitle(game.FullTitle) {
		game.FullTitle = ""
	}
	return game, nil
}

func (c *catalogClient) ChooseVersion(ctx context.Context, gameID string) error {
	return c.setVersion(ctx, http.MethodPut, gameID)
}

func (c *catalogClient) ForgetVersion(ctx context.Context, gameID string) error {
	return c.setVersion(ctx, http.MethodDelete, gameID)
}

func (c *catalogClient) setVersion(ctx context.Context, method, gameID string) error {
	path, err := gamePath(gameID, "/version")
	if err != nil {
		return err
	}
	res, err := c.request(ctx, method, path, nil)
	if err != nil {
		return err
	}
	if err := only(res, http.StatusNoContent); err != nil {
		return err
	}
	return res.Body.Close()
}
