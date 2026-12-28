package structure

import (
	"path"
	"regexp"
	"strings"
)

var (
	byRoute  = regexp.MustCompile(`(?m)(?:\bfrom|\bimport|\brequire\()\s*["'](\.{1,2}/[^"'\n?]+)["']`)
	imported = map[string]*regexp.Regexp{
		".java": regexp.MustCompile(`(?m)^\s*import\s+(?:static\s+)?([\w.]+)`), ".kt": regexp.MustCompile(`(?m)^\s*import\s+([\w.]+)`),
		".cs": regexp.MustCompile(`(?m)^\s*using\s+(?:static\s+)?([\w.]+)\s*;`), ".php": regexp.MustCompile(`(?m)^\s*use\s+([\w\\]+)`),
		".py": regexp.MustCompile(`(?m)^\s*from\s+([\w.]+)\s+import`), ".rs": regexp.MustCompile(`(?m)^\s*(?:pub\s+)?use\s+crate::([\w:]+)`),
		".go": regexp.MustCompile(`(?m)^\s*(?:import\s+)?(?:\w+\s+)?"([\w.-]+/[\w./-]+)"\s*$`),
		".js": byRoute, ".mjs": byRoute, ".jsx": byRoute, ".ts": byRoute, ".tsx": byRoute, ".vue": byRoute, ".svelte": byRoute,
		".h": includes, ".hpp": includes, ".cpp": includes, ".cc": includes, ".c": includes,
	}
	includes = regexp.MustCompile(`(?m)^\s*#\s*include\s*"([^"]+)"`)
	between  = regexp.MustCompile(`[.\\/:]+`)
)

type index struct {
	files   map[string]bool
	endings map[string][]string
}

func newIndex(files []File) *index {
	x := &index{map[string]bool{}, map[string][]string{}}
	for _, f := range files {
		x.files[f.Path] = true
		whole := strings.TrimSuffix(f.Path, path.Ext(f.Path))
		x.endings[lastTwo(whole)] = append(x.endings[lastTwo(whole)], f.Path)
		if folder := path.Dir(f.Path); strings.Contains(folder, "/") {
			x.endings[lastTwo(folder)+"/"] = append(x.endings[lastTwo(folder)+"/"], f.Path)
		}
	}
	return x
}

func lastTwo(p string) string {
	parts := strings.Split(p, "/")
	return strings.Join(parts[max(0, len(parts)-2):], "/")
}

func (x *index) find(from File, name string) string {
	if strings.HasPrefix(name, ".") || includes == imported[path.Ext(from.Path)] {
		to := path.Join(path.Dir(from.Path), name)
		for _, end := range []string{"", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".d.ts", ".vue", ".svelte", "/index.ts", "/index.tsx", "/index.js", "/index.jsx"} {
			if x.files[to+end] {
				return to + end
			}
		}
		if whole := strings.TrimSuffix(to, path.Ext(to)); x.files[whole+".ts"] || x.files[whole+".tsx"] {
			return whole + ".ts"
		}
		if strings.HasPrefix(name, ".") {
			return ""
		}
		name = strings.TrimSuffix(name, path.Ext(name))
	}
	parts := strings.FieldsFunc(between.ReplaceAllString(name, "/"), func(c rune) bool { return c == '/' })
	for cut := range 2 {
		if whole := strings.Join(parts[:max(0, len(parts)-cut)], "/"); strings.Contains(whole, "/") {
			if f := closest(x.endings[lastTwo(whole)], whole, false); f != "" {
				return f
			}
		}
	}
	whole := strings.Join(parts, "/")
	return closest(x.endings[lastTwo(whole)+"/"], whole, true)
}

func closest(files []string, name string, folder bool) string {
	best, points, tie := "", 0, false
	for _, f := range files {
		p := strings.TrimSuffix(f, path.Ext(f))
		if folder {
			p = path.Dir(f)
		}
		a, b, n := strings.Split(p, "/"), strings.Split(name, "/"), 0
		for n < min(len(a), len(b)) && a[len(a)-1-n] == b[len(b)-1-n] {
			n++
		}
		switch {
		case n > points:
			best, points, tie = f, n, false
		case n == points && !(folder && path.Dir(best) == path.Dir(f)):
			tie = true
		}
	}
	if tie {
		return ""
	}
	return best
}
