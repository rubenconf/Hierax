package code

import (
	"context"
	"testing"
)

func TestGeneral(t *testing.T) {
	r, err := Analyze(context.Background(), "testdata/other")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Modules) != 3 || r.Modules[0].Folder != "src/api" || len(r.Modules[0].Using) != 1 || r.Modules[0].Using[0] != "src/core/orders" {
		t.Errorf("modules = %+v", r.Modules)
	}
	if len(r.Routes) != 2 || r.Routes[0].Site != "src/api/server.py:2" || r.Routes[1].Method != "POST" {
		t.Fatalf("routes = %+v", r.Routes)
	}
	if d := r.Routes[0].UsedFrom; len(d) != 1 || d[0].Site != "web/index.html:1" {
		t.Errorf("from = %+v", d)
	}
	if len(r.Notices) != 1 || r.Languages[0] != "Python" {
		t.Errorf("does not warn about what it does not read: %v %v", r.Notices, r.Languages)
	}
}
