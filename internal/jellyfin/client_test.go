package jellyfin

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestQuickConnectAndLibrary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Authorization"), `DeviceId="test-tv"`) {
			t.Error("device ID missing")
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /jf/QuickConnect/Initiate":
			io.WriteString(w, `{"Code":"123456","Secret":"example"}`)
		case "GET /jf/QuickConnect/Connect":
			if r.URL.Query().Get("secret") != "example" {
				t.Error("incorrect Quick Connect query")
			}
			io.WriteString(w, `{"Authenticated":true}`)
		case "POST /jf/Users/AuthenticateWithQuickConnect":
			io.WriteString(w, `{"AccessToken":"session-token","User":{"Id":"user"}}`)
		case "GET /jf/UserViews":
			if !strings.Contains(r.Header.Get("Authorization"), `Token="session-token"`) || r.URL.Query().Get("userId") != "user" {
				t.Error("library request missing user credentials")
			}
			io.WriteString(w, `{"Items":[{"Id":"library","Name":"Anime","CollectionType":"tvshows"}]}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	client, err := New(server.URL+"/jf", "test-tv", "dev")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	pairing, err := client.BeginQuickConnect(ctx)
	if err != nil || pairing.Code != "123456" {
		t.Fatalf("begin code %q: %v", pairing.Code, err)
	}
	if approved, err := client.PollQuickConnect(ctx, pairing.Secret); err != nil || !approved {
		t.Fatalf("poll approval: %v %v", approved, err)
	}
	session, err := client.FinishQuickConnect(ctx, pairing.Secret)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "credentials", "session.json")
	if err := StoreSession(path, session); err != nil {
		t.Fatal(err)
	}
	saved, err := LoadSession(path)
	if err != nil || saved != session {
		t.Fatalf("reload saved session: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatal("session is readable by other users")
	}
	client, err = client.Authenticated(saved)
	if err != nil {
		t.Fatal(err)
	}
	items, err := client.Libraries(ctx)
	if err != nil || len(items) != 1 || items[0].Name != "Anime" {
		t.Fatalf("libraries = %v, %v", items, err)
	}
}

func TestPlaybackAndProgress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jf/Items/movie/PlaybackInfo":
			var request playbackRequest
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || !request.EnableTranscoding {
				t.Errorf("invalid PlaybackInfo request: %v", err)
			}
			direct := request.DeviceProfile.DirectPlayProfiles
			if len(direct) != 1 || direct[0].Container != "mkv,mp4,m4v,mov,mpegts,ts" || direct[0].VideoCodec != "h264,hevc" {
				t.Error("unexpected Pi direct play formats")
			}
			codecs := request.DeviceProfile.CodecProfiles
			want := []condition{
				{Condition: "LessThanEqual", Property: "VideoBitDepth", Value: "8", IsRequired: true},
				{Condition: "LessThanEqual", Property: "Width", Value: "1920", IsRequired: true},
				{Condition: "LessThanEqual", Property: "Height", Value: "1088", IsRequired: true},
			}
			if len(codecs) != 1 || codecs[0].Codec != "h264" || !slices.Equal(codecs[0].Conditions, want) {
				t.Error("unexpected Pi H.264 limits")
			}
			io.WriteString(w, `{"PlaySessionId":"play-1","MediaSources":[{"Id":"source","TranscodingUrl":"/jf/videos/movie/master.m3u8?ApiKey=token&SegmentContainer=ts"}]}`)
		case "/jf/Items/episode/PlaybackInfo":
			var request struct {
				DeviceProfile struct {
					SubtitleProfiles []struct{ Format, Method string }
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Errorf("decode episode PlaybackInfo request: %v", err)
			}
			profiles := request.DeviceProfile.SubtitleProfiles
			if len(profiles) != 1 || profiles[0].Format != "ass" || profiles[0].Method != "Embed" {
				t.Errorf("PlaybackInfo must declare embedded ASS support, got %+v", profiles)
			}
			io.WriteString(w, `{"PlaySessionId":"play-2","MediaSources":[{"Id":"source","SupportsDirectPlay":true,"MediaStreams":[{"Type":"Video","VideoRange":"HDR","VideoRangeType":"HLG","RealFrameRate":50,"AverageFrameRate":25}]}]}`)
		case "/jf/Items/hdr10-plus/PlaybackInfo":
			io.WriteString(w, `{"PlaySessionId":"play-3","MediaSources":[{"Id":"source","SupportsDirectPlay":true,"MediaStreams":[{"Type":"Video","VideoRange":"HDR","VideoRangeType":"HDR10Plus","Codec":"hevc","BitDepth":10,"ColorSpace":"bt2020nc","ColorRange":"tv","PixelFormat":"yuv420p10le","AverageFrameRate":60}]}]}`)
		case "/jf/Sessions/Playing/Progress":
			var report playbackReport
			if err := json.NewDecoder(r.Body).Decode(&report); err != nil ||
				report.PositionTicks != 23_000_000 || report.PlaySessionID != "play-1" || !report.IsPaused || report.PlayMethod != "Transcode" {
				t.Errorf("unexpected playback report: %+v, %v", report, err)
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	base := server.URL + "/jf"
	client, err := New(base, "tv", "test")
	if err != nil {
		t.Fatal(err)
	}
	client, err = client.Authenticated(Session{Server: base, DeviceID: "tv", UserID: "user", Token: "token"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := client.PreparePlayback(t.Context(), "movie")
	if err != nil {
		t.Fatal(err)
	}
	if p.URL != base+"/videos/movie/master.m3u8?SegmentContainer=ts" || !strings.Contains(p.Headers.Get("Authorization"), `Token="token"`) {
		t.Fatal("playback URL or authorization is wrong")
	}
	episode, err := client.PreparePlayback(t.Context(), "episode")
	if err != nil || !episode.HDR || episode.Method != "DirectPlay" || episode.FrameRate != 25 || episode.HDR10Scanout || p.HDR {
		t.Fatalf("HDR direct play = %v, method = %s, transcode HDR = %v, rate = %v, error = %v", episode.HDR, episode.Method, p.HDR, episode.FrameRate, err)
	}
	hdr10Plus, err := client.PreparePlayback(t.Context(), "hdr10-plus")
	if err != nil || !hdr10Plus.HDR || !hdr10Plus.HDR10Scanout || hdr10Plus.FrameRate != 60 {
		t.Fatalf("HDR10+ direct scanout = %v, rate = %v, error = %v", hdr10Plus.HDR10Scanout, hdr10Plus.FrameRate, err)
	}
	if got := client.transcodeURL("movie", "https://another.example/videos/movie/master.m3u8"); got != "" {
		t.Fatal("accepted off-server playback URL")
	}
	if err := client.Progress(t.Context(), p, PlaybackState{Position: 2300 * time.Millisecond, Paused: true}); err != nil {
		t.Fatal(err)
	}
}
