package code

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLastCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is missing")
	}
	d := t.TempDir()
	put := func(n, text string) {
		os.MkdirAll(filepath.Dir(filepath.Join(d, n)), 0o755)
		os.WriteFile(filepath.Join(d, n), []byte(text), 0o600)
	}
	git := func(args ...string) {
		t.Helper()
		if b, err := exec.Command("git", append([]string{"-C", d, "-c", "user.name=x", "-c", "user.email=x@example.org", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, b)
		}
	}
	put("app/a.php", "<?php\nbefore();\n")
	put("vendor/b.php", "<?php other();")
	put("photo.png", "x")
	put(".gitignore", "/generated\n*.min.js\n")
	put("generated/c.php", "<?php")
	put("app/d.min.js", "x")
	git("init", "-q")
	if _, err := LastCommit(context.Background(), d); err == nil {
		t.Error("there is no commit yet")
	}
	git("add", "-A")
	git("commit", "-q", "-m", "one")
	put("app/a.php", "<?php\nafter();\n")
	commit, err := LastCommit(context.Background(), d)
	if err != nil || commit.ID == "" {
		t.Fatal(commit, err)
	}
	files := commit.Files
	for site, left := range map[string]bool{"generated/c.php:3": true, "app/d.min.js": true, "app/a.php:2": false, "generated.php:1": false} {
		if commit.Leaves(site) != left {
			t.Errorf("%s: git leaves it out: %v", site, !left)
		}
	}
	if b, err := fs.ReadFile(files, "app/a.php"); string(b) != "<?php\nbefore();\n" {
		t.Errorf("%q %v", b, err)
	}
	for _, n := range []string{"vendor/b.php", "photo.png"} {
		if _, err := fs.Stat(files, n); err == nil {
			t.Errorf("%s is not read by the analysis", n)
		}
	}
	if inside, err := LastCommit(context.Background(), filepath.Join(d, "app")); err != nil {
		t.Error(err)
	} else if _, err := fs.Stat(inside.Files, "a.php"); err != nil {
		t.Error("a folder inside the repository:", err)
	}
}
