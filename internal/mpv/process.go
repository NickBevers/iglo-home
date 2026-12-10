package mpv

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"syscall"
	"time"
)

const (
	connectTimeout = 5 * time.Second
	connectRetry   = 20 * time.Millisecond
	shutdownGrace  = 750 * time.Millisecond
)

type process struct {
	cmd  *exec.Cmd
	done chan struct{}
	err  error
}

func startProcess(binary string, args []string) (*process, error) {
	if binary == "" {
		binary = "mpv"
	}
	// The player can include media URLs or headers in diagnostics.
	// Keep its output private and send media details only over IPC.
	cmd := exec.Command(binary, args...)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("could not start mpv: %w", err)
	}
	p := &process{cmd: cmd, done: make(chan struct{})}
	go func() {
		p.err = cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

func (p *process) connect(ctx context.Context, socket string) (net.Conn, error) {
	wait, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	retry := time.NewTicker(connectRetry)
	defer retry.Stop()
	dialer := net.Dialer{}
	for {
		conn, err := dialer.DialContext(wait, "unix", socket)
		if err == nil {
			return conn, nil
		}
		select {
		case <-wait.Done():
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return nil, errors.New("timed out waiting for the mpv socket")
		case <-p.done:
			if p.err != nil {
				return nil, fmt.Errorf("mpv exited before opening its socket: %w", p.err)
			}
			return nil, errors.New("mpv exited before opening its socket")
		case <-retry.C:
		}
	}
}

func (p *process) stop() {
	if p.wait(shutdownGrace) {
		return
	}
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	if p.wait(shutdownGrace) {
		return
	}
	_ = p.cmd.Process.Kill()
	<-p.done
}

func (p *process) wait(limit time.Duration) bool {
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case <-p.done:
		return true
	case <-timer.C:
		return false
	}
}
