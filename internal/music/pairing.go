package music

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/NickBevers/iglo-music/api"
)

const maxPairResponse = 16 << 10

// PairStatus reads an opaque status ID. It never uses the redeemable code.
// Checked against iglo-music 42a7e3a55057 on 2026-12-13.
func (c *Client) PairStatus(ctx context.Context, id string) (api.PairState, error) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(id)
	if err != nil || len(raw) != 16 || (c.token != "" && strings.Contains(id, c.token)) {
		return "", errors.New("invalid pairing status ID")
	}
	state, err := getJSON[api.PairStatus](ctx, c, "/api/pair/status/"+id, nil)
	if err == StatusError(http.StatusNotFound) {
		return api.PairExpired, nil
	}
	return state.State, err
}

// PairCode requests one code. The player invalidates its previous code.
// Checked against iglo-music d23839686486 on 2026-12-13.
func (c *Client) PairCode(ctx context.Context) (api.PairCode, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var code api.PairCode
	res, err := c.sendRequest(ctx, http.MethodPost, "/api/pair/code", nil, nil)
	if err != nil {
		return code, err
	}
	defer res.Body.Close()
	body := json.NewDecoder(io.LimitReader(res.Body, maxPairResponse))
	switch res.StatusCode {
	case http.StatusOK:
		if body.Decode(&code) != nil || !validPairCode(code) || (c.token != "" && pairContainsToken(code, c.token)) {
			return api.PairCode{}, errors.New("music player sent an invalid pairing code")
		}
		return code, nil
	case http.StatusConflict:
		var problem struct{ Error string }
		// Show only the documented messages. Other bodies can contain secrets.
		if body.Decode(&problem) == nil {
			switch problem.Error {
			case "HTTPS is off", "no address is available for pairing. Set -pair-host":
				return code, errors.New(problem.Error + ". Check LISTEN_TLS on the music player.")
			}
		}
		return code, errors.New("Pairing is unavailable. Check LISTEN_TLS on the music player.")
	case http.StatusNotFound:
		return code, errors.New("Update the music player to enable phone pairing.")
	default:
		return code, StatusError(res.StatusCode)
	}
}

func validPairCode(code api.PairCode) bool {
	const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	if len(code.Code) != 16 || strings.Trim(code.Code, alphabet) != "" || code.ExpiresAt.IsZero() || len(code.Origins) == 0 {
		return false
	}
	groups := strings.Split(code.Fingerprint, " ")
	if len(groups) != 16 {
		return false
	}
	for _, group := range groups {
		if len(group) != 4 {
			return false
		}
		if _, err := hex.DecodeString(group); err != nil {
			return false
		}
	}
	origin, err := url.Parse(code.Origins[0])
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.Port() == "" ||
		origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" {
		return false
	}
	uri, err := url.Parse(code.URI)
	if err != nil || uri.Scheme != "iglomusic" || uri.Host != "pair" || uri.Path != "" || uri.User != nil || uri.Fragment != "" {
		return false
	}
	query, err := url.ParseQuery(uri.RawQuery)
	if err != nil || len(query) != 4 {
		return false
	}
	for key, value := range map[string]string{
		"v": "1", "origin": code.Origins[0], "fp": strings.Join(groups, ""), "code": code.Code,
	} {
		if len(query[key]) != 1 || query.Get(key) != value {
			return false
		}
	}
	return true
}

func pairContainsToken(code api.PairCode, token string) bool {
	return strings.Contains(code.URI, token) || strings.Contains(code.Code, token) ||
		strings.Contains(code.Origins[0], token) || strings.Contains(strings.ReplaceAll(code.Fingerprint, " ", ""), token)
}
