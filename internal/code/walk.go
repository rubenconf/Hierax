package code

import (
	"bytes"
	"context"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"hierax/internal/folders"
	"hierax/internal/network"
	"hierax/internal/secret"
)

type walk struct {
	ctx   context.Context
	root  fs.FS
	r     *Result
	p     *project
	front []frontFile
	texts []network.File
	php   []string
	vars  map[string]*Variable
}

func newWalk(ctx context.Context, root fs.FS) *walk {
	homes := laravelHomes(root)
	r := &Result{Laravel: len(homes) > 0}
	p := newProject(r)
	if r.Laravel {
		p.home, p.apart = homes[0], homes[1:]
	}
	return &walk{ctx: ctx, root: root, r: r, p: p, vars: map[string]*Variable{}}
}

const deepestHome = 3

func laravelHomes(root fs.FS) (homes []string) {
	fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		folder, file := path.Split(name)
		switch {
		case err != nil:
			return nil
		case d.IsDir() && (folders.Skip(name) || strings.Count(name, "/") >= deepestHome):
			return fs.SkipDir
		case !d.IsDir() && file == "artisan" && (folder == "" || isFile(root, folder+"bootstrap/app.php")):
			homes = append(homes, folder)
		}
		return nil
	})
	slices.SortStableFunc(homes, func(a, b string) int { return strings.Count(a, "/") - strings.Count(b, "/") })
	if slices.Contains(homes, "") {
		return homes[:1]
	}
	return homes
}

func (w *walk) visit(rel string, d fs.DirEntry, err error) error {
	switch {
	case w.ctx.Err() != nil:
		return w.ctx.Err()
	case err != nil:
		w.r.Skipped++
		return nil
	case d.IsDir() && folders.Skip(rel):
		return fs.SkipDir
	case !d.Type().IsRegular():
		return nil
	}
	w.r.Files++
	isEnv := d.Name() == ".env" || strings.HasPrefix(d.Name(), ".env.")
	if !isEnv && !extension[strings.ToLower(path.Ext(rel))] {
		return nil
	}
	info, err := d.Info()
	if err != nil || info.Size() > maxFile {
		w.r.Skipped++
		return nil
	}
	b, err := fs.ReadFile(w.root, rel)
	if err != nil {
		w.r.Skipped++
		return nil
	}
	w.r.FilesRead++
	if isEnv {
		for _, name := range secret.Names(b) {
			w.variable(name).Declared = append(w.variable(name).Declared, rel)
		}
		return nil
	}
	w.source(rel, b)
	w.readVariables(rel, b)
	return nil
}

func (w *walk) source(rel string, b []byte) {
	text := string(b)
	w.texts = append(w.texts, network.File{Path: rel, Text: text})
	isPHP, isView := isPHP(rel), strings.HasSuffix(rel, ".blade.php")
	if isPHP && !isView {
		f := newSource(rel, text)
		w.r.print(rel, b)
		w.p.sources[rel] = f
		w.php = append(w.php, rel)
		w.p.indexFile(f)
	}
	isBuilt := strings.HasPrefix(strings.TrimPrefix(rel, w.p.home), "public/build/") || strings.HasSuffix(rel, ".min.js")
	if (!isPHP || isView || !w.p.ofLaravel(rel)) && !isBuilt {
		w.p.views[rel] = true
		w.front = append(w.front, frontFile{rel, text})
		w.r.print(rel, b)
	}
}

func isPHP(rel string) bool { return strings.EqualFold(path.Ext(rel), ".php") }

func (w *walk) variable(name string) *Variable {
	if w.vars[name] == nil {
		w.vars[name] = &Variable{Name: name, Browser: isPublic.MatchString(name)}
	}
	return w.vars[name]
}

func (w *walk) readVariables(rel string, b []byte) {
	if !bytes.Contains(b, []byte("env")) && !bytes.Contains(b, []byte("_ENV")) {
		return
	}
	for i, line := range bytes.Split(b, []byte("\n")) {
		site := rel + ":" + strconv.Itoa(i+1)
		if !isPHP(rel) {
			for _, m := range inJS.FindAllSubmatch(line, -1) {
				x := w.variable(string(m[1]))
				x.WasRead = append(x.WasRead, site)
			}
			continue
		}
		for _, m := range inPHP.FindAllSubmatch(line, -1) {
			x := w.variable(string(m[2]))
			x.WasRead = append(x.WasRead, site)
			if own, ok := w.p.inLaravel(rel); ok && string(m[1]) == "env" && !strings.HasPrefix(own, "config/") {
				x.OutsideConfig = append(x.OutsideConfig, site)
			}
		}
	}
}

func (w *walk) variables() (r []Variable) {
	for _, x := range w.vars {
		x.Undeclared = len(x.Declared) == 0
		r = append(r, *x)
	}
	slices.SortFunc(r, func(a, b Variable) int { return strings.Compare(a.Name, b.Name) })
	return r
}

func (w *walk) security() map[string]string {
	r := map[string]string{}
	for _, name := range securityFiles {
		b, _ := fs.ReadFile(w.root, name)
		r[name] = string(b)
	}
	return r
}

func (w *walk) manifest(name string) string {
	if info, err := fs.Stat(w.root, name); err != nil || !isFile(w.root, name) || info.Size() > maxManifest {
		return ""
	}
	b, _ := fs.ReadFile(w.root, name)
	w.r.print(name, b)
	return string(b)
}
