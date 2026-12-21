package games

import (
	"context"
	"io"
)

// Catalog is the iglo-games TV API v1 in docs/retro-gaming.md, 2026-12-21.
type Catalog interface {
	Systems(context.Context) ([]System, error)
	Games(ctx context.Context, systemID, query, cursor string) (Page, error)
	Cover(context.Context, string) (io.ReadCloser, error)
	Prepare(ctx context.Context, gameID, requestID string) (Launch, error)
	Cancel(context.Context, string) error
}

type System struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type Page struct {
	Games      []Game `json:"games"`
	NextCursor string `json:"next_cursor"`
}

type Game struct {
	ID       string `json:"id"`
	SystemID string `json:"system_id"`
	Title    string `json:"title"`
	HasCover bool   `json:"has_cover"`
}

type Launch struct {
	ID  string `json:"id"`
	App string `json:"app"`
}
