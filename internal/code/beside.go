package code

import (
	"context"
	"io/fs"
	"path"
	"slices"
	"strings"

	"hierax/internal/network"
)

func (r *Result) besidePHP(ctx context.Context, root fs.FS, w *walk) error {
	files, more, err := r.collect(ctx, root)
	if err != nil {
		return err
	}
	languages := r.Languages
	r.Languages = nil
	files = slices.DeleteFunc(files, func(f generalFile) bool { return isPage[path.Ext(f.route)] && !w.ownPackage(f.route) })
	more = slices.DeleteFunc(more, func(f generalFile) bool { return !w.ownPackage(f.route) })
	texts, known := slices.Clone(w.texts), map[string]bool{}
	for _, f := range texts {
		known[f.Path] = true
	}
	for _, f := range files {
		if !known[f.route] {
			texts = append(texts, network.File{Path: f.route, Text: f.text})
		}
	}
	r.reach(texts)
	r.scripted = r.followScripts(files, more)
	if !r.followOthers(files, more) && !r.scripted {
		return nil
	}
	r.Languages = append([]string{"PHP"}, languages...)
	r.leaveUnread(files)
	return nil
}

func (w *walk) ownPackage(file string) bool {
	for d := path.Dir(file); d != "."; d = path.Dir(d) {
		if isFile(w.root, d+"/package.json") {
			return !w.hasPHP(d)
		}
	}
	return false
}

func (w *walk) hasPHP(folder string) bool {
	for _, f := range w.php {
		if strings.HasPrefix(f, folder+"/") {
			return true
		}
	}
	return false
}
