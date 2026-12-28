package code

import (
	"cmp"
	"context"
	"hierax/internal/structure"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"hierax/internal/calls"
	"hierax/internal/folders"
	"hierax/internal/network"
	"hierax/internal/scripts"
)

type Module struct {
	Folder string   `json:"folder"`
	Files  []string `json:"files"`
	Using  []string `json:"using"`
}

var (
	languages = map[string]string{
		".c": "C", ".cc": "C++", ".cpp": "C++", ".h": "C++", ".hpp": "C++", ".cs": "C#", ".go": "Go", ".java": "Java", ".kt": "Kotlin",
		".py": "Python", ".rb": "Ruby", ".scala": "Scala", ".ex": "Elixir", ".exs": "Elixir", ".groovy": "Groovy", ".clj": "Clojure", ".cljs": "Clojure", ".cljc": "Clojure",
		".fs": "F#", ".pl": "Perl", ".pm": "Perl", ".lua": "Lua", ".erl": "Erlang", ".rs": "Rust", ".swift": "Swift", ".dart": "Dart", ".html": "HTML",
		".js": "JavaScript", ".mjs": "JavaScript", ".cjs": "JavaScript", ".jsx": "JavaScript", ".ts": "TypeScript", ".tsx": "TypeScript", ".vue": "Vue", ".svelte": "Svelte",
	}
	spoken    = map[string]bool{".proto": true, ".cr": true, ".graphql": true, ".graphqls": true}
	notOwn    = regexp.MustCompile(`(?i)^(\..+|tests?|__tests__|specs?)$`)
	beside    = regexp.MustCompile(`(?i)^(third_?party|external|examples?|docs?)$`)
	isTest    = regexp.MustCompile(`(?i)(_test|\.test|\.spec|Tests?)\.\w+$|\.min\.js$`)
	imports   = regexp.MustCompile(`(?m)^\s*(?:#include\s*"([^"]+)"|(?:import|export)\b[^\n]*?["']([^"'\n]+)["']|(?:from|import|use|using)\s+([\w.:]+)|\s*"([\w./-]+/[\w./-]+)"\s*$)|\brequire\(\s*["']([^"']+)["']`)
	declares  = regexp.MustCompile(`(?i)(?:\.|@|\b)(get|post|put|patch|delete|route|HandleFunc|Handle|GetMapping|PostMapping|PutMapping|PatchMapping|DeleteMapping)\(\s*["'](?:(GET|POST|PUT|PATCH|DELETE) )?(/[^"'\s]*)["']\s*[,)]`)
	inBrowser = regexp.MustCompile(`["'` + "`" + `](/[\w./{}$-]+)`)
	verb      = regexp.MustCompile(`(?i)^(get|post|put|patch|delete)`)
)

type generalFile struct{ route, text string }

func (r *Result) collect(ctx context.Context, root fs.FS) (files, more []generalFile, err error) {
	describe := map[string]int{}
	err = fs.WalkDir(root, ".", func(rel string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if rel != "." && (folders.Skip(rel) || notOwn.MatchString(d.Name()) || beside.MatchString(d.Name()) && !folders.InSource(rel)) {
				return fs.SkipDir
			}
			return nil
		}
		language, helps := languages[strings.ToLower(path.Ext(rel))], helps[path.Ext(rel)]
		info, err := d.Info()
		if language == "" && !helps || isTest.MatchString(d.Name()) || err != nil || !info.Mode().IsRegular() || info.Size() > maxFile {
			return nil
		}
		b, err := fs.ReadFile(root, rel)
		if err != nil {
			return nil
		}
		r.print(rel, b)
		if helps && isMapper(rel, string(b)) {
			more = append(more, generalFile{rel, string(b)})
			return nil
		}
		if helps {
			return nil
		}
		files = append(files, generalFile{rel, string(b)})
		describe[language]++
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	for l := range describe {
		r.Languages = append(r.Languages, l)
	}
	slices.SortFunc(r.Languages, func(a, b string) int { return cmp.Or(describe[b]-describe[a], cmp.Compare(a, b)) })
	return files, more, nil
}

func (r *Result) general(ctx context.Context, root fs.FS) error {
	files, more, err := r.collect(ctx, root)
	if err != nil {
		return err
	}
	texts := []network.File{}
	for _, a := range files {
		texts = append(texts, network.File{Path: a.route, Text: a.text})
	}
	r.reach(texts)
	r.followCalls(files)
	defer r.leaveUnread(files)
	r.scripted = r.Program == nil && r.followScripts(files, more)
	if (r.Program == nil || r.scripted) && r.followOthers(files, more) || r.scripted {
		r.Notices = append(r.Notices, "Hierax has followed the requests by reading the code, without running it. Calls made through templates, libraries or names worked out at run time may be missing.")
		return nil
	}
	r.modules(files)
	r.endpoints(files)
	if r.Program != nil {
		r.Edges = edges(files)
		r.Network = network.Read(texts, "")
		r.Notices = append(r.Notices, "Hierax has followed the calls by reading the code, without running it. It does not know which way each condition goes, and calls made through templates or other libraries may be missing.")
		return nil
	}
	return nil
}

func (r *Result) reach(files []network.File) {
	files = slices.DeleteFunc(slices.Clone(files), func(f network.File) bool {
		return isTest.MatchString(f.Path) || strings.Contains(f.Path, ".min.") || slices.ContainsFunc(strings.Split(path.Dir(f.Path), "/"), func(d string) bool { return d != "." && notOwn.MatchString(d) })
	})
	drawn := make(chan *structure.Structure, 1)
	go func() {
		parts := []structure.File{}
		for _, f := range files {
			parts = append(parts, structure.File{Path: f.Path, Text: f.Text})
		}
		drawn <- structure.Read(parts)
	}()
	r.Reach = network.ReadReach(files, network.Read(files, ""))
	list := scriptFiles(files)
	for _, a := range scripts.Asks(list) {
		r.Reach.Asked(a.Host, a.Variable, a.Library, network.Ask{Method: a.Method, Path: a.Path, Site: a.Site, Sends: a.Sends, Keys: a.Keys})
	}
	r.leaveLoose(files)
	r.MCP = scripts.Servers(list)
	r.Structure = <-drawn
}

func scriptFiles(files []network.File) (list []scripts.File) {
	for _, f := range files {
		list = append(list, scripts.File{Path: f.Path, Text: f.Text})
	}
	return list
}

func (r *Result) followCalls(files []generalFile) {
	if len(r.Languages) == 0 || r.Languages[0] != "C++" && r.Languages[0] != "C" {
		return
	}
	cpp := []calls.File{}
	for _, a := range files {
		if l := languages[strings.ToLower(path.Ext(a.route))]; l == "C++" || l == "C" {
			cpp = append(cpp, calls.File{Path: a.route, Text: a.text})
		}
	}
	p := calls.Read(cpp)
	if slices.ContainsFunc(p.Triggers, func(d calls.Trigger) bool { return d.Kind == "startup" }) {
		r.Program, r.Desktop = p, true
	}
}

func (r *Result) modules(files []generalFile) {
	folders, ends := map[string]*Module{}, map[string]string{}
	for _, a := range files {
		c := path.Dir(a.route)
		if folders[c] == nil {
			folders[c] = &Module{Folder: c}
		}
		folders[c].Files = append(folders[c].Files, path.Base(a.route))
		noExt := strings.TrimSuffix(a.route, path.Ext(a.route))
		for _, s := range []string{noExt, c} {
			for ; strings.Contains(s, "/"); _, s, _ = strings.Cut(s, "/") {
				if another, found := ends[s]; found && another != c {
					ends[s] = ""
				} else {
					ends[s] = c
				}
			}
		}
	}
	for _, a := range files {
		m := folders[path.Dir(a.route)]
		for _, x := range imports.FindAllStringSubmatch(a.text, -1) {
			destination := cmp.Or(x[1], x[2], x[3], x[4], x[5])
			if x[3] != "" {
				destination = strings.NewReplacer("::", "/", ".", "/").Replace(destination)
			} else if strings.HasPrefix(destination, ".") {
				destination = path.Join(m.Folder, destination)
			}
			destination = strings.TrimSuffix(destination, path.Ext(destination))
			another := ""
			for s := destination; another == "" && strings.Contains(s, "/"); _, s, _ = strings.Cut(s, "/") {
				another = ends[s]
			}
			if another != "" && another != m.Folder && !slices.Contains(m.Using, another) {
				m.Using = append(m.Using, another)
			}
		}
	}
	for _, c := range sorted(folders) {
		r.Modules = append(r.Modules, *folders[c])
	}
}

func (r *Result) endpoints(files []generalFile) {
	where := map[string][]int{}
	for _, a := range files {
		if path.Ext(a.route) == ".html" {
			r.Views = append(r.Views, View{File: a.route})
			continue
		}
		for _, m := range declares.FindAllStringSubmatchIndex(a.text, -1) {
			method, path := a.text[m[2]:m[3]], a.text[m[6]:m[7]]
			if m[4] >= 0 {
				method = a.text[m[4]:m[5]]
			}
			if method = strings.ToUpper(verb.FindString(method)); method == "" {
				method = "GET"
			}
			site := a.route + ":" + strconv.Itoa(1+strings.Count(a.text[:m[0]], "\n"))
			where[path] = append(where[path], len(r.Routes))
			r.Routes = append(r.Routes, Route{Method: method, Path: path, Site: site})
		}
	}
	r.mentioned(files, where)
}

func (r *Result) mentioned(files []generalFile, where map[string][]int) {
	for _, a := range files {
		for _, m := range inBrowser.FindAllStringSubmatchIndex(a.text, -1) {
			for _, i := range where[a.text[m[2]:m[3]]] {
				x := &r.Routes[i]
				if strings.HasPrefix(x.Site, a.route+":") || slices.ContainsFunc(x.UsedFrom, func(c Quote) bool { return c.Text == a.route }) {
					continue
				}
				x.UsedFrom = append(x.UsedFrom, Quote{Text: a.route, Site: a.route + ":" + strconv.Itoa(1+strings.Count(a.text[:m[0]], "\n"))})
			}
		}
	}
}
