package panel

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"hierax/internal/containers"
	"hierax/internal/network"
)

const dockerWaits = 15 * time.Second

func (p *Panel) LookAtDocker(ctx context.Context) (string, error) {
	p.mu.Lock()
	turn, system, folder := p.turn, p.containers, p.projectFolder()
	p.mu.Unlock()
	if system == nil {
		return "", errors.New("no file of Docker was found")
	}
	ctx, stop := context.WithTimeout(ctx, dockerWaits)
	defer stop()
	live, err := containers.LookAtDocker(ctx, p.runDocker)
	if err != nil {
		return "", err
	}
	now, err := system.Running(live, folder)
	if err != nil {
		return "", err
	}
	found := 0
	for _, c := range now.Containers {
		if len(c.Addresses()) > 0 {
			found++
		}
	}
	p.change(turn, func(e *status) {
		p.live = live
		e.Addresses = true
		e.Reading++
	})
	return fmt.Sprintf("The page shows the address of %d of %d containers. They are only there: not here, and not saved.\n", found, len(now.Containers)), nil
}

func (p *Panel) projectFolder() string {
	folder, _ := filepath.Abs(p.status.Destination)
	return folder
}

func (p *Panel) withAddresses() *containers.System {
	if p.containers == nil {
		return nil
	}
	if p.live != nil {
		if now, err := p.containers.Running(p.live, p.projectFolder()); err == nil {
			return now.Estimated()
		}
	}
	return p.containers.Estimated()
}

func (p *Panel) computer() string {
	if !p.status.Addresses {
		return ""
	}
	return network.LocalIP()
}
