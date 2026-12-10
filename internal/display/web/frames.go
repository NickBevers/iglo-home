package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"time"
)

type patch struct {
	X   int    `json:"x"`
	Y   int    `json:"y"`
	PNG []byte `json:"png"`
}

func (d *Display) frames(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	controller := http.NewResponseController(w)
	client := d.subscribe()
	defer d.unsubscribe(client)
	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}

	for {
		var message []byte
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			message = []byte(": keepalive\n\n")
		case <-client.ready:
			images := d.snapshots(client)
			if len(images) == 0 {
				continue
			}
			patches := make([]patch, 0, len(images))
			for _, pixels := range images {
				var data bytes.Buffer
				if err := encoder.Encode(&data, pixels); err != nil {
					return
				}
				patches = append(patches, patch{X: pixels.Rect.Min.X, Y: pixels.Rect.Min.Y, PNG: data.Bytes()})
			}
			payload, err := json.Marshal(patches)
			if err != nil {
				return
			}
			message = fmt.Appendf(nil, "event: frame\ndata: %s\n\n", payload)
		}
		_ = controller.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := w.Write(message); err != nil || controller.Flush() != nil {
			return
		}
		_ = controller.SetWriteDeadline(time.Time{})
	}
}
