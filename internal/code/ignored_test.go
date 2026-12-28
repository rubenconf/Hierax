package code

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWhatGitIgnoresIsNotRead(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is missing")
	}
	folder := t.TempDir()
	for name, text := range map[string]string{
		".gitignore":          "/reference/\n/.cache/\n",
		"app.py":              "from flask import Flask\napp = Flask(__name__)\n@app.get('/orders')\ndef orders(): return []\n",
		"reference/other.py":  "from flask import Flask\napp = Flask(__name__)\n@app.get('/theirs')\ndef theirs(): return []\n",
		"src/reference/me.py": "x = 1\n",
	} {
		os.MkdirAll(filepath.Dir(filepath.Join(folder, name)), 0o700)
		os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600)
	}
	if got := Ignored(t.Context(), folder); len(got) != 0 {
		t.Errorf("without git = %v", got)
	}
	if out, err := exec.Command("git", "-C", folder, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	ignored := Ignored(t.Context(), folder)
	if !slices.Equal(ignored, []string{"reference"}) {
		t.Fatalf("ignored = %v", ignored)
	}
	r, err := Analyze(t.Context(), folder)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{}
	for _, x := range r.Routes {
		paths = append(paths, x.Path)
	}
	if all := strings.Join(paths, " "); !strings.Contains(all, "/orders") || strings.Contains(all, "/theirs") {
		t.Errorf("routes = %v", paths)
	}
	if !slices.Contains(r.Notices, "Not read, because git ignores them: reference.") {
		t.Errorf("notices = %v", r.Notices)
	}
	if s := Stamps(folder, ignored); len(s) != 2 {
		t.Errorf("stamps = %v", s)
	}
}
