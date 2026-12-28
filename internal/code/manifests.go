package code

import (
	"encoding/json"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/containers"
	"hierax/internal/folders"
)

var (
	isManifest  = regexp.MustCompile(`(?i)^(composer\.(json|lock)|package(-lock)?\.json|yarn\.lock|pnpm-lock\.yaml|bun\.lock|poetry\.lock|uv\.lock|Pipfile\.lock|pyproject\.toml|requirements[\w.-]*\.txt|Cargo\.(toml|lock)|go\.mod|pom\.xml|.+\.gradle(\.kts)?|gradle\.properties|libs\.versions\.toml|.+\.(cs|fs|vb)proj|Directory\.Packages\.props|packages\.config|Gemfile\.lock|CMakeLists\.txt|\.(nvmrc|(node|python|ruby|php)-version))$`)
	bringsPages = regexp.MustCompile(`(?i)\.(html?|php|vue|svelte|[mc]?[jt]s|[jt]sx|cshtml|ejs|twig|erb|hbs|jsp)$`)
	notShipped  = regexp.MustCompile(`(?i)^(\..+|tests?|__tests__|testdata|fixtures?|examples?|e2e)$`)

	lockOf = map[string][]string{
		"npm": {"package-lock.json", "yarn.lock", "pnpm-lock.yaml", "bun.lock"}, "PyPI": {"poetry.lock", "uv.lock", "Pipfile.lock"}, "crates.io": {"Cargo.lock"}, "Packagist": {"composer.lock"},
	}
)

func (r *Result) packages(root fs.FS, gives func(string) string) {
	files := map[string][]string{".": nil}
	fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		name := path.Base(p)
		switch {
		case err != nil:
			return nil
		case d.IsDir():
			if p != "." && (folders.Skip(p) || notShipped.MatchString(name)) {
				return fs.SkipDir
			}
		case !d.Type().IsRegular():
		case isManifest.MatchString(name):
			files[path.Dir(p)] = append(files[path.Dir(p)], name)
		case containers.IsFile(name):
			r.images(p, gives(p))
		case bringsPages.MatchString(name):
			r.brought(root, p)
		}
		return nil
	})
	for _, folder := range sorted(files) {
		here := func(name string) string { return gives(path.Join(folder, name)) }
		one := &Result{}
		if folder == "." {
			one = r
		}
		before := len(one.Packages)
		one.locks(root, folder, here)
		covered := func(ecosystem string) bool {
			for up := folder; ; up = path.Dir(up) {
				if slices.ContainsFunc(lockOf[ecosystem], func(l string) bool { return slices.Contains(files[up], l) }) {
					return true
				}
				if up == "." {
					return false
				}
			}
		}
		for _, name := range files[folder] {
			one.declared(folder, name, here(name), covered, gives)
		}
		for i := before; i < len(one.Packages) && folder != "."; i++ {
			one.Packages[i].Site = path.Join(folder, one.Packages[i].Site)
		}
		if one != r {
			r.Packages = append(r.Packages, one.Packages...)
		}
	}
	slices.SortStableFunc(r.Packages, func(a, b Package) int {
		return strings.Compare(a.Ecosystem+a.Name+a.Version, b.Ecosystem+b.Name+b.Version)
	})
}

var (
	atLeast    = regexp.MustCompile(`^(?:[~^=v\s]|>=|~>)*(\d+(?:\.\d+)*[\w.+-]*)$`)
	firstOf    = regexp.MustCompile(`(?:^|[\s,|])((?:>=|~=|==|\^|~)?\s*v?\d[\w.+-]*)`)
	aSpec      = regexp.MustCompile(`"([A-Za-z0-9][\w.-]*)(?:\[[^\]]*\])?\s*([<>=~!][^";]*)?`)
	inToml     = regexp.MustCompile(`(?m)^([\w-]+)\s*=\s*(?:"([^"]*)"|\{[^}\n]*?\bversion\s*=\s*"([^"]*)")`)
	tomlHead   = regexp.MustCompile(`(?m)^\[([^\]]+)\]`)
	pyList     = regexp.MustCompile(`(?ms)^(dependencies|[\w-]+)\s*=\s*\[(.*?)^?\s*\]\s*$`)
	reqAtLeast = regexp.MustCompile(`(?m)^([A-Za-z0-9._-]+)(?:\[[^\]]*\])?\s*((?:>=|~=)[^#;\n]+)`)
	gemLocked  = regexp.MustCompile(`(?m)^    ([\w.-]+) \(([\d][\w.]*)[^)]*\)`)
	bunLocked  = regexp.MustCompile(`(?m)^\s*"[^"]+": \["(@?[^@"]+)@(\d[^"]*)"`)
	aRuntime   = regexp.MustCompile(`^v?(\d+\.\d+\.\d+)$`)
	goTool     = regexp.MustCompile(`(?m)^toolchain go(\d+\.\d+\.\d+)`)
)

func (r *Result) put(ecosystem, name, written string, development bool, site string) {
	p := Package{Ecosystem: ecosystem, Name: name, Direct: true, Development: development, Site: site}
	written = strings.TrimSpace(written)
	first := written
	if m := firstOf.FindStringSubmatch(written); m != nil {
		first = strings.TrimPrefix(strings.TrimPrefix(m[1], "=="), "~=")
	}
	if m := atLeast.FindStringSubmatch(strings.TrimSpace(first)); m != nil {
		p.Version = m[1]
	}
	if exact := strings.TrimPrefix(strings.TrimLeft(written, "= v"), "v"); exact != p.Version || p.Version == "" {
		p.Range = written
	}
	r.addPackage(p)
}

func (r *Result) declared(folder, name, text string, covered func(string) bool, gives func(string) string) {
	text = strings.ReplaceAll(text, "\r", "")
	at := func(what string) string { return name + ":" + line(text, what) }
	each := func(find *regexp.Regexp, ecosystem string, direct bool) {
		for _, m := range find.FindAllStringSubmatchIndex(text, -1) {
			r.addPackage(Package{Ecosystem: ecosystem, Name: text[m[2]:m[3]], Version: text[m[4]:m[5]], Direct: direct, Site: name + ":" + lineAt(text, m[2])})
		}
	}
	switch low := strings.ToLower(name); {
	case low == "package.json" && !covered("npm"), low == "composer.json" && !covered("Packagist"):
		var x map[string]json.RawMessage
		json.Unmarshal([]byte(text), &x)
		ecosystem, keys := "npm", []string{"dependencies", "devDependencies"}
		if low == "composer.json" {
			ecosystem, keys = "Packagist", []string{"require", "require-dev"}
		}
		for i, k := range keys {
			asks := map[string]string{}
			json.Unmarshal(x[k], &asks)
			for _, n := range sorted(asks) {
				if ecosystem == "npm" || strings.Contains(n, "/") {
					r.put(ecosystem, n, asks[n], i > 0, at(`"`+n+`"`))
				}
			}
		}
	case low == "bun.lock":
		each(bunLocked, "npm", false)
	case low == "gemfile.lock":
		each(gemLocked, "RubyGems", false)
	case low == "pipfile.lock":
		var x map[string]map[string]struct{ Version string }
		json.Unmarshal([]byte(text), &x)
		for _, k := range []string{"default", "develop"} {
			for _, n := range sorted(x[k]) {
				r.put("PyPI", n, x[k][n].Version, k == "develop", at(`"`+n+`"`))
			}
		}
	case strings.HasPrefix(low, "requirements"):
		if low != "requirements.txt" {
			each(requirement, "PyPI", true)
		}
		for _, m := range reqAtLeast.FindAllStringSubmatch(text, -1) {
			r.put("PyPI", m[1], m[2], strings.Contains(low, "dev") || strings.Contains(low, "test"), at(m[0]))
		}
	case low == "pyproject.toml" && !covered("PyPI"):
		for head, body := range sections(text) {
			if head == "project" || head == "project.optional-dependencies" || head == "dependency-groups" {
				for _, l := range pyList.FindAllStringSubmatch(body, -1) {
					if head != "project" || l[1] == "dependencies" {
						for _, m := range aSpec.FindAllStringSubmatch(l[2], -1) {
							r.put("PyPI", m[1], m[2], head != "project", at(`"`+m[1]))
						}
					}
				}
			} else if strings.HasPrefix(head, "tool.poetry") && strings.HasSuffix(head, "dependencies") {
				r.toml("PyPI", head, body, at)
			}
		}
	case low == "cargo.toml" && !covered("crates.io"):
		for head, body := range sections(text) {
			if strings.HasSuffix(head, "dependencies") {
				r.toml("crates.io", head, body, at)
			}
		}
	case low == "go.mod":
		if m := goTool.FindStringSubmatch(text); m != nil {
			r.put("Bitnami", "golang", m[1], false, at(m[0]))
		}
	case low == "pom.xml":
		r.maven(folder, text, at, gives)
	case strings.Contains(low, ".gradle") || low == "libs.versions.toml":
		r.gradle(folder, text, at, gives)
	case strings.HasSuffix(low, "proj") || low == "packages.config" || low == "directory.packages.props":
		r.nuget(folder, name, text, at, gives)
	case low == ".nvmrc" || strings.HasSuffix(low, "-version"):
		runtime := strings.TrimSuffix(strings.Replace(low, "nvmrc", "node", 1)[1:], "-version")
		if m := aRuntime.FindStringSubmatch(strings.TrimSpace(text)); m != nil {
			r.put("Bitnami", runtime, m[1], false, name+":1")
		}
	}
}

func sections(text string) map[string]string {
	r, heads := map[string]string{}, tomlHead.FindAllStringSubmatchIndex(text, -1)
	for i, h := range heads {
		end := len(text)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		r[text[h[2]:h[3]]] += text[h[1]:end]
	}
	return r
}

func (r *Result) toml(ecosystem, head, body string, at func(string) string) {
	for _, m := range inToml.FindAllStringSubmatch(body, -1) {
		if m[1] != "python" {
			r.put(ecosystem, m[1], m[2]+m[3], strings.Contains(head, "dev"), at(m[0]))
		}
	}
}

func (r *Result) images(file, text string) {
	for _, m := range anImage.FindAllStringSubmatchIndex(text, -1) {
		s := containers.SoftwareOf(text[m[2]:m[3]])
		if s.Name != "" {
			p := Package{Ecosystem: s.Ecosystem, Name: s.Name, Version: s.Version, Direct: true, Site: file + ":" + lineAt(text, m[2])}
			if s.Version == "" {
				p.Range = s.Written
			}
			r.Packages = append(r.Packages, p)
		}
	}
}

var (
	anImage = regexp.MustCompile(`(?im)^\s*(?:from(?:\s+--\S+)*|(?:- )?image:)\s+["']?([\w./:@-]+)`)

	ways = []way{
		{[]string{"jsdelivr.net/npm/", "unpkg.com/", "esm.sh/", "esm.run/", "skypack.dev/", "npm:"}, regexp.MustCompile(`(?:cdn\.jsdelivr\.net/npm/|unpkg\.com/|esm\.sh/|esm\.run/|cdn\.skypack\.dev/|["']npm:)(@[\w.-]+/[\w.-]+|[\w.-]+)@v?(\d[\w.-]*)`)},
		{[]string{"/ajax/libs/"}, regexp.MustCompile(`(?:cdnjs\.cloudflare\.com|ajax\.googleapis\.com)/ajax/libs/([\w.-]+)/(\d[\w.-]*)/`)},
		{[]string{"bootstrapcdn.com/"}, regexp.MustCompile(`(?:maxcdn|stackpath|netdna)\.bootstrapcdn\.com/([\w-]+)/(\d[\w.-]*)/`)},
		{[]string{"code.jquery.com/"}, regexp.MustCompile(`code\.jquery\.com/(jquery)-(\d+\.\d+(?:\.\d+)?)`)},
	}
	copied  = regexp.MustCompile(`(?i)^(jquery|bootstrap|angular|vue|react|lodash|moment|underscore|handlebars|knockout|modernizr|axios|d3|ember|backbone|dompurify)[-.]v?(\d+\.\d+\.\d+)[\w.-]*\.js$`)
	itsHead = regexp.MustCompile(`(?i)^\s*/\*[!*\s]*(jquery|bootstrap|angularjs|vue(?:\.js)?|lodash|moment(?:\.js)?|underscore(?:\.js)?|handlebars|axios|dompurify)\b[^\n]{0,30}? v?(\d+\.\d+\.\d+)`)
)

type way struct {
	words  []string
	lookup *regexp.Regexp
}

func (r *Result) brought(root fs.FS, file string) {
	info, err := fs.Stat(root, file)
	if err != nil || info.Size() > maxFile {
		return
	}
	b, _ := fs.ReadFile(root, file)
	text := string(b)
	put := func(name, version, site string) {
		name = strings.TrimSuffix(strings.ToLower(name), ".js")
		if name == "angularjs" || name == "twitter-bootstrap" {
			name = strings.TrimPrefix(strings.TrimSuffix(name, "js"), "twitter-")
		}
		r.addPackage(Package{Ecosystem: "npm", Name: name, Version: version, Direct: true, Site: site})
	}
	if m := copied.FindStringSubmatch(path.Base(file)); m != nil {
		put(m[1], m[2], file+":1")
	} else if m := itsHead.FindStringSubmatch(text[:min(len(text), 400)]); m != nil {
		put(m[1], m[2], file+":1")
	}
	if !strings.Contains(text, "://") && !strings.Contains(text, "npm:") {
		return
	}
	for _, w := range ways {
		if !slices.ContainsFunc(w.words, func(s string) bool { return strings.Contains(text, s) }) {
			continue
		}
		for _, m := range w.lookup.FindAllStringSubmatchIndex(text, -1) {
			put(text[m[2]:m[3]], text[m[4]:m[5]], file+":"+lineAt(text, m[0]))
		}
	}
}
