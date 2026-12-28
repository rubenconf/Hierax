package code

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/calls"
	"hierax/internal/containers"
	"hierax/internal/folders"
	"hierax/internal/interpret"
	"hierax/internal/mcp"
	"hierax/internal/network"
	"hierax/internal/once"
	"hierax/internal/schema"
	"hierax/internal/scripts"
	"hierax/internal/structure"
	"hierax/internal/webserver"
)

type Variable struct {
	Name          string   `json:"name"`
	Declared      []string `json:"isDeclared"`
	WasRead       []string `json:"wasRead"`
	Browser       bool     `json:"browser"`
	OutsideConfig []string `json:"outsideConfig"`
	Undeclared    bool     `json:"undeclared"`
}

type Result struct {
	Files     int        `json:"files"`
	FilesRead int        `json:"filesRead"`
	Skipped   int        `json:"skipped"`
	Laravel   bool       `json:"laravel"`
	Variables []Variable `json:"variables"`

	Routes         []Route          `json:"routes"`
	Packages       []Package        `json:"packages"`
	LaravelVersion string           `json:"laravelVersion"`
	PHP            string           `json:"php"`
	Notices        []string         `json:"notices"`
	Views          []View           `json:"views"`
	Pages          []Page           `json:"pages"`
	Pieces         []Piece          `json:"pieces"`
	Languages      []string         `json:"languages"`
	Modules        []Module         `json:"modules"`
	Followed       bool             `json:"-"`
	Program        *calls.Program   `json:"-"`
	Network        []network.Server `json:"-"`
	Edges          []Snippet        `json:"-"`
	Present        string           `json:"-"`
	MCP            []mcp.Server     `json:"-"`

	InPart []string `json:"-"`
	before *original
	loose  []interpret.Part
	unread func() []interpret.Part

	Desktop bool `json:"-"`

	files    fs.FS
	scripted bool
	seen     map[string]bool
	about    func(file string, line int) string

	Open       []Quote              `json:"-"`
	Structure  *structure.Structure `json:"-"`
	Reach      *network.Reach       `json:"-"`
	Server     *webserver.Set       `json:"-"`
	Containers *containers.System   `json:"-"`
	Data       []schema.Table       `json:"-"`

	Prints map[string]uint64 `json:"-"`
}

const (
	maxFile         = 2 << 20
	filesAtOnce     = 16
	maxManifest     = 20 << 20
	maxPresentation = 2500
)

var (
	extension = map[string]bool{".php": true, ".js": true, ".mjs": true, ".ts": true, ".jsx": true, ".tsx": true, ".vue": true}
	inPHP     = regexp.MustCompile(`(?:\b(env|getenv)\(\s*|\$_ENV\[\s*)['"]([A-Za-z_][A-Za-z0-9_]*)['"]`)
	inJS      = regexp.MustCompile(`\b(?:process\.env|import\.meta\.env)(?:\.|\[['"])([A-Za-z_][A-Za-z0-9_]*)`)
	isPublic  = regexp.MustCompile(`^(VITE_|MIX_|NEXT_PUBLIC_|REACT_APP_|NUXT_PUBLIC_)`)
)

func (r *Result) Empty() bool {
	return r.FilesRead+len(r.Languages)+len(r.Routes)+len(r.Packages)+len(r.Data) == 0 && r.Containers == nil
}

func Analyze(ctx context.Context, root string) (*Result, error) {
	if info, err := os.Stat(root); err != nil {
		return nil, err
	} else if !info.IsDir() {
		return nil, &fs.PathError{Op: "read", Path: root, Err: fs.ErrInvalid}
	}
	return analyzeOwn(ctx, root)
}

func AnalyzeFS(ctx context.Context, root fs.FS) (r *Result, err error) {
	defer func() {
		if e := recover(); e != nil {
			r, err = nil, fmt.Errorf("the code could not be read: %v", e)
		}
	}()
	files := root
	ahead := once.New(root)
	root = ahead
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go ahead.Ahead(ctx, toRead(ctx, root), filesAtOnce)
	data := make(chan []schema.Table, 1)
	go func() { data <- schema.Read(root) }()

	w := newWalk(ctx, root)
	r = w.r
	r.Server, r.files = webserver.Read(root), files
	if err := fs.WalkDir(root, ".", w.visit); err != nil {
		return nil, err
	}
	if len(w.p.sources) > 0 {
		w.p.assemble(w.front, w.security())
		w.p, w.front = nil, nil
		if err := r.besidePHP(ctx, root, w); err != nil {
			return nil, err
		}
	} else if err := r.general(ctx, root); err != nil {
		return nil, err
	}
	r.behindServer()
	r.exchanges(root)
	r.packages(root, w.manifest)
	r.MCP = append(r.MCP, mcp.Configured(w.manifest)...)
	r.Data = <-data
	r.docker(root)
	r.Present = presentation(root)
	r.Variables = w.variables()
	return r, nil
}

func toRead(ctx context.Context, root fs.FS) (names []string) {
	fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil:
			return nil
		case d.IsDir() && folders.Skip(name):
			return fs.SkipDir
		case !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".env") || !readable(name):
			return nil
		}
		if info, err := d.Info(); err == nil && info.Size() <= maxFile {
			names = append(names, name)
		}
		return nil
	})
	return names
}

func (r *Result) behindServer() {
	for i := range r.Routes {
		x := &r.Routes[i]
		name, rule := r.Server.Before(x.Path)
		if rule == nil {
			continue
		}
		text := rule.What + ", asked by " + name
		if rule.Does == webserver.Closes {
			text = "closed by " + name
		}
		x.Access = append(x.Access, Quote{text, rule.Site, true})
	}
}

func (r *Result) docker(root fs.FS) {
	r.Containers = containers.Read(root)
	if r.Containers == nil || r.Reach == nil {
		return
	}
	for _, c := range r.Containers.Containers {
		for _, p := range c.Ports {
			if p.Outside != "" {
				r.Reach.Doors = append(r.Reach.Doors, network.Published(p.Site, strings.Trim(p.Outside, "?"), p.Computer))
			}
		}
	}
}

func presentation(root fs.FS) string {
	for _, name := range []string{"README.md", "readme.md", "README"} {
		if b, err := fs.ReadFile(root, name); err == nil {
			return strings.ToValidUTF8(string(b[:min(len(b), maxPresentation)]), "")
		}
	}
	return ""
}

func (r *Result) exchanges(root fs.FS) {
	if len(r.Routes) == 0 {
		return
	}
	asks := []schema.Ask{}
	for _, x := range r.Routes {
		asks = append(asks, schema.Ask{Method: x.Method, Path: x.Path, Route: x.Site, Site: x.ActionSite})
	}
	for i, e := range schema.Exchanges(root, asks) {
		r.Routes[i].Exchange = e
	}
}

func isFile(root fs.FS, name string) bool {
	list, _ := fs.ReadDir(root, path.Dir(name))
	return slices.ContainsFunc(list, func(d fs.DirEntry) bool { return d.Name() == path.Base(name) && d.Type().IsRegular() })
}

func (p *project) assemble(front []frontFile, security map[string]string) {
	for _, r := range sorted(p.sources) {
		f := p.sources[r]
		for i := range f.ts {
			if f.is(i, "Schema") && f.is(i+1, "::") && f.is(i+2, "create") && f.k(i+4) == 's' {
				p.tables[f.ts[i+4].t] = f.site(i)
			}
		}
	}
	several := map[string]bool{}
	for _, c := range p.classes {
		for _, i := range c.inter {
			i = strings.ToLower(i)
			several[i] = p.providers[i] != ""
			p.providers[i] = c.name
		}
	}
	for i, v := range several {
		if v {
			delete(p.providers, i)
		}
	}
	p.wire()
	p.trace = p.tracer()
	if p.r.Laravel {
		p.laravel()
	}
	if (!p.r.Laravel || p.home != "") && !p.symfony(security) {
		p.vanilla(func(name string) bool { return isFile(p.r.files, name) })
	}
	p.linkUp(front)
	pages := []scripts.File{}
	for _, f := range front {
		pages = append(pages, scripts.File{Path: f.route, Text: f.text})
	}
	p.r.askedFrom(pages)
	p.screens(front)
	p.pieces()
	p.program()
	slices.SortStableFunc(p.r.Routes, func(a, b Route) int { return strings.Compare(a.Path, b.Path) })
}
