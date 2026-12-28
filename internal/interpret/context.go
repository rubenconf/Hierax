package interpret

import (
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"hierax/internal/secret"
)

type Known struct {
	Settled map[string]bool
	About   func(file string, line int) string
}

var (
	isGiven = regexp.MustCompile(`(\w+)\s*(?::\s*[\w<>&' ]+)?\s*(?::=|=)\s*[^=]*$`)
	aWord   = regexp.MustCompile(`[A-Za-z_]\w*`)
)

const (
	usesTold    = 3
	importsTold = 12
	useText     = 120
)

func Prepare(parts []Part, files map[string]string, k Known) {
	together(len(parts), func(i int) { parts[i].found, parts[i].looked = parts[i].look(), true })
	names := map[string][]string{}
	for i := range parts {
		p := &parts[i]
		p.settled = k.Settled
		p.imports = importsOf(files[p.File])
		for _, c := range p.candidates() {
			if n := c.name(); len(n) > 2 {
				names[n] = nil
			}
		}
	}
	for _, file := range sorted(files) {
		for i, l := range strings.Split(files[file], "\n") {
			for _, w := range aWord.FindAllString(l, -1) {
				if uses, wanted := names[w]; wanted && len(uses) < 40 && !isComment.MatchString(l) && !isImport.MatchString(l) {
					names[w] = append(uses, fmt.Sprintf("%s:%d %s", file, i+1, short(l)))
				}
			}
		}
	}
	for i := range parts {
		p := &parts[i]
		p.hints, p.unused = map[int]string{}, map[int]bool{}
		for _, c := range p.candidates() {
			h := []string{}
			if k.About != nil {
				if s := k.About(p.File, c.line); s != "" {
					h = append(h, s)
				}
			}
			if n := c.name(); len(n) > 2 {
				uses := []string{}
				for _, u := range names[n] {
					if !strings.HasPrefix(u, fmt.Sprintf("%s:%d ", p.File, c.line)) && !slices.Contains(uses, u) {
						uses = append(uses, u)
					}
				}
				if len(uses) == 0 {
					p.unused[c.line] = c.kinds[0] == "port" || c.kinds[0] == "talks"
				} else {
					h = append(h, n+" is used in: "+strings.Join(uses[:min(usesTold, len(uses))], " | "))
				}
			}
			p.hints[c.line] = strings.Join(h, ". ")
		}
	}
}

func together(n int, do func(i int)) {
	next, wait := atomic.Int64{}, sync.WaitGroup{}
	for range runtime.NumCPU() {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				do(i)
			}
		}()
	}
	wait.Wait()
}

func (c candidate) name() string {
	at := strings.Index(c.text, c.what)
	if at < 0 {
		return ""
	}
	if m := isGiven.FindStringSubmatch(c.text[:at]); m != nil && !strings.Contains(c.text[:at], "(") {
		return m[1]
	}
	return ""
}

func importsOf(text string) (r []string) {
	for l := range strings.SplitSeq(text, "\n") {
		if l = strings.TrimSpace(l); isImport.MatchString(l) && len(r) < importsTold {
			r = append(r, short(l))
		}
	}
	return r
}

func short(l string) string {
	t := []rune(secret.Mask(strings.TrimSpace(l)))
	return string(t[:min(len(t), useText)])
}

func sorted(m map[string]string) (r []string) {
	for k := range m {
		r = append(r, k)
	}
	slices.Sort(r)
	return r
}
