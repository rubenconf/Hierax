package drawing

import (
	"slices"
	"strings"
	"testing"

	"hierax/internal/calls"
	"hierax/internal/code"
)

func TestQueue_isAnotherLine(t *testing.T) {
	const camera = `
struct Tap { lib::Queue<Frame> frames; };
struct Camera { Tap& tap_; void receive() { tap_.frames.push(1); } };
struct File { void write() { fwrite(1); } };
struct Recorder { Tap& tap_; File file_; std::jthread t_; Recorder() : t_([this] { drain(); }) {} void drain() { tap_.frames.pop(); file_.write(); } };
int main() { Tap tap; Camera camera{tap}; Recorder recorder; camera.receive(); }`
	h := FromCode(&code.Result{Program: calls.Read([]calls.File{{Path: "a.cpp", Text: camera}})}, "x")
	d := h.Sketch()
	i := slices.IndexFunc(d.Flows, func(f Flow) bool { return f.Shared })
	if i < 0 || d.Flows[i].From != "Camera" || d.Flows[i].To != "Recorder" || !d.Flows[i].Seen || !slices.Equal(d.Flows[i].Sites, []string{"a.cpp:3", "a.cpp:5"}) {
		t.Fatalf("flows = %+v", d.Flows)
	}
	_, p, err := h.Paint(d, "Camera", "File")
	if err != nil {
		t.Fatal(err)
	}
	if s := p.Path.AsText(p); !strings.Contains(s, "Recorder.drain() (a.cpp:5) [through the queue Tap.frames, not a call]") || !strings.Contains(s, "File.write()") {
		t.Errorf("path = %s", s)
	}
}

func TestSound_bothWays(t *testing.T) {
	for line, both := range map[string]bool{"manager.open(inputs, outputs);": true, "manager.play(song);": false} {
		h := clock(t)
		h.edges = []code.Snippet{{File: "clock.cpp", FirstLine: 1, Lines: []string{"AudioDeviceManager manager;", line}}}
		d := h.Sketch()
		i := slices.IndexFunc(d.Flows, func(f Flow) bool { return f.To == "outside-sound" })
		if i < 0 || d.Flows[i].Both != both {
			t.Errorf("%s: %+v", line, d.Flows)
		}
	}
}
