package music

import (
	"context"
	"strings"

	"github.com/NickBevers/iglo-music/api"
)

func (c *Client) State(ctx context.Context) (api.PlayerState, error) {
	state, err := getJSON[api.PlayerState](ctx, c, "/api/state", nil)
	if c.token != "" {
		state.Error = strings.ReplaceAll(state.Error, c.token, "[redacted]")
	}
	return state, err
}

func (c *Client) Play(ctx context.Context, request api.PlayRequest) error {
	return c.post(ctx, "play", request)
}

func (c *Client) Add(ctx context.Context, request api.AddRequest) error {
	return c.post(ctx, "queue/add", request)
}

func (c *Client) Jump(ctx context.Context, index int) error {
	return c.post(ctx, "jump", api.IndexRequest{Index: index})
}

func (c *Client) Remove(ctx context.Context, index int) error {
	return c.post(ctx, "queue/remove", api.IndexRequest{Index: index})
}

func (c *Client) Move(ctx context.Context, from, to int) error {
	return c.post(ctx, "queue/move", api.MoveRequest{From: from, To: to})
}

func (c *Client) Clear(ctx context.Context) error    { return c.post(ctx, "queue/clear", nil) }
func (c *Client) Pause(ctx context.Context) error    { return c.post(ctx, "pause", nil) }
func (c *Client) Resume(ctx context.Context) error   { return c.post(ctx, "resume", nil) }
func (c *Client) Toggle(ctx context.Context) error   { return c.post(ctx, "toggle", nil) }
func (c *Client) Stop(ctx context.Context) error     { return c.post(ctx, "stop", nil) }
func (c *Client) Next(ctx context.Context) error     { return c.post(ctx, "next", nil) }
func (c *Client) Previous(ctx context.Context) error { return c.post(ctx, "previous", nil) }

func (c *Client) Seek(ctx context.Context, seconds float64) error {
	return c.post(ctx, "seek", api.SeekRequest{Position: seconds})
}

func (c *Client) Shuffle(ctx context.Context, on bool) error {
	return c.post(ctx, "shuffle", api.ShuffleRequest{On: on})
}

func (c *Client) Repeat(ctx context.Context, mode api.Repeat) error {
	return c.post(ctx, "repeat", api.RepeatRequest{Mode: mode})
}

func (c *Client) Volume(ctx context.Context, percent int) error {
	return c.post(ctx, "volume", api.VolumeRequest{Volume: percent})
}
