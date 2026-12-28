package calls

import (
	"slices"
	"testing"
)

const tapes = `
struct Tap { rigtorp::SPSCQueue<Frame> frames; };
class Camera { Tap* tap_; void receive() { tap_->frames.try_push(Frame{}); } };
class Recorder { Tap& tap_; void drain() { while (auto* x = tap_.frames.front()) { tap_.frames.pop(); } } };
class Engine { Other& other_; void block() { fill(other_.sound); } };
struct Other { lib::Queue<Sample> sound; };
void fill(lib::Queue<Sample>& queue) { queue.push(1); }
class Writer { lib::Queue<Sample>& queue_; void run() { queue_.pop(); } };
class Alone { std::queue<int> mine_; void a() { mine_.push(1); } void b() { mine_.pop(); } };
class Stranger { std::queue<int> its_; void b() { its_.pop(); } };
`

func TestQueues(t *testing.T) {
	r := []string{}
	for _, q := range Read([]File{{"a.cpp", tapes}}).Queues {
		s := q.From.Owner + "." + q.From.Name + " > " + q.Name + " > " + q.To.Owner + "." + q.To.Name + " " + q.Puts + " " + q.Takes
		if q.Unsure {
			s += " ?"
		}
		r = append(r, s)
	}
	expected := []string{
		"Camera.receive > Tap.frames > Recorder.drain a.cpp:3 a.cpp:4",
		"Engine.block > Queue<Sample> > Writer.run a.cpp:5 a.cpp:8 ?",
	}
	if !slices.Equal(r, expected) {
		t.Errorf("queues = %q", r)
	}
}

func TestInnerClass_sameName(t *testing.T) {
	const s = `
class View { struct Track { void paint(); }; };
class Engine { struct Track { void process(); }; void process(); };
void Engine::Track::process() { a(); }
void Engine::process() { b(); }
`
	var r []string
	for _, f := range Read([]File{{"a.cpp", s}}).Functions {
		r = append(r, f.cls.Name+"."+f.Name)
	}
	if !slices.Equal(r, []string{"Track.process", "Engine.process"}) {
		t.Errorf("functions = %v", r)
	}
}
