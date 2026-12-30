package web

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
)

func TestFramesSendInitialImageThenDirtyRegions(t *testing.T) {
	dev := New(nil)
	frame := image.NewRGBA(display.Bounds())
	if err := dev.Present(frame); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	recorder := &streamRecorder{
		ResponseRecorder: httptest.NewRecorder(),
		ctx:              ctx,
		events:           make(chan []byte),
	}
	request := httptest.NewRequest(http.MethodGet, "http://localhost/frames", nil).WithContext(ctx)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		dev.Handler().ServeHTTP(recorder, request)
	}()
	defer func() {
		cancel()
		<-finished
	}()

	initial := readFrame(t, recorder.events)
	if len(initial) != 1 {
		t.Fatalf("initial frame contains %d regions", len(initial))
	}
	assertPatch(t, initial[0], display.Bounds(), color.RGBA{})

	first := image.Rect(10, 20, 34, 50)
	second := image.Rect(90, 20, 118, 52)
	red := color.RGBA{R: 255, A: 255}
	blue := color.RGBA{B: 255, A: 255}
	frame.SetRGBA(first.Min.X, first.Min.Y, red)
	frame.SetRGBA(second.Min.X, second.Min.Y, blue)
	if err := dev.Present(frame, first, second); err != nil {
		t.Fatal(err)
	}
	frame.SetRGBA(first.Min.X, first.Min.Y, blue)
	update := readFrame(t, recorder.events)
	if len(update) != 2 {
		t.Fatalf("update contains %d regions, want 2", len(update))
	}
	assertPatch(t, update[0], first, red)
	assertPatch(t, update[1], second, blue)
}

func TestKeyboardDispatch(t *testing.T) {
	actions := make(chan input.Action, 1)
	handler := New(actions).Handler()
	for key, want := range map[string]input.Action{
		"ArrowRight": {Kind: input.Right},
		"Enter":      {Kind: input.OK},
		"Backspace":  {Kind: input.Back},
		" ":          {Kind: input.PlayPause},
		"é":          {Kind: input.Text, Text: "é"},
	} {
		data, err := json.Marshal(key)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, "http://localhost/keys", bytes.NewReader(data))
		request.Header.Set("X-Iglo-Request", "1")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusNoContent {
			t.Fatalf("key %q returned HTTP %d", key, response.Code)
		}
		select {
		case action := <-actions:
			want.At = action.At
			if action.At.IsZero() || action != want {
				t.Fatalf("key %q sent %+v, want %+v", key, action, want)
			}
		default:
			t.Fatalf("key %q sent no action", key)
		}
	}
}

type streamRecorder struct {
	*httptest.ResponseRecorder
	ctx    context.Context
	events chan []byte
}

func (recorder *streamRecorder) Flush() {
	message := bytes.Clone(recorder.Body.Bytes())
	recorder.Body.Reset()
	select {
	case recorder.events <- message:
	case <-recorder.ctx.Done():
	}
}

func readFrame(t *testing.T, events <-chan []byte) []patch {
	t.Helper()
	select {
	case event := <-events:
		data, ok := strings.CutPrefix(string(event), "event: frame\ndata: ")
		if !ok {
			t.Fatalf("unexpected event %q", event)
		}
		var result []patch
		if err := json.Unmarshal([]byte(data), &result); err != nil {
			t.Fatal(err)
		}
		return result
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for a frame")
		return nil
	}
}

func assertPatch(t *testing.T, patch patch, region image.Rectangle, topLeft color.Color) {
	t.Helper()
	pixels, err := png.Decode(bytes.NewReader(patch.PNG))
	if err != nil {
		t.Fatal(err)
	}
	if image.Pt(patch.X, patch.Y) != region.Min || pixels.Bounds().Size() != region.Size() {
		t.Fatalf("patch at (%d,%d) has PNG bounds %v, want %v", patch.X, patch.Y, pixels.Bounds(), region)
	}
	if actual := color.RGBAModel.Convert(pixels.At(0, 0)); actual != topLeft {
		t.Fatalf("top left pixel is %v, want %v", actual, topLeft)
	}
}
