package main

import (
	"encoding/pem"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/NickBevers/iglo-home/internal/config"
)

func TestOptionalGameCatalog(t *testing.T) {
	dir := t.TempDir()
	file := func(name, data string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	settings := func(extra string) config.Config {
		t.Helper()
		cfg, err := config.Load(file("config.json", `{"games":{"host":"wolf","moonlight":"moonlight-qt"`+extra+`}}`))
		if err != nil {
			t.Fatal(err)
		}
		cfg.StateDir = dir
		return cfg
	}
	legacy, err := appOptions(nil, settings(""), "", "web", false)
	if err != nil || legacy.Games == nil || legacy.GameCatalog != nil {
		t.Fatalf("legacy games setup failed: %v", err)
	}
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	ca := file("ca.pem", string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})))
	token := file("token", "tv-secret\n")
	cfg := settings(fmt.Sprintf(`,"url":%q,"token_file":%q,"ca_file":%q`, server.URL, token, ca))
	native, err := appOptions(nil, cfg, "", "web", false)
	if err != nil || native.Games == nil || native.GameCatalog == nil {
		t.Fatalf("native games setup failed: %v", err)
	}
	if err := os.Chmod(token, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := appOptions(nil, cfg, "", "web", false); err == nil {
		t.Fatal("accepted a public token file")
	}
}
