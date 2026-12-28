package folders

import (
	"path"
	"regexp"
)

var (
	brought = regexp.MustCompile(`(?i)^(vendor|node_modules|venv|site-packages|__pycache__|\.git)$`)
	built   = regexp.MustCompile(`(?i)^(dist|build|out|target|cmake)$`)
	source  = regexp.MustCompile(`(^|/)(src|lib|internal|pkg)(/|$)`)
)

func Skip(folder string) bool {
	name := path.Base(folder)
	return brought.MatchString(name) || folder == "storage" || built.MatchString(name) && !InSource(folder)
}

func Brought(folder string) bool { return brought.MatchString(path.Base(folder)) }

func InSource(folder string) bool { return source.MatchString(path.Dir(folder)) }
