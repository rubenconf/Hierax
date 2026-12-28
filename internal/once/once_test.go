package once

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"
)

type counted struct {
	fstest.MapFS
	times *int
}

func (c counted) ReadFile(name string) ([]byte, error) { *c.times++; return c.MapFS.ReadFile(name) }

func TestReadsOnce(t *testing.T) {
	times := 0
	f := New(counted{fstest.MapFS{"a/b.txt": {Data: []byte("hello")}}, &times})
	for range 3 {
		if b, err := fs.ReadFile(f, "a/b.txt"); err != nil || string(b) != "hello" {
			t.Fatal(string(b), err)
		}
	}
	if times != 1 {
		t.Errorf("read %d times", times)
	}
	if _, err := fs.ReadFile(f, "none"); err == nil {
		t.Error("a file that is not there gives no error")
	}
	if l, err := fs.ReadDir(f, "a"); err != nil || len(l) != 1 {
		t.Error(l, err)
	}
}

func TestReadsAhead(t *testing.T) {
	times := 0
	f := New(counted{fstest.MapFS{"a": {Data: []byte("x")}, "b": {Data: []byte("y")}}, &times})
	f.Ahead(t.Context(), []string{"a", "b", "none"}, 1)
	for _, name := range []string{"a", "b"} {
		if _, err := fs.ReadFile(f, name); err != nil {
			t.Fatal(err)
		}
	}
	stopped, stop := context.WithCancel(t.Context())
	stop()
	f.Ahead(stopped, []string{"a", "b"}, 0)
}
