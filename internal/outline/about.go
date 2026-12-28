package outline

import (
	"slices"
	"strings"
)

func (r *Reading) About(file string, line int) string {
	i := slices.IndexFunc(r.p.files, func(s *source) bool { return s.path == file })
	if i < 0 {
		return ""
	}
	s := r.p.files[i]
	if line < 1 || line > len(s.lines) {
		return ""
	}
	from := s.lines[line-1]
	f := s.innermost(s.skip(from))
	if f == nil {
		for _, x := range s.fns {
			if i := s.skip(from); (span{x.head.a, x.params.b}).has(i) && (s.line(i) >= s.line(x.at) || s.at(i, "@") || s.at(i, "[") || s.at(i, "#[")) {
				f = x
			}
		}
	}
	if f == nil {
		if t := s.typeAt(s.skip(from)); t != nil {
			return "In " + t.name
		}
		return ""
	}
	parts, callers := []string{"In " + f.out.Title()}, []string{}
	for _, x := range r.p.out.Functions {
		for _, c := range x.CallsTo {
			if c.To == f.out && !slices.Contains(callers, x.Title()) {
				callers = append(callers, x.Title())
			}
		}
	}
	if len(callers) > 0 {
		parts = append(parts, "called by "+strings.Join(callers[:min(3, len(callers))], ", "))
	} else if f.name != "main" && f.name != "Main" {
		parts = append(parts, "no call to it was found")
	}
	return strings.Join(parts, ", ")
}
