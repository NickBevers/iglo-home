package games

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"unicode/utf8"
)

var (
	routeID     = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
	eventDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Bounds keep a bad reply from filling the screen or the memory.
const (
	maxItems = 256
	maxName  = 40 // the catalog's own limit for a checkpoint name
	// The event contract's limits, 2026-12-30. A preview must fit the TV.
	maxChanges = 4
	maxChange  = 100
	maxCollect = 120
	maxTitle   = 60
	maxDetail  = 80
)

// validText holds shown text to the rules of a game title, with a length.
func validText(text string, limit int) bool {
	return validName(text) && utf8.RuneCountInString(text) <= limit
}

func gamePath(gameID, rest string) (string, error) {
	if !validID(gameID) {
		return "", errCatalogResponse
	}
	return "/games/" + url.PathEscape(gameID) + rest, nil
}

// get reads a route below one game.
func (c *catalogClient) get(ctx context.Context, gameID, rest string, dst any) error {
	path, err := gamePath(gameID, rest)
	if err != nil {
		return err
	}
	return c.json(ctx, http.MethodGet, path, nil, dst)
}

// change posts below one game, where only 200 means done.
func (c *catalogClient) change(ctx context.Context, gameID, rest string, body io.Reader, dst any) error {
	path, err := gamePath(gameID, rest)
	if err != nil {
		return err
	}
	res, err := c.request(ctx, http.MethodPost, path, body)
	if err != nil {
		return err
	}
	if err := only(res, http.StatusOK); err != nil {
		return err
	}
	return decode(ctx, res, dst)
}

func (c *catalogClient) Checkpoints(ctx context.Context, gameID string, save Save) ([]Checkpoint, error) {
	route := "/checkpoints"
	switch save {
	case MainSave:
	case EventSave:
		route += "?save=event"
	default:
		return nil, errCatalogResponse
	}
	var reply struct {
		Checkpoints []Checkpoint `json:"checkpoints"`
	}
	if err := c.get(ctx, gameID, route, &reply); err != nil {
		return nil, err
	}
	if reply.Checkpoints == nil || len(reply.Checkpoints) > maxItems {
		return nil, errCatalogResponse
	}
	for _, point := range reply.Checkpoints {
		if !routeID.MatchString(point.ID) || point.Kind != "auto" && point.Kind != "manual" ||
			point.Name != "" && !validText(point.Name, maxName) || point.Created.IsZero() {
			return nil, errCatalogResponse
		}
	}
	return reply.Checkpoints, nil
}

func (c *catalogClient) Events(ctx context.Context, gameID string) (EventList, error) {
	var reply EventList
	if err := c.get(ctx, gameID, "/events", &reply); err != nil {
		return EventList{}, err
	}
	if reply.Events == nil || len(reply.Events) > maxItems {
		return EventList{}, errCatalogResponse
	}
	for _, event := range reply.Events {
		if !routeID.MatchString(event.ID) || !validText(event.Title, maxTitle) ||
			event.Detail != "" && !validText(event.Detail, maxDetail) {
			return EventList{}, errCatalogResponse
		}
	}
	return reply, nil
}

func (c *catalogClient) PreviewEvent(ctx context.Context, gameID, eventID string) (EventPreview, error) {
	if !routeID.MatchString(eventID) {
		return EventPreview{}, errCatalogResponse
	}
	var preview EventPreview
	if err := c.change(ctx, gameID, "/events/"+eventID+"/preview", nil, &preview); err != nil {
		return EventPreview{}, err
	}
	if !eventDigest.MatchString(preview.Digest) || !validText(preview.Title, maxTitle) || !validText(preview.Collect, maxCollect) ||
		len(preview.Changes) == 0 || len(preview.Changes) > maxChanges {
		return EventPreview{}, errCatalogResponse
	}
	for _, change := range preview.Changes {
		if !validText(change, maxChange) {
			return EventPreview{}, errCatalogResponse
		}
	}
	return preview, nil
}

func (c *catalogClient) ApplyEvent(ctx context.Context, gameID, eventID, digest string) (string, error) {
	if !routeID.MatchString(eventID) || !eventDigest.MatchString(digest) {
		return "", errCatalogResponse
	}
	body, err := json.Marshal(map[string]string{"digest": digest})
	if err != nil {
		return "", err
	}
	var reply struct {
		Collect  string `json:"collect"`
		BackupID string `json:"backup_id"`
	}
	if err := c.change(ctx, gameID, "/events/"+eventID+"/apply", bytes.NewReader(body), &reply); err != nil {
		return "", err
	}
	if !validText(reply.Collect, maxCollect) || !routeID.MatchString(reply.BackupID) {
		return "", errCatalogResponse
	}
	return reply.Collect, nil
}

func (c *catalogClient) SaveBackups(ctx context.Context, gameID string) ([]SaveBackup, error) {
	var reply struct {
		Backups []SaveBackup `json:"backups"`
	}
	if err := c.get(ctx, gameID, "/save-backups", &reply); err != nil {
		return nil, err
	}
	if reply.Backups == nil || len(reply.Backups) > maxItems {
		return nil, errCatalogResponse
	}
	for _, backup := range reply.Backups {
		if !routeID.MatchString(backup.ID) || backup.Reason != "event" && backup.Reason != "restore" || backup.Created.IsZero() {
			return nil, errCatalogResponse
		}
	}
	return reply.Backups, nil
}

func (c *catalogClient) RestoreBackup(ctx context.Context, gameID, backupID string) error {
	path, err := gamePath(gameID, "/save-backups/"+backupID+"/restore")
	if err != nil || !routeID.MatchString(backupID) {
		return errCatalogResponse
	}
	res, err := c.request(ctx, http.MethodPost, path, nil)
	if err != nil {
		return err
	}
	if err := only(res, http.StatusNoContent); err != nil {
		return err
	}
	return res.Body.Close()
}
