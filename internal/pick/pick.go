package pick

import (
	"errors"
	"sync"
)

var (
	ErrOpen    = errors.New("the window to choose a folder is already open")
	ErrMissing = errors.New("this computer has no window to choose a folder: write its path")
	one        sync.Mutex
)

func Folder(start string) (string, error) {
	if !one.TryLock() {
		return "", ErrOpen
	}
	defer one.Unlock()
	return choose(start)
}
