package music

import (
	"bufio"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/NickBevers/iglo-music/api"
)

// Events reads one state event stream until it closes or ctx is cancelled.
// notify should return promptly. The caller can reconnect and poll State
// separately to recover from a missed notification.
func (c *Client) Events(ctx context.Context, notify func()) error {
	res, err := c.request(ctx, http.MethodGet, "/api/events", nil, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	contentType, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil || contentType != "text/event-stream" {
		return errors.New("music player did not send an event stream")
	}
	scanner := bufio.NewScanner(res.Body)
	event := ""
	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := scanner.Text()
		if line == "" {
			if event == api.EventState && notify != nil {
				notify()
			}
			event = ""
			continue
		}
		if value, ok := strings.CutPrefix(line, "event:"); ok {
			event = strings.TrimPrefix(value, " ")
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if scanner.Err() != nil {
		return errors.New("music player event stream stopped answering")
	}
	return io.EOF
}
