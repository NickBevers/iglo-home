package jellyfin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

type Session struct {
	Server   string
	DeviceID string
	UserID   string
	Token    string
}

type QuickConnect struct {
	Code          string
	Secret        string
	Authenticated bool
}

func (c *Client) BeginQuickConnect(ctx context.Context) (QuickConnect, error) {
	var result QuickConnect
	err := c.json(ctx, http.MethodPost, "/QuickConnect/Initiate", nil, nil, &result)
	if err == nil && (result.Code == "" || result.Secret == "") {
		err = errors.New("Jellyfin did not provide a Quick Connect code")
	}
	return result, err
}

func (c *Client) PollQuickConnect(ctx context.Context, secret string) (bool, error) {
	var result QuickConnect
	err := c.json(ctx, http.MethodGet, "/QuickConnect/Connect", url.Values{"secret": {secret}}, nil, &result)
	return result.Authenticated, err
}

func (c *Client) FinishQuickConnect(ctx context.Context, secret string) (Session, error) {
	var result struct {
		AccessToken string
		User        struct{ ID string }
	}
	if err := c.json(ctx, http.MethodPost, "/Users/AuthenticateWithQuickConnect", nil, struct{ Secret string }{secret}, &result); err != nil {
		return Session{}, err
	}
	if !validSegment(result.AccessToken) || !validSegment(result.User.ID) {
		return Session{}, errors.New("Jellyfin did not provide a usable sign in")
	}
	return Session{Server: c.base.String(), DeviceID: c.device, UserID: result.User.ID, Token: result.AccessToken}, nil
}

func LoadSession(path string) (Session, error) {
	file, err := os.Open(path)
	if err != nil {
		return Session{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Session{}, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		return Session{}, errors.New("Jellyfin session file must have mode 0600")
	}
	var saved Session
	if err := json.NewDecoder(io.LimitReader(file, 8192)).Decode(&saved); err != nil {
		return Session{}, errors.New("could not read saved Jellyfin session")
	}
	return saved, nil
}

// StoreSession replaces the saved session atomically when its content changes.
func StoreSession(path string, session Session) error {
	current, err := LoadSession(path)
	if err == nil && current == session {
		return nil
	}
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(directory, ".jellyfin-session-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := json.NewEncoder(file).Encode(session); err != nil {
		file.Close()
		return err
	}
	err = file.Sync()
	err = errors.Join(err, file.Close())
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
