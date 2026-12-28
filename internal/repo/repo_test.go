package repo

import (
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestOf(t *testing.T) {
	for address, want := range map[string]Repo{
		"https://github.com/owner/shop":                       {"https://github.com/owner/shop", "", "shop"},
		"https://github.com/owner/shop.git":                   {"https://github.com/owner/shop.git", "", "shop"},
		"https://github.com/owner/shop/tree/dev/src?tab=code": {"https://github.com/owner/shop", "dev", "shop"},
		"https://github.com/owner/shop/issues":                {"https://github.com/owner/shop", "", "shop"},
		"https://gitlab.com/group/inner/shop":                 {"https://gitlab.com/group/inner/shop", "", "shop"},
		"https://gitlab.com/group/inner/shop/-/tree/dev":      {"https://gitlab.com/group/inner/shop", "dev", "shop"},
		"https://codeberg.org/owner/shop/src/branch/dev":      {"https://codeberg.org/owner/shop", "dev", "shop"},
		"https://git.example.com/team/shop.git":               {"https://git.example.com/team/shop.git", "", "shop"},
		"git@github.com:owner/shop.git":                       {"ssh://git@github.com/owner/shop.git", "", "shop"},
	} {
		if got, ok := Of(address); !ok || got != want {
			t.Errorf("%s = %+v", address, got)
		}
	}
	for _, web := range []string{"https://github.com", "https://github.com/owner", "https://shop.example.com/a/b", "http://localhost:8000", "file:///home/shop.git", "ext::sh -c id", "samples/shop", `C:\code\shop.git`, "--upload-pack=x"} {
		if r, ok := Of(web); ok {
			t.Errorf("%s is not a repository: %+v", web, r)
		}
	}
}

func serve(t *testing.T) string {
	t.Setenv("TMP", t.TempDir())
	t.Setenv("TMPDIR", os.Getenv("TMP"))
	root := t.TempDir()
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=x", "-c", "user.email=x@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Skip("git: ", string(out), err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main", "shop")
	os.WriteFile(filepath.Join(root, "shop", "server.js"), []byte("const app = require('express')()\napp.delete('/orders/:id', (req, res) => res.end())\napp.listen(3000)\n"), 0o600)
	git("-C", "shop", "add", ".")
	git("-C", "shop", "commit", "-qm", "x")
	s := httptest.NewServer(&cgi.Handler{Path: "git", Args: []string{"http-backend"}, InheritEnv: []string{"PATH"}, Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1", "SYSTEMROOT=" + os.Getenv("SYSTEMROOT")}})
	path, err := exec.LookPath("git")
	if err != nil {
		t.Skip("there is no git")
	}
	s.Config.Handler.(*cgi.Handler).Path = path
	t.Cleanup(s.Close)
	return s.URL + "/shop/.git"
}

func TestRead(t *testing.T) {
	address := serve(t)
	r, ok := Of(address)
	if !ok {
		t.Fatal(address)
	}
	got, err := Read(t.Context(), r)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Routes) != 1 || !strings.Contains(got.Routes[0].Path, "orders") {
		t.Errorf("its code is read: %+v", got.Routes)
	}
	r.Branch = "missing"
	if _, err := Read(t.Context(), r); err == nil || !strings.Contains(err.Error(), "no branch") {
		t.Error("a branch that is not there is said:", err)
	}
	if _, err := Read(t.Context(), Repo{URL: strings.Replace(address, "shop", "other", 1)}); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Error("and a repository too:", err)
	}
	if _, err := Read(t.Context(), Repo{URL: "https://invented@example.com/a/b.git"}); err == nil || !strings.Contains(err.Error(), "carries a key") {
		t.Error("one with a key is not used:", err)
	}
	if left, _ := os.ReadDir(os.TempDir()); len(left) > 0 {
		t.Error("nothing downloaded is left:", left)
	}
}
