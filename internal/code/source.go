package code

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"hierax/internal/folders"
	"hierax/internal/interpret"
)

var errNoSource = errors.New("there is no code to read here: a web was opened, not a project")

func (r *Result) Part(file string) (interpret.Part, error) {
	if r == nil || r.files == nil {
		return interpret.Part{}, errNoSource
	}
	file = path.Clean(strings.ReplaceAll(file, `\`, "/"))
	if !fs.ValidPath(file) || !readable(file) || strings.HasPrefix(path.Base(file), ".env") || !r.isReal(file) {
		return interpret.Part{}, fmt.Errorf("%s is not a file of the code that can be read", file)
	}
	b, err := fs.ReadFile(r.files, file)
	if err != nil || len(b) > maxFile {
		return interpret.Part{}, fmt.Errorf("%s cannot be read", file)
	}
	return interpret.Whole(file, string(b)), nil
}

func (r *Result) isReal(file string) bool {
	for d := path.Dir(file); d != "."; d = path.Dir(d) {
		list, _ := fs.ReadDir(r.files, path.Dir(d))
		if !slices.ContainsFunc(list, func(e fs.DirEntry) bool { return e.Name() == path.Base(d) && e.IsDir() }) {
			return false
		}
	}
	return isFile(r.files, file)
}

func (r *Result) Find(text string, most int) (sites []Quote, more int, err error) {
	if r == nil || r.files == nil {
		return nil, 0, errNoSource
	}
	text = strings.ToLower(text)
	err = fs.WalkDir(r.files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && folders.Skip(name) {
			return fs.SkipDir
		}
		if !d.Type().IsRegular() || !readable(name) {
			return nil
		}
		p, err := r.Part(name)
		if err != nil {
			return nil
		}
		for i, l := range p.Lines {
			if !strings.Contains(strings.ToLower(l), text) {
				continue
			}
			if len(sites) == most {
				more++
				continue
			}
			sites = append(sites, Quote{Text: strings.TrimSpace(l), Site: fmt.Sprintf("%s:%d", name, i+1)})
		}
		return nil
	})
	return sites, more, err
}
