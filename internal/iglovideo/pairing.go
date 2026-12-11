package iglovideo

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

// Session is the saved device credential. Server binds it to one service
// address, name and root.
type Session struct {
	Server   string
	DeviceID string
	ViewerID string
	Token    string
}

// Pairing is a challenge the manager approves.
type Pairing struct {
	ID        string
	Code      string
	Secret    string
	Expires   time.Time
	PollAfter time.Duration
}

type proof struct {
	PairingID     string `json:"pairing_id"`
	PairingSecret string `json:"pairing_secret"`
}

// StartPairing posts /pairing/start. The TV shows only the code.
func (c *Client) StartPairing(ctx context.Context) (Pairing, error) {
	var result struct {
		PairingID     string    `json:"pairing_id"`
		Code          string    `json:"code"`
		PairingSecret string    `json:"pairing_secret"`
		ExpiresAt     time.Time `json:"expires_at"`
		PollAfter     int       `json:"poll_after_seconds"`
	}
	err := c.post(ctx, "/pairing/start", struct {
		DeviceLabel string `json:"device_label"`
	}{c.opts.DeviceLabel}, &result)
	if err != nil {
		return Pairing{}, err
	}
	if result.PairingID == "" || result.PairingSecret == "" || len(result.Code) != 6 {
		return Pairing{}, errors.New("Iglo Video did not provide a pairing code")
	}
	return Pairing{
		ID: result.PairingID, Code: result.Code, Secret: result.PairingSecret, Expires: result.ExpiresAt,
		PollAfter: time.Duration(max(1, result.PollAfter)) * time.Second,
	}, nil
}

// PollPairing reports whether the manager approved the code.
func (c *Client) PollPairing(ctx context.Context, pairing Pairing) (bool, error) {
	var result struct {
		Status string `json:"status"`
	}
	if err := c.post(ctx, "/pairing/poll", proof{pairing.ID, pairing.Secret}, &result); err != nil {
		return false, err
	}
	return result.Status == "approved" || result.Status == "exchanged", nil
}

// ExchangePairing gets the device credential, saves it and uses it.
func (c *Client) ExchangePairing(ctx context.Context, pairing Pairing) (Session, error) {
	var result struct {
		DeviceID  string `json:"device_id"`
		ViewerID  string `json:"viewer_id"`
		Token     string `json:"token"`
		TokenType string `json:"token_type"`
	}
	if err := c.post(ctx, "/pairing/exchange", proof{pairing.ID, pairing.Secret}, &result); err != nil {
		return Session{}, err
	}
	if result.Token == "" || !validToken(result.Token) || (result.TokenType != "" && result.TokenType != "Bearer") {
		return Session{}, errors.New("Iglo Video did not provide a usable device credential")
	}
	session := Session{Server: c.Server(), DeviceID: result.DeviceID, ViewerID: result.ViewerID, Token: result.Token}
	if err := StoreSession(c.opts.SessionPath, session); err != nil {
		return Session{}, err
	}
	c.mu.Lock()
	c.token = session.Token
	c.clearCache()
	c.mu.Unlock()
	return session, nil
}

// Resume loads the saved credential. It reports false when there is none
// for this service.
func (c *Client) Resume() (bool, error) {
	if c.currentToken() != "" {
		return true, nil
	}
	saved, err := LoadSession(c.opts.SessionPath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if saved.Server != c.Server() || !validToken(saved.Token) {
		return false, nil
	}
	c.mu.Lock()
	c.token = saved.Token
	c.clearCache()
	c.mu.Unlock()
	return true, nil
}

// validToken keeps header injection out of the bearer header.
func validToken(token string) bool {
	if len(token) > 4096 {
		return false
	}
	for i := range len(token) {
		if token[i] <= ' ' || token[i] >= 127 {
			return false
		}
	}
	return true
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
		return Session{}, errors.New("Iglo Video session file must have mode 0600")
	}
	var saved Session
	if err := json.NewDecoder(io.LimitReader(file, 8192)).Decode(&saved); err != nil {
		return Session{}, errors.New("could not read saved Iglo Video session")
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
	file, err := os.CreateTemp(directory, ".iglo-video-session-*")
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
