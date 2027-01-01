package main

import (
	"encoding/pem"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/NickBevers/iglo-home/internal/config"
	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/games"
)

func TestGameStreamHosts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "moonlight-qt")
	const fake = `#!/bin/sh
case "$1" in
    pair) [ "$4" = -- ] && [ "$5" = wolf:47989 ] ;;
    list) [ "$2" = -- ] && [ "$3" = wolf:47989 ] ;;
    stream)
        [ "$#" = 9 ] && [ "$7" = -- ] || exit 1
        case "$9" in
            Steam) [ "$8" = wolf:47989 ] ;;
            "Game session") [ "$8" = "$CATALOG_HOST" ] ;;
            *) exit 1 ;;
        esac ;;
    *) exit 1 ;;
esac
`
	if err := os.WriteFile(path, []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	for _, direct := range []string{"", "wolf:48989"} {
		settings := fmt.Sprintf(`{"games":{"host":"wolf:47989","direct_host":%q,"moonlight":%q}}`, direct, path)
		name := filepath.Join(dir, "config.json")
		if err := os.WriteFile(name, []byte(settings), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := config.Load(name)
		if err != nil {
			t.Fatal(err)
		}
		cfg.StateDir = dir
		options, err := appOptions(imagedisplay.New(), cfg, "", "web", false)
		if err != nil {
			t.Fatal(err)
		}
		if direct == "" {
			direct = "wolf:47989"
		}
		t.Setenv("CATALOG_HOST", direct)
		if err := options.Games.Pair(t.Context(), games.WolfHost, games.PairSteps{}); err != nil {
			t.Fatal(err)
		}
		if _, err := options.Games.Paired(t.Context(), games.WolfHost); err != nil {
			t.Fatal(err)
		}
		if err := options.Games.Play(t.Context(), games.App{Name: "Steam"}, display.Picture{}); err != nil {
			t.Fatal(err)
		}
		if err := options.Games.PlayGame(t.Context(), games.App{Name: "Game session"}, display.Picture{}); err != nil {
			t.Fatal(err)
		}
	}
}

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
	cfg.Games.Host = ""
	cfg.Games.DirectHost = "wolf:48989"
	cfg.Games.Moonlight = file("moonlight-qt", "#!/bin/sh\n[ \"$1\" = stream ] && [ \"$8\" = wolf:48989 ]\n")
	if err := os.Chmod(cfg.Games.Moonlight, 0700); err != nil {
		t.Fatal(err)
	}
	direct, err := appOptions(imagedisplay.New(), cfg, "", "web", false)
	if err != nil || direct.Games == nil || direct.Games.HasWolfApps() || direct.GameCatalog == nil {
		t.Fatalf("direct games setup failed: %v", err)
	}
	if err := direct.Games.PlayGame(t.Context(), games.App{Name: "Game session"}, display.Picture{}); err != nil {
		t.Fatal(err)
	}
	// A token file that others can read is never used, and one that is not there
	// leaves the rest of the TV alone.
	for name, spoil := range map[string]func() error{
		"public":  func() error { return os.Chmod(token, 0644) },
		"empty":   func() error { return errors.Join(os.WriteFile(token, nil, 0600), os.Chmod(token, 0600)) },
		"missing": func() error { return os.Remove(token) },
		"unset":   func() error { cfg.Games.TokenFile = ""; return nil },
	} {
		if err := errors.Join(os.WriteFile(token, []byte("tv-secret\n"), 0600), os.Chmod(token, 0600), spoil()); err != nil {
			t.Fatal(err)
		}
		locked, err := appOptions(imagedisplay.New(), cfg, "", "web", false)
		if err != nil || locked.GameCatalog != (games.Locked{}) {
			t.Fatalf("%s token: %v, %T", name, err, locked.GameCatalog)
		}
		if _, err := locked.GameCatalog.Systems(t.Context()); !errors.Is(err, games.ErrTVToken) || !errors.Is(err, games.ErrNoToken) {
			t.Errorf("%s token: %v", name, err)
		}
		cfg.Games.TokenFile = token
	}
	cfg.Games.URL = "http://games.example"
	if _, err := appOptions(imagedisplay.New(), cfg, "", "web", false); err == nil {
		t.Error("a wrong address hides behind the missing token")
	}
}
