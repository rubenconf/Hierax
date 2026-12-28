package outline

import (
	"hierax/internal/tree"
	"regexp"
	"slices"
	"strings"
)

type fork struct {
	at      int
	asks    string
	clause  bool
	yes, no span
}

type answer int

const (
	never answer = iota
	perhaps
	always
	byPerson
)

var (
	isFork    = regexp.MustCompile(`^(if|unless|elsif|if_modifier|unless_modifier|conditional)$`)
	eitherWay = regexp.MustCompile(`\|\||\bor\b`)
	bothWays  = regexp.MustCompile(`&&|\band\b`)
	anOption  = regexp.MustCompile(`\bopt\w*\[:(\w+)\]\s*(==|!=)\s*:(\w+)`)
	fromBody  = regexp.MustCompile(`(?i)params\[[^\]]*\]|user[_-]?agent`)
	itsConfig = regexp.MustCompile(`(?i)setting|config|get_env|\bENV\b|\.env\b|enabled`)
	itsPerson = regexp.MustCompile(itsUser + `|\bUser\.current\b`)
	isMissing = regexp.MustCompile(`^(!|not\b|is_nil)|\.(nil|blank|none|empty)\?|==\s*(nil|false)|expired`)
	isRefused = regexp.MustCompile(`^(nil|false|\[\]|:error|\{:error)`)
)

func (p *plain) fork(n *tree.Node) {
	switch {
	case isFork.MatchString(n.Kind) && n.Get("condition") != nil:
		f := fork{at: n.A, asks: p.name(n.Get("condition")), yes: spanOf(n.Get("consequence")), no: spanOf(n.Get("alternative"))}
		if strings.HasSuffix(n.Kind, "_modifier") {
			f.yes = spanOf(n.Get("body"))
		}
		p.either(n.Kind, f)
	case n.Kind == "rescue" || n.Kind == "rescue_block":
		p.forks = append(p.forks, fork{at: n.A, yes: spanOf(n)})
	case p.ext != ".rb" && n.Kind == "call" && named(n, 1) != nil:
		p.choose(n, p.name(named(n, 1)), n.Kids[len(n.Kids)-1])
	}
}

func (p *plain) choose(n *tree.Node, asks string, block *tree.Node) {
	word, before := p.name(n.Get("target")), []string{}
	if (word == "if" || word == "unless") && block.Kind == "arguments" {
		o := p.order(n)
		p.either(word, fork{at: n.A, asks: asks, yes: o.spans["do"], no: o.spans["else"]})
		return
	}
	for _, k := range block.Kids {
		switch {
		case (word == "if" || word == "unless") && k.Kind == "else_block":
			p.either(word, fork{at: n.A, asks: asks, yes: span{block.A, k.A}, no: spanOf(k)})
			return
		case k.Kind == "stab_clause" && (word == "case" || word == "cond") && k.Get("left") != nil:
			left := p.name(k.Get("left"))
			f := fork{at: n.A, asks: left, yes: spanOf(k.Get("right")), clause: true}
			if word == "case" {
				f.asks = asks
			}
			if word == "case" && (isRefused.MatchString(left) || left[0] == '_' && !slices.ContainsFunc(before, isRefused.MatchString)) || left == "true" {
				f.yes, f.no = f.no, f.yes
			}
			if left == "true" {
				f.asks = strings.Join(before, " || ")
			}
			before = append(before, left)
			p.forks = append(p.forks, f)
		}
	}
	if word == "if" || word == "unless" {
		p.either(word, fork{at: n.A, asks: asks, yes: spanOf(block)})
	}
}

func (p *plain) either(word string, f fork) {
	if strings.HasPrefix(word, "unless") {
		f.yes, f.no = f.no, f.yes
	}
	p.forks = append(p.forks, f)
}

func spanOf(n *tree.Node) span {
	if n == nil {
		return span{}
	}
	return span{n.A, n.B}
}

func (f fork) stranger(at int, options map[string][]string) answer {
	r := holds(f.asks, options)
	if f.no.has(at) {
		return always - r
	}
	return r
}

func holds(asks string, options map[string][]string) answer {
	return joined(eitherWay.Split(asks, -1), always, func(some string) answer {
		return joined(bothWays.Split(some, -1), never, func(one string) answer { return isTrue(one, options) })
	})
}

func joined(parts []string, wins answer, ask func(string) answer) answer {
	r := always - wins
	for _, k := range parts {
		switch a := ask(k); {
		case a == wins:
			r = wins
		case a == perhaps && r != wins:
			r = perhaps
		}
	}
	return r
}

func isAbout(asks string) bool { return isCheck.MatchString(asks) || asksWho.MatchString(asks) }

func isTrue(one string, options map[string][]string) answer {
	one = fromBody.ReplaceAllString(strings.Trim(one, " ()\n\t"), "")
	if m := anOption.FindStringSubmatch(one); m != nil {
		if slices.Contains(options[m[1]], m[3]) == (m[2] == "==") {
			return perhaps
		}
		return never
	}
	switch {
	case itsConfig.MatchString(one) || !isAbout(one):
		return perhaps
	case isMissing.MatchString(one):
		return always
	}
	return never
}

func (p *project) stops(f *fn, options map[string][]string, depth int) answer {
	at := map[int]answer{}
	for _, m := range stopsIt.FindAllStringIndex(f.src.cut(f.body.a, f.body.b), -1) {
		at[f.body.a+m[0]] = always
	}
	for _, c := range f.src.callsIn(f.body) {
		if depth > 3 || f.src.innermost(c.at) != f {
			continue
		}
		for _, t := range p.called(f.src, f, c, f.src.cut(c.at, c.end)) {
			if !t.unsure && t.fn != f {
				at[c.at] = max(at[c.at], p.stops(t.fn, options, depth+1))
			}
		}
	}
	r := never
	for i, a := range at {
		if how, asked := f.reached(i, at, options); how == always && a >= always && (asked || a == byPerson) {
			r = byPerson
		} else {
			r = max(r, min(a, how))
		}
	}
	return r
}

func (f *fn) reached(at int, stops map[int]answer, options map[string][]string) (_ answer, asked bool) {
	r, open := always, true
	for _, k := range f.src.forks {
		if k.at < f.body.a || !k.yes.has(at) && !k.no.has(at) {
			continue
		}
		a := k.stranger(at, options)
		if a == never {
			return never, false
		}
		leaves := f.leaves(k, a, stops, options)
		open = open && !leaves
		asked = asked || a == always
		if a == perhaps && isTrue(anOption.FindString(k.asks), options) == perhaps && anOption.MatchString(k.asks) || leaves && (a == always && k.clause || a == perhaps && (itsConfig.MatchString(k.asks) || isAbout(k.asks))) {
			r = perhaps
		}
	}
	if !open && !asked && stops[at] < byPerson {
		return perhaps, false
	}
	return r, asked
}

func (f *fn) leaves(one fork, a answer, stops map[int]answer, options map[string][]string) bool {
	for _, k := range f.src.forks {
		if k.at != one.at {
			continue
		}
		if !k.clause && (k.yes == span{} || k.no == span{}) {
			return true
		}
		for _, b := range []span{k.yes, k.no} {
			if b != (span{}) && k.stranger(b.a, options) >= a && !stopsIn(b, stops) {
				return true
			}
		}
	}
	return false
}

func stopsIn(b span, stops map[int]answer) bool {
	for i, a := range stops {
		if a > never && b.has(i) {
			return true
		}
	}
	return false
}

func (p *project) refuses(f *fn) bool {
	return slices.ContainsFunc(f.src.callsIn(f.body), func(c call) bool {
		guards := []fork{}
		for _, k := range f.src.forks {
			if k.at >= f.body.a && (k.yes.has(c.at) || k.no.has(c.at)) {
				guards = append(guards, k)
			}
		}
		if len(guards) != 1 || eitherWay.MatchString(guards[0].asks) || bothWays.MatchString(guards[0].asks) || fromBody.MatchString(guards[0].asks) {
			return false
		}
		return slices.ContainsFunc(p.called(f.src, f, c, f.src.cut(c.at, c.end)), func(t target) bool {
			return !t.unsure && t.fn != f && itsPerson.MatchString(t.fn.src.cut(t.fn.body.a, t.fn.body.b)) && p.stops(t.fn, nil, 1) == byPerson
		})
	})
}
