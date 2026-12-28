package drawing

import (
	"testing"
)

func TestMainLineIsTheMostOwn(t *testing.T) {
	d := &Drawing{Nodes: []Node{{ID: "a"}, {ID: "b"}, {ID: "sessions"}, {ID: "songs"}}, Flows: []Flow{
		{From: "a", To: "sessions", Evidence: []string{"1", "2", "3"}}, {From: "b", To: "sessions", Evidence: []string{"4"}}, {From: "a", To: "songs", Evidence: []string{"1", "2"}},
	}}
	d.onlyMain()
	if !d.Flows[0].Secondary || d.Flows[1].Secondary || d.Flows[2].Secondary {
		t.Errorf("flows = %+v", d.Flows)
	}
}
