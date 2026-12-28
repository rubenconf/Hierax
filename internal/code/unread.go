package code

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"hierax/internal/interpret"
	"hierax/internal/network"
)

var isMade = regexp.MustCompile(`(?i)(^|/)(migrations?|generated)/|\.(designer|g)\.cs$|\.g\.dart$|\.pb\.go$`)

var itsTests = regexp.MustCompile(`#\[cfg\(test\)\]\s*(?:pub\s+)?mod\s`)

func (r *Result) leaveUnread(files []generalFile) {
	deep := []string{"HTML"}
	if r.Desktop && !r.Followed {
		deep = append(deep, "C", "C++")
	}
	if r.scripted {
		deep = append(deep, "JavaScript", "TypeScript", "Vue", "Svelte", "Python")
	}
	texts, made := map[string]string{}, 0
	for _, f := range files {
		if isMade.MatchString(f.route) {
			made++
			continue
		}
		l := languages[strings.ToLower(path.Ext(f.route))]
		if slices.Contains(deep, l) {
			continue
		}
		text := f.text
		if at := itsTests.FindStringIndex(text); l == "Rust" && at != nil {
			text = text[:at[0]]
		}
		texts[f.route] = text
		if !slices.Contains(r.InPart, l) {
			r.InPart = append(r.InPart, l)
		}
	}
	slices.Sort(r.InPart)
	if made > 0 {
		r.Notices = append(r.Notices, fmt.Sprintf("%d files of migrations or generated code are not offered to be interpreted.", made))
	}
	settled := r.settled()
	r.unread = sync.OnceValue(func() []interpret.Part {
		parts := slices.DeleteFunc(slices.Clone(r.loose), func(p interpret.Part) bool { return texts[p.File] != "" })
		parts = append(interpret.Split(texts), parts...)
		for _, f := range files {
			texts[f.route] = f.text
		}
		interpret.Prepare(parts, texts, interpret.Known{Settled: settled, About: r.about})
		return parts
	})
	if len(r.InPart) > 0 {
		r.Notices = append(r.Notices, strings.Join(r.InPart, ", ")+": read only in part. What is not on the map may still be in the code.")
	}
}

func (r *Result) Unread() []interpret.Part {
	if r.unread == nil {
		return r.loose
	}
	return r.unread()
}

const aroundLoose = 12

func (r *Result) leaveLoose(files []network.File) {
	for _, u := range r.Reach.Loose {
		file, _, _ := strings.Cut(u.Site, ":")
		i := slices.IndexFunc(files, func(f network.File) bool { return f.Path == file })
		if i < 0 {
			continue
		}
		for _, p := range interpret.Split(map[string]string{file: files[i].Text}) {
			at := number(u.Site) - p.First
			if at < 0 || at >= len(p.Lines) {
				continue
			}
			from, to := max(0, at-aroundLoose), min(len(p.Lines), at+aroundLoose+1)
			r.loose = append(r.loose, interpret.Part{File: file, First: p.First + from, Lines: p.Lines[from:to]})
		}
	}
}

func number(site string) int {
	_, n, _ := strings.Cut(site, ":")
	i, _ := strconv.Atoi(n)
	return i
}
