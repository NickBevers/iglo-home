package mpv

import (
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/playback/loading"
)

func (p *Player) withLoadingDisplay(run func(ready func()) error) error {
	output, ok := p.Display.(display.LoadingDisplay)
	if !ok {
		return display.WithRelease(p.Display, func() error { return run(func() {}) })
	}
	indicator, err := loading.New()
	if err != nil {
		return err
	}
	return display.WithLoadingFrame(output, indicator.Frame(), func() error {
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer output.UpdateReleasedFrame(nil)
			ticker := time.NewTicker(theme.LoadingInterval)
			defer ticker.Stop()
			for {
				select {
				case <-stop:
					return
				case <-ticker.C:
					output.UpdateReleasedFrame(indicator.Advance())
				}
			}
		}()
		ready := sync.OnceFunc(func() {
			close(stop)
			<-done
		})
		defer ready()
		return run(ready)
	})
}
