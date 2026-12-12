package mpv

import (
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/playback/loading"
)

func (p *Player) withLoadingDisplay(details loading.Details, signal display.HDRSignal, run func(ready func()) error) error {
	output, ok := p.Display.(display.LoadingDisplay)
	if !ok {
		return display.WithRelease(p.Display, func() error { return run(nil) })
	}
	frame, indicator, err := loading.New(details, time.Now())
	if err != nil {
		return err
	}
	return display.WithLoadingFrame(output, frame, signal, func() error {
		frame = nil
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
					for _, region := range indicator.Advance() {
						output.UpdateReleasedFrame(region)
					}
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
