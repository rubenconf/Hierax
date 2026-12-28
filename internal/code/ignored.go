package code

import (
	"cmp"
	"context"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"

	"hierax/internal/network"
)

type ownFS struct {
	fs.FS
	ignored []string
}

func (f ownFS) ReadFile(name string) ([]byte, error) { return fs.ReadFile(f.FS, name) }

func (f ownFS) Stat(name string) (fs.FileInfo, error) { return fs.Stat(f.FS, name) }

func (f ownFS) ReadDir(name string) ([]fs.DirEntry, error) {
	list, err := fs.ReadDir(f.FS, name)
	return slices.DeleteFunc(slices.Clone(list), func(d fs.DirEntry) bool {
		return d.IsDir() && slices.Contains(f.ignored, path.Join(name, d.Name()))
	}), err
}

func Ignored(ctx context.Context, folder string) (r []string) {
	for _, x := range ignoredByGit(ctx, folder) {
		if name, isFolder := strings.CutSuffix(x, "/"); isFolder && name != "." && !strings.HasPrefix(path.Base(name), ".") {
			r = append(r, name)
		}
	}
	return r
}

func ignoredByGit(ctx context.Context, folder string) []string {
	list, _ := git(ctx, folder, nil, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z")
	return strings.FieldsFunc(string(list), func(r rune) bool { return r == 0 })
}

func git(ctx context.Context, folder string, in io.Reader, args ...string) ([]byte, error) {
	c := exec.CommandContext(ctx, "git", append([]string{"-C", folder, "-c", "core.fsmonitor=false"}, args...)...)
	c.Stdin = in
	return c.Output()
}

func analyzeOwn(ctx context.Context, folder string) (*Result, error) {
	ignored := Ignored(ctx, folder)
	r, err := AnalyzeFS(ctx, ownFS{os.DirFS(folder), ignored})
	if err != nil {
		return nil, err
	}
	r.onThisComputer(network.LocalIP())
	if len(ignored) > 0 {
		r.Notices = append(r.Notices, "Not read, because git ignores them: "+strings.Join(ignored, ", ")+".")
	}
	return r, nil
}

func (r *Result) onThisComputer(ip string) {
	for i := range r.Network {
		r.Network[i].Address = strings.ReplaceAll(r.Network[i].Template, "{ip}", cmp.Or(ip, "{ip}"))
	}
}
