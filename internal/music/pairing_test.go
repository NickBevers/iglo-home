package music

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-music/api"
)

func TestPairingRejectsCredentialsInPlayerResponse(t *testing.T) {
	const token = "0123456789ABCDEF"
	const origin = "https://192.0.2.5:8793"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fingerprint := strings.TrimSpace(strings.Repeat("1234 ", 16))
		_ = json.NewEncoder(w).Encode(api.PairCode{
			Code: token, ExpiresAt: time.Now().Add(time.Minute), Origins: []string{origin}, Fingerprint: fingerprint,
			URI: "iglomusic://pair?v=1&origin=https%3A%2F%2F192.0.2.5%3A8793&code=" + token + "&fp=" + strings.Repeat("1234", 16),
		})
	}))
	defer server.Close()
	client, err := New(server.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.PairCode(t.Context())
	if err == nil || result.URI != "" || strings.Contains(err.Error(), token) {
		t.Fatal("pairing accepted or exposed a response containing the token")
	}
}
