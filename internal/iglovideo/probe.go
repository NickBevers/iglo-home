package iglovideo

import (
	"context"
	"errors"

	"github.com/NickBevers/iglo-home/internal/video"
)

const probeLimit = 128

type probeKey struct {
	item     string
	fallback bool
}

type probeVerdict struct {
	itemRevision  string
	mediaRevision string
	rejected      bool
	reason        string
}

// CheckPlayable only keeps the verdict. The catalogue exposes the item
// revision, and playback info exposes the media revision. Prepare always
// gets a fresh session and records any change to the media.
func (c catalog) CheckPlayable(ctx context.Context, id, revision string) error {
	key := probeKey{id, c.jellyfinFallback}
	if known := c.client.cachedProbe(key); revision != "" && known.itemRevision == revision {
		if known.rejected {
			return &UnplayableError{Reason: known.reason}
		}
		return nil
	}
	info, err := c.playbackInfo(ctx, id)
	c.client.rememberProbe(key, revision, info, err)
	return err
}

func (c *Client) cachedProbe(key probeKey) probeVerdict {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.probes[key]
}

func (c *Client) rememberProbe(key probeKey, revision string, info PlaybackInfo, err error) {
	var rejection *UnplayableError
	if revision == "" || err != nil && !errors.As(err, &rejection) {
		return
	}
	verdict := probeVerdict{itemRevision: revision, mediaRevision: info.MediaRevision}
	if rejection != nil {
		verdict.rejected, verdict.reason = true, rejection.Reason
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if current, exists := c.probes[key]; exists {
		if current == verdict {
			return
		}
	} else {
		if len(c.probeOrder) == probeLimit {
			delete(c.probes, c.probeOrder[0])
			c.probeOrder = c.probeOrder[1:]
		}
		c.probeOrder = append(c.probeOrder, key)
	}
	if c.probes == nil {
		c.probes = make(map[probeKey]probeVerdict)
	}
	c.probes[key] = verdict
}

func (c catalog) playbackInfo(ctx context.Context, id string) (PlaybackInfo, error) {
	info, err := c.client.PlaybackInfo(ctx, id)
	if err != nil || info.Media == nil {
		return info, err
	}
	media := video.Pi4Media{Container: probeValue(info.Media.Container)}
	if stream := info.Media.Video; stream != nil {
		media.Codec, media.Profile = probeValue(stream.Codec), probeValue(stream.Profile)
		media.BitDepth, media.Width, media.Height = probeValue(stream.BitDepth), stream.Width, stream.Height
	}
	if c.jellyfinFallback {
		if media.DirectPlayable() {
			return info, nil
		}
	} else if media.WithinHardLimits() {
		return info, nil
	}
	return info, &UnplayableError{Reason: "unsupported_on_device"}
}

func probeValue[T any](value *T) T {
	if value != nil {
		return *value
	}
	var zero T
	return zero
}
