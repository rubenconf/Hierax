package panel

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTheBarReachesTheChat(t *testing.T) {
	l, _, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	p := New(l, "")
	defer p.Erase()
	write := func(s string) (string, error) {
		said, err := p.open(context.Background(), struct{ Destination string }{s})
		text, _ := said.(string)
		return text, err
	}
	if _, err := write("who can delete an order?"); err == nil || !strings.Contains(err.Error(), "No chat") {
		t.Fatalf("nobody was listening, and it says %v", err)
	}

	heard := make(chan string, 1)
	listen := func() {
		go func() { heard <- p.Wait(context.Background()) }()
		for range 200 {
			p.mu.Lock()
			on := p.chat.listening > 0
			p.mu.Unlock()
			if on {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("it does not listen")
	}
	hears := func(want string) {
		t.Helper()
		select {
		case s := <-heard:
			if s != want {
				t.Errorf("the chat heard %q, not %q", s, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("the chat did not hear %q", want)
		}
	}

	listen()
	if said, err := write("who can delete\nan order?"); err != nil || said != "Asked in the chat" {
		t.Errorf("%q %v", said, err)
	}
	hears("ASKED in the bar of the page: who can delete an order?\n")

	if said, _ := write("and who reads it?"); !strings.Contains(said, "busy") {
		t.Errorf("nobody is listening now, and it says %q", said)
	}
	go func() { heard <- p.Wait(context.Background()) }()
	hears("ASKED in the bar of the page: and who reads it?\n")

	project := filepath.Join(t.TempDir(), "my shop")
	os.MkdirAll(project, 0o700)
	os.WriteFile(filepath.Join(project, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600)
	listen()
	if said, err := write(project); err != nil || said != "" {
		t.Errorf("a folder with a space is not a question: %q %v", said, err)
	}
	hears("OPENED in the bar of the page: " + project + "\n")
}

func TestOnlyWhatIsNotAPlaceIsAQuestion(t *testing.T) {
	for s, want := range map[string]bool{
		"who can delete an order?": true, "tables?": true, "show the tables": true,
		"shop": false, `C:\work\my shop`: false, "/home/work/my shop": false, "./my shop": false, "https://shop.example.com/a b": false,
	} {
		if isQuestion(s) != want {
			t.Errorf("%q: question = %v", s, !want)
		}
	}
}
