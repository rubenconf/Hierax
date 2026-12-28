package once

import (
	"context"
	"io/fs"
	"sync"
)

type FS struct {
	fs.FS
	files, folders sync.Map
}

func New(root fs.FS) *FS { return &FS{FS: root} }

func (f *FS) ReadFile(name string) ([]byte, error) {
	read, _ := f.files.LoadOrStore(name, sync.OnceValues(func() ([]byte, error) { return fs.ReadFile(f.FS, name) }))
	return read.(func() ([]byte, error))()
}

func (f *FS) Ahead(ctx context.Context, names []string, atOnce int) {
	next := make(chan string)
	for range atOnce {
		go func() {
			for name := range next {
				f.ReadFile(name)
			}
		}()
	}
	defer close(next)
	for _, name := range names {
		select {
		case next <- name:
		case <-ctx.Done():
			return
		}
	}
}

func (f *FS) ReadDir(name string) ([]fs.DirEntry, error) {
	read, _ := f.folders.LoadOrStore(name, sync.OnceValues(func() ([]fs.DirEntry, error) { return fs.ReadDir(f.FS, name) }))
	return read.(func() ([]fs.DirEntry, error))()
}

func (f *FS) Stat(name string) (fs.FileInfo, error) { return fs.Stat(f.FS, name) }
