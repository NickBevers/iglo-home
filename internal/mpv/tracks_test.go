package mpv

import (
	"context"
	"encoding/json"
	"net"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestTLSRootAndEndOnlyWhenSet(t *testing.T) {
	player := Player{}
	plain := player.arguments("ipc", Request{Source: "https://jellyfin.example/v"})
	for _, arg := range plain {
		if len(arg) > 14 && arg[:14] == "--tls-ca-file=" {
			t.Fatalf("a request without a root set %s", arg)
		}
	}
	if !slices.Contains(plain, "--tls-verify=yes") {
		t.Fatal("TLS verification is off")
	}
	pinned := player.arguments("ipc", Request{Source: "https://192.0.2.1:8791/v", TLSCAFile: "/var/lib/iglo-home/root.pem"})
	if !slices.Contains(pinned, "--tls-ca-file=/var/lib/iglo-home/root.pem") || !slices.Contains(pinned, "--tls-verify=yes") {
		t.Fatalf("pinned arguments %v", pinned)
	}
	options := Request{Start: 25 * time.Minute, End: 48 * time.Minute}.options()
	if options["start"] != "1500" || options["end"] != "2880" {
		t.Fatalf("options %v", options)
	}
}

// fakeTracks answers track commands like mpv 0.40.0: sub-add returns no
// ID, track-list does. subAdd decides what happens to a sub-add.
func fakeTracks(t *testing.T, subtitle, subAdd string) (*session, func() [][]any) {
	t.Helper()
	ours, theirs := net.Pipe()
	session := newSession(ours, nil)
	var mu sync.Mutex
	var commands [][]any
	added := false
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer theirs.Close()
		decoder, encoder := json.NewDecoder(theirs), json.NewEncoder(theirs)
		for {
			var request command
			if decoder.Decode(&request) != nil {
				return
			}
			mu.Lock()
			commands = append(commands, request.Arguments)
			mu.Unlock()
			reply := message{RequestID: request.RequestID, Error: "success"}
			switch request.Arguments[0] {
			case "quit":
				return
			case "sub-add":
				if subAdd == "slow" {
					continue
				}
				if subAdd == "reject" {
					reply.Error = "error"
				} else {
					added = true
				}
			case "get_property":
				list := `[{"id":1,"type":"video"},{"id":1,"type":"audio"},{"id":2,"type":"audio"},{"id":1,"type":"sub"}`
				if added {
					list += `,{"id":2,"type":"sub","external":true,"external-filename":"` + subtitle + `"}`
				}
				reply.Data = json.RawMessage(list + "]")
			}
			_ = encoder.Encode(reply)
		}
	}()
	return session, func() [][]any {
		session.close()
		<-done
		mu.Lock()
		defer mu.Unlock()
		return commands
	}
}

func TestTracksAfterLoad(t *testing.T) {
	subtitle := "https://192.0.2.1:8791/api/v1/subtitles/su_H4k2"
	audio, embedded := 1, 0
	for _, tc := range []struct {
		subAdd string
		want   [][]any
	}{
		{"ok", [][]any{
			{"get_property", "track-list"},
			{"set_property", "aid", float64(2)},
			{"sub-add", subtitle, "auto"},
			{"get_property", "track-list"},
			{"set_property", "sid", float64(2)},
			{"quit"},
		}},
		// A rejected or slow sub-add keeps the audio choice and playback.
		{"reject", [][]any{
			{"get_property", "track-list"},
			{"set_property", "aid", float64(2)},
			{"sub-add", subtitle, "auto"},
			{"quit"},
		}},
		{"slow", [][]any{
			{"get_property", "track-list"},
			{"set_property", "aid", float64(2)},
			{"sub-add", subtitle, "auto"},
			{"quit"},
		}},
	} {
		t.Run(tc.subAdd, func(t *testing.T) {
			session, commands := fakeTracks(t, subtitle, tc.subAdd)
			session.tracks = &Tracks{AudioOrder: &audio, SubtitleOrder: &embedded, ExternalSubtitles: []string{subtitle}, SelectSubtitle: subtitle}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := session.applyTracks(ctx); err != nil {
				t.Fatal(err)
			}
			if got := commands(); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("commands %v", got)
			}
		})
	}
}

func TestSeeksStayInTheItem(t *testing.T) {
	whole := session{}
	if whole.bounded() || whole.clamp(5000) != 5000 {
		t.Fatal("a request without an interval was bounded")
	}
	// Episode 13 sits from 1440 to 2880 seconds in a shared file.
	episode := session{from: 1440, end: 2880}
	for _, tc := range []struct{ target, want float64 }{
		{0, 1440}, {1400, 1440}, {2000, 2000}, {2878, 2878}, {2879, 2878}, {9000, 2878},
	} {
		if got := episode.clamp(tc.target); got != tc.want {
			t.Errorf("clamp(%v) = %v, want %v", tc.target, got, tc.want)
		}
	}
}

func TestNoRedirectsOnlyWhenAsked(t *testing.T) {
	player := Player{}
	if slices.Contains(player.arguments("ipc", Request{}), "--stream-lavf-o=max_redirects=0") {
		t.Fatal("a request that did not ask turned redirects off")
	}
	if !slices.Contains(player.arguments("ipc", Request{NoRedirects: true}), "--stream-lavf-o=max_redirects=0") {
		t.Fatal("redirects stayed on")
	}
}
