package panel

import "os"

func (p *Panel) chooseFolder() (string, error) {
	p.mu.Lock()
	start := p.status.Destination
	p.mu.Unlock()
	if info, err := os.Stat(start); err != nil || !info.IsDir() {
		start, _ = os.Getwd()
	}
	return p.pick(start)
}
