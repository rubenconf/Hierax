package code

import (
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	tomlPackage  = regexp.MustCompile(`(?m)^\[\[package\]\]\s*\nname = "([^"]+)"\s*\nversion = "([^"]+)"`)
	requirement  = regexp.MustCompile(`(?m)^([A-Za-z0-9._-]+)(?:\[[^\]]*\])?\s*==\s*([\w.!+-]+)`)
	goModule     = regexp.MustCompile(`(?m)^(?:require\s+|\t)([\w.~-]+\.[\w.~-]+/\S+)\s+v(\S+)(.*)$`)
	yarnPackage  = regexp.MustCompile(`(?m)^"?(@?[^@\s"]+)@[^\n]*:\n  version:? "?([^"\s]+)"?`)
	pnpmPackage  = regexp.MustCompile(`(?m)^  '?/?(@?[^@\s'()]+)@(\d[^\s'():]*)[^\n]*:\s*$`)
	cmakeSet     = regexp.MustCompile(`(?im)^\s*set\s*\(\s*(\w+)\s+"?([^\s")]+)"?`)
	cmakeDeclare = regexp.MustCompile(`(?is)(?:FetchContent_Declare|ExternalProject_Add)\s*\(([^()]*)\)`)
	cmakeRepo    = regexp.MustCompile(`(?i)GIT_REPOSITORY\s+"?([^\s"]+)`)
	cmakeTag     = regexp.MustCompile(`(?i)GIT_TAG\s+"?([^\s"]+)`)
	cmakeArchive = regexp.MustCompile(`(?i)\bfile\s*\(\s*(ARCHIVE_EXTRACT|DOWNLOAD)\b`)
	cmakeVar     = regexp.MustCompile(`\$\{(\w+)\}`)
)

var lockFiles = []struct {
	file, ecosystem string
	find            *regexp.Regexp
}{
	{"poetry.lock", "PyPI", tomlPackage}, {"uv.lock", "PyPI", tomlPackage}, {"requirements.txt", "PyPI", requirement},
	{"Cargo.lock", "crates.io", tomlPackage}, {"go.mod", "Go", goModule}, {"yarn.lock", "npm", yarnPackage}, {"pnpm-lock.yaml", "npm", pnpmPackage},
}

func (r *Result) versions(root fs.FS, folder string, gives func(string) string) {
	for _, l := range lockFiles {
		t := strings.ReplaceAll(gives(l.file), "\r", "")
		for _, m := range l.find.FindAllStringSubmatchIndex(t, -1) {
			p := Package{Ecosystem: l.ecosystem, Name: t[m[2]:m[3]], Version: t[m[4]:m[5]], Site: l.file + ":" + lineAt(t, m[2])}
			p.Direct = l.file == "requirements.txt" || l.file == "go.mod" && !strings.Contains(t[m[6]:m[7]], "// indirect")
			r.addPackage(p)
		}
	}
	if folder == "." {
		r.cmake(root, gives)
	}
}

func (r *Result) cmake(root fs.FS, gives func(string) string) {
	files := []string{"CMakeLists.txt"}
	inside, _ := fs.Glob(root, "cmake/*.cmake")
	files = append(files, inside...)
	texts, vars := map[string]string{}, map[string]string{}
	for _, f := range files {
		texts[f] = gives(f)
		for _, m := range cmakeSet.FindAllStringSubmatch(texts[f], -1) {
			vars[m[1]] = m[2]
		}
	}
	for _, f := range files {
		for _, m := range cmakeDeclare.FindAllStringSubmatchIndex(texts[f], -1) {
			inside := cmakeVar.ReplaceAllStringFunc(texts[f][m[2]:m[3]], func(v string) string { return vars[v[2:len(v)-1]] })
			repo, tag := cmakeRepo.FindStringSubmatch(inside), cmakeTag.FindStringSubmatch(inside)
			if repo == nil {
				continue
			}
			site := f + ":" + lineAt(texts[f], m[0])
			if tag == nil || !strings.ContainsAny(tag[1], "0123456789") {
				tag = []string{"", ""}
			}
			r.addPackage(Package{Ecosystem: "GIT", Name: strings.TrimSuffix(repo[1], ".git"), Version: tag[1], Direct: true, Site: site})
		}
		if i := cmakeArchive.FindStringIndex(texts[f]); i != nil {
			r.addPackage(Package{Name: strings.TrimSuffix(path.Base(f), ".cmake"), Direct: true, Site: f + ":" + lineAt(texts[f], i[0])})
		}
	}
}

func (r *Result) addPackage(p Package) {
	if !slices.ContainsFunc(r.Packages, func(x Package) bool { return x.Ecosystem == p.Ecosystem && x.Name == p.Name && x.Version == p.Version }) {
		r.Packages = append(r.Packages, p)
	}
}

func lineAt(t string, i int) string { return line(t[:i]+"\x00", "\x00") }
