package code

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

type broken struct{ fs.FS }

func (broken) Open(string) (fs.File, error) { panic("broken") }

func TestHalfWrittenCodeDoesNotCloseTheProgram(t *testing.T) {
	if _, err := AnalyzeFS(context.Background(), broken{}); err == nil {
		t.Error("it had to say that it could not be read")
	}
	for _, text := range []string{"router =", "urlpatterns = [path('', include())]", "class A(", "def f(", ".get(", "from", "x = {"} {
		files := fstest.MapFS{"a.py": {Data: []byte("from fastapi import FastAPI\napp = FastAPI()\n.get('/x')\ndef x(): pass\n" + text)}}
		if r, err := AnalyzeFS(context.Background(), files); err != nil || len(r.Routes) == 0 {
			t.Errorf("%q: %v, %v", text, r, err)
		}
	}
	for _, text := range []string{"const x =", "export default", "import {", "class A {", "app.use(", "app.post('/y',", "`${", "export {"} {
		files := fstest.MapFS{"a.ts": {Data: []byte("const app = express();\napp.get('/x', (a, b) => b.send(1));\n" + text)}}
		if r, err := AnalyzeFS(context.Background(), files); err != nil || len(r.Routes) == 0 {
			t.Errorf("%q: %v, %v", text, r, err)
		}
	}
}

func TestFollowsTypeScript(t *testing.T) {
	r, err := Analyze(context.Background(), "testdata/notes")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Followed || r.Program == nil || len(r.Routes) != 2 {
		t.Fatalf("the two requests are not followed: %+v", r.Routes)
	}
	for _, x := range r.Routes {
		if len(x.Tables) != 1 || x.Tables[0].Table != "notes" || x.Tables[0].Writes != (x.Method == "POST") {
			t.Errorf("%s %s: tables = %+v", x.Method, x.Path, x.Tables)
		}
		if x.Method != "POST" {
			if len(x.Access) > 0 || !strings.Contains(x.fn.Says, "none found") {
				t.Errorf("reading the notes asks for nothing: %+v", x)
			}
			continue
		}
		if len(x.Access) != 1 || x.Access[0].Text != "requireLogin" || x.Access[0].Site != "src/notes.router.ts:9" {
			t.Errorf("access = %+v", x.Access)
		}
		if len(x.UsedFrom) != 1 || x.UsedFrom[0].Site != "web/NewNote.tsx:2" {
			t.Errorf("used from = %+v", x.UsedFrom)
		}
	}
}
