// Package web shows the menu in a local browser during development.
package web

import (
	"context"
	"fmt"
	"image"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	memory "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
)

const maxPendingRegions = 8

type subscription struct {
	ready   chan struct{}
	regions []image.Rectangle
}

type Display struct {
	mu       sync.Mutex
	frame    *memory.Display
	released bool
	clients  map[*subscription]struct{}
	actions  chan<- input.Action
}

var _ display.Display = (*Display)(nil)

func New(actions chan<- input.Action) *Display {
	return &Display{
		frame:   memory.New(),
		clients: make(map[*subscription]struct{}),
		actions: actions,
	}
}

func (d *Display) Present(frame *image.RGBA, regions ...image.Rectangle) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.released {
		return nil
	}
	if err := d.frame.Present(frame, regions...); err != nil {
		return err
	}
	if len(regions) == 0 {
		regions = []image.Rectangle{display.Bounds()}
	}
	for client := range d.clients {
		for _, region := range regions {
			client.add(region.Intersect(display.Bounds()))
		}
		if len(client.regions) > 0 {
			select {
			case client.ready <- struct{}{}:
			default:
			}
		}
	}
	return nil
}

func (sub *subscription) add(region image.Rectangle) {
	if region.Empty() {
		return
	}
	for i, pending := range sub.regions {
		if region.In(pending) {
			return
		}
		if pending.In(region) {
			sub.regions[i] = region
			return
		}
	}
	// Give a slow client a current full frame when too many regions build up.
	if len(sub.regions) == maxPendingRegions {
		sub.regions = append(sub.regions[:0], display.Bounds())
		return
	}
	sub.regions = append(sub.regions, region)
}

// Shown is when the last frame was ready for the browsers.
func (d *Display) Shown() time.Time { return d.frame.Shown() }

func (d *Display) Release() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.released = true
	return nil
}

func (d *Display) Acquire() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.released = false
	return nil
}

func (d *Display) subscribe() *subscription {
	d.mu.Lock()
	defer d.mu.Unlock()
	client := &subscription{
		ready:   make(chan struct{}, 1),
		regions: []image.Rectangle{display.Bounds()},
	}
	d.clients[client] = struct{}{}
	client.ready <- struct{}{}
	return client
}

func (d *Display) unsubscribe(client *subscription) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.clients, client)
}

func (d *Display) snapshots(client *subscription) []*image.RGBA {
	d.mu.Lock()
	defer d.mu.Unlock()
	result := make([]*image.RGBA, 0, len(client.regions))
	for _, region := range client.regions {
		result = append(result, d.frame.Snapshot(region))
	}
	client.regions = client.regions[:0]
	return result
}

// Listen restricts the development server to the local machine.
func Listen(ctx context.Context, address string) (net.Listener, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || !localHost(host) {
		return nil, fmt.Errorf("web display needs a loopback address such as 127.0.0.1:8080")
	}
	if strings.EqualFold(host, "localhost") {
		address = net.JoinHostPort("127.0.0.1", port)
	}
	return (&net.ListenConfig{}).Listen(ctx, "tcp", address)
}

func localHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil && addr.Unmap().IsLoopback()
}

// Handler serves the development display and accepts browser key events.
func (d *Display) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", index)
	mux.HandleFunc("GET /frames", d.frames)
	mux.HandleFunc("POST /keys", d.key)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if !localHost(host) {
			http.Error(w, "The web display is local", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
