package iglovideo

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/video"
)

// TestFixtureServer runs against a live Iglo Video fixture from Iglo-OS
// (go run ./dev/videofixture). scripts/iglo-video-fixture.sh sets the
// environment and approves the pairing code with curl. Without the
// environment the test skips.
func TestFixtureServer(t *testing.T) {
	dir := os.Getenv("IGLO_VIDEO_FIXTURE_DIR")
	address := os.Getenv("IGLO_VIDEO_FIXTURE_ADDRESS")
	handoff := os.Getenv("IGLO_VIDEO_FIXTURE_HANDOFF")
	if dir == "" || address == "" || handoff == "" {
		t.Skip("set IGLO_VIDEO_FIXTURE_DIR, IGLO_VIDEO_FIXTURE_ADDRESS and IGLO_VIDEO_FIXTURE_HANDOFF, or run scripts/iglo-video-fixture.sh")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	root := filepath.Join(dir, "ca.pem")
	data, err := os.ReadFile(root)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(data)
	sum := sha256.Sum256(block.Bytes)
	state := t.TempDir()
	client, err := New(Options{
		Address: address, RootFile: root, RootSHA256: hex.EncodeToString(sum[:]),
		SessionPath: filepath.Join(state, "session.json"), DeviceLabel: "Iglo Home fixture test",
	})
	if err != nil {
		t.Fatal(err)
	}
	provider := &Provider{Client: client}
	if _, err := provider.Catalog(ctx); err != video.ErrSignedOut {
		t.Fatalf("catalog before pairing = %v", err)
	}

	signIn, err := provider.BeginSignIn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	pairing := signIn.Secret.(Pairing)
	t.Logf("pairing code %s, poll after %s", signIn.Code, signIn.PollAfter)
	if done, err := provider.FinishSignIn(ctx, signIn); done || err != nil {
		t.Fatalf("finish before approval = %v, %v", done, err)
	}
	// The script approves this challenge through the control API.
	if err := os.WriteFile(handoff+".tmp", []byte(pairing.ID+" "+pairing.Code+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(handoff+".tmp", handoff); err != nil {
		t.Fatal(err)
	}
	for {
		done, err := provider.FinishSignIn(ctx, signIn)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("pairing was not approved in time")
		case <-time.After(signIn.PollAfter):
		}
	}
	info, err := os.Stat(filepath.Join(state, "session.json"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("saved session = %v, %v", info, err)
	}

	catalog, err := provider.Catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	libraries, err := catalog.Libraries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var movies string
	for _, library := range libraries {
		t.Logf("library %s %s", library.ID, library.Name)
		if library.Name == "Movies" {
			movies = library.ID
		}
	}
	if movies == "" {
		t.Fatal("no Movies library")
	}
	// Browse one row at a time to follow the cursor to the end.
	var titles []string
	cursor := ""
	for range 20 {
		page, err := catalog.Browse(ctx, movies, cursor, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range page.Items {
			titles = append(titles, item.Title)
		}
		if page.Next == "" {
			break
		}
		cursor = page.Next
	}
	t.Logf("Movies: %s", strings.Join(titles, ", "))
	if len(titles) < 2 {
		t.Fatalf("browse found %d films", len(titles))
	}
	// The second read of the same page comes from a 304.
	if _, err := catalog.Browse(ctx, movies, "", 1); err != nil {
		t.Fatal(err)
	}

	found, err := catalog.Search(ctx, "Long Beacon", "", 10)
	if err != nil || len(found.Items) == 0 {
		t.Fatalf("search = %+v, %v", found, err)
	}
	film := found.Items[0]
	detail, err := catalog.Item(ctx, film.ID)
	if err != nil || detail.Kind != video.Film {
		t.Fatalf("item = %+v, %v", detail, err)
	}
	if detail.Art != "" {
		art, err := catalog.Artwork(ctx, detail, video.Primary, 300, 450)
		if err != nil {
			t.Fatal(err)
		}
		image, _ := io.ReadAll(art)
		art.Close()
		t.Logf("artwork %d bytes", len(image))
	}

	playback, err := catalog.Prepare(ctx, film.ID, video.Languages{Audio: "fr", Subtitles: "en"})
	if err != nil {
		t.Fatal(err)
	}
	request := playback.Request(0)
	t.Logf("stream %s, HDR %v, tracks %+v", request.Source, request.HDR, request.Tracks)
	if !strings.HasPrefix(request.Source, "https://"+address+"/api/v1/streams/") || request.TLSCAFile != client.RootFile() || !request.NoRedirects {
		// Never print the request: it holds the device header.
		t.Fatalf("request source %s, root %s", request.Source, request.TLSCAFile)
	}
	if err := playback.Check(ctx); err != nil {
		t.Fatalf("HEAD on an open stream = %v", err)
	}

	// Read a byte range the way mpv does: the IP in the URL, the pinned
	// root, and the device header.
	streamRequest, _ := http.NewRequestWithContext(ctx, http.MethodGet, request.Source, nil)
	streamRequest.Header = request.Headers.Clone()
	streamRequest.Header.Set("Range", "bytes=0-3")
	// Trust exactly the file mpv gets.
	pinned := client.http.Transport.(*http.Transport).TLSClientConfig.Clone()
	trusted, _ := os.ReadFile(request.TLSCAFile)
	pinned.RootCAs = x509.NewCertPool()
	if !pinned.RootCAs.AppendCertsFromPEM(trusted) {
		t.Fatal("the trust file for mpv holds no certificate")
	}
	pinned.ServerName, pinned.NextProtos = "", nil
	ipClient := &http.Client{Transport: &http.Transport{Proxy: nil, TLSClientConfig: pinned}}
	response, err := ipClient.Do(streamRequest)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusPartialContent || len(body) != 4 {
		t.Fatalf("range read = %d with %d bytes", response.StatusCode, len(body))
	}
	t.Logf("range read %s, %q", response.Header.Get("Content-Range"), body)

	for _, report := range []video.Report{
		{Kind: video.Start},
		{Kind: video.Progress, Position: 65 * time.Second},
		{Kind: video.Pause, Position: 66 * time.Second, Paused: true},
		{Kind: video.Resume, Position: 66 * time.Second},
		{Kind: video.Stop, Position: 70 * time.Second, Outcome: video.Stopped},
	} {
		if err := playback.Report(ctx, report); err != nil {
			t.Fatalf("%s: %v", report.Kind, err)
		}
	}
	resumed, err := catalog.Item(ctx, film.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("resume after stop %s", resumed.Resume)
	if resumed.Resume < 65*time.Second {
		t.Fatalf("resume = %s", resumed.Resume)
	}
	continuing, err := catalog.ContinueWatching(ctx, "", 10)
	if err != nil || len(continuing.Items) == 0 {
		t.Fatalf("continue watching = %+v, %v", continuing, err)
	}
}
