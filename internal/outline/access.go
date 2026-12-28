package outline

import (
	"regexp"
	"slices"

	"hierax/internal/calls"
)

var (
	givesToken  = regexp.MustCompile(`\bJwts\s*\.\s*builder\b|\bjwt\s*\.\s*(sign|encode)\s*\(|\bJWT\s*\.\s*create\s*\(|\bsignAsync\s*\(|\bNewWithClaims\s*\(|\bWriteToken\s*\(|\bencode\s*\(\s*&\s*Header|\bnew\s+SignJWT\b`)
	checksToken = regexp.MustCompile(`\bparserBuilder\s*\(|\bJwts\s*\.\s*parser\b|\bjwt\s*\.\s*(verify|decode|Parse\w*)\s*\(|\bJWT\s*\.\s*(decode|require)\s*\(|\bverifyAsync\s*\(|\bValidateToken\w*\s*\(|\bdecode\s*::\s*<|\bjwtVerify\s*\(`)
	opens       = regexp.MustCompile(`(?i)^(permitAll|AllowAnonymous)\b`)
)

func (p *project) tokens() {
	callers, checks := map[*calls.Function][]*calls.Function{}, []*calls.Function{}
	parents := map[*calls.Function]bool{}
	for _, s := range p.files {
		for _, f := range s.fns {
			parents[f.out] = f.of != nil && len(f.of.parents) > 0
			for _, c := range f.out.CallsTo {
				callers[c.To] = append(callers[c.To], f.out)
			}
			for does, x := range map[string]*regexp.Regexp{"checks": checksToken, "gives": givesToken} {
				if m := x.FindStringIndex(s.cut(f.body.a, min(f.body.b, len(s.bare)))); m != nil && s.innermost(f.body.a+m[0]) == f {
					f.out.Token, f.out.TokenSite = does, s.site(f.body.a+m[0])
					if does == "checks" {
						checks = append(checks, f.out)
					}
				}
			}
		}
	}
	seen := map[*calls.Function]bool{}
	for todo := checks; len(todo) > 0; todo = todo[1:] {
		f := todo[0]
		if seen[f] {
			continue
		}
		seen[f] = true
		if len(callers[f]) > 0 {
			todo = append(todo, callers[f]...)
		} else if !f.Starts && parents[f] {
			f.Starts = true
			p.out.Triggers = append(p.out.Triggers, calls.Trigger{Kind: "guard", Text: f.Name, F: f})
		}
	}
}

func (w *web) open() (r []Note) {
	for _, k := range w.rule {
		if k.path != nil && opens.MatchString(k.says) && !slices.ContainsFunc(w.routes, func(x Route) bool { return k.path.MatchString(x.Path) }) {
			r = append(r, Note{Text: k.written, Site: k.site})
		}
	}
	return r
}

func (p *project) overload(f *fn, values int) *fn {
	if f.of == nil || len(f.src.parts(f.params.a)) == values {
		return f
	}
	for _, o := range p.inside[f.of.name][f.name] {
		if o.src == f.src && o.body.b > o.body.a && len(o.src.parts(o.params.a)) == values {
			return o
		}
	}
	return f
}
