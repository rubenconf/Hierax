package scripts

import (
	"regexp"
	"slices"
)

var (
	onlyReads = regexp.MustCompile(`^(getServerSession|auth|getSession|currentUser|getCurrentUser|getUser|getAuth|getToken\w*|safeGetSession|getUserSession|getUserIdentity|getAuthUserId)$`)
	turnsAway = regexp.MustCompile(`^(throw|redirect|notFound|unauthorized|forbidden|permanentRedirect)$`)
	inValue   = regexp.MustCompile(`^([=(,:?]|return|=>)$`)
	isAllowed = regexp.MustCompile(`^(is|has|can)(Auth(enticated|ori[sz]ed)|(Super)?Admin|Permission|Access|(Logged|Signed)In|Owner)$`)
	without   = regexp.MustCompile(`^(!|null|undefined|not|None)$`)
	enterName = regexp.MustCompile(`(?i)(^|[.:_-])(log_?in|sign_?in)$`)
	leadsTo   = regexp.MustCompile(`^(redirect|sendRedirect|navigateTo)$`)
	whoAsks   = regexp.MustCompile(`(?i)user|session|auth|token|account|logged|signed`)
	fromInput = regexp.MustCompile(`\b(query|body|params|searchParams)\b`)
)

func (f *source) loose(i int, body span) bool {
	if f.py || !onlyReads.MatchString(f.ts[i].t) {
		return false
	}
	names := f.keptIn(i, body)
	if len(names) == 0 {
		return false
	}
	for j := f.par[i+1] + 1; j < body.b; j++ {
		switch {
		case f.saysNo(j) || f.k(j) == 'i' && turnsAway.MatchString(f.ts[j].t):
			return false
		case f.k(j) != 'i' || !slices.Contains(names, f.ts[j].t) || f.is(j-1, "."):
		case f.is(j+1, ".") && !f.ts[j+1].maybe || f.is(j+1, "?") || f.is(j-1, "!") || f.is(j+1, "&&") || f.is(j+1, "||") || f.conditionOf(j):
			return false
		default:
			names = append(names, f.keptIn(j, body)...)
		}
	}
	return true
}

func (f *source) keptIn(i int, body span) (r []string) {
	for j := i; j > body.a && !f.is(j, ";"); j-- {
		if f.is(j, "{") && (j == 0 || !inValue.MatchString(f.ts[j-1].t)) {
			break
		}
		if f.is(j, ")") || f.is(j, "}") {
			j = f.par[j]
			continue
		}
		if !f.is(j, "=") {
			continue
		}
		if f.k(j-1) == 'i' {
			return []string{f.ts[j-1].t}
		}
		if f.is(j-1, "}") || f.is(j-1, "]") {
			for k := f.par[j-1]; k < j; k++ {
				if f.k(k) == 'i' && !f.is(k+1, ":") {
					r = append(r, f.ts[k].t)
				}
			}
		}
		return r
	}
	return nil
}

func (f *source) conditionOf(i int) bool {
	for j := f.up[i]; j > 0; j = f.up[j] {
		if f.is(j, "(") && f.is(j-1, "if") {
			return true
		}
	}
	return false
}

func (f *source) missing(i int, body span) bool {
	if f.py {
		return false
	}
	c, found := f.governs(i)
	if !found {
		return false
	}
	said := f.said(c)
	if isCheck.MatchString(said) {
		return false
	}
	if fromInput.MatchString(said) {
		return true
	}
	for j := c.a; j < c.b; j++ {
		if f.k(j) != 'i' {
			continue
		}
		for k := body.a; k < c.a; k++ {
			if f.is(k, "=") && f.is(k-1, f.ts[j].t) {
				end := k
				for end < c.a && !f.is(end, ";") && !f.is(end, "if") {
					end++
				}
				kept := f.said(span{k, end})
				return fromInput.MatchString(kept) && !isCheck.MatchString(kept)
			}
		}
	}
	return false
}

func (f *source) governs(i int) (span, bool) {
	at := i
	for f.up[at] >= 0 && !f.is(f.up[at], "{") {
		at = f.up[at]
	}
	in := f.up[at]
	for j := at - 1; j > in; j-- {
		if f.is(j, ")") && f.is(f.par[j]-1, "if") {
			return span{f.par[j] + 1, j}, true
		}
		if f.is(j, ";") || f.is(j, "}") {
			break
		}
		if f.is(j, ")") {
			j = f.par[j]
		}
	}
	if in > 0 && f.is(in-1, ")") && f.is(f.par[in-1]-1, "if") {
		return span{f.par[in-1] + 1, in - 1}, true
	}
	return span{}, false
}

func (f *source) sendsToEnter(i int) bool {
	if f.k(i) != 'i' || !f.is(i+1, "(") || !leadsTo.MatchString(f.ts[i].t) {
		return false
	}
	c, found := f.governs(i)
	if f.py {
		c, found = f.ifAbove(i)
	}
	if !found || !whoAsks.MatchString(f.said(c)) || !slices.ContainsFunc(f.ts[c.a:c.b], func(t token) bool { return without.MatchString(t.t) }) {
		return false
	}
	for j := i + 2; j < f.par[i+1]; j++ {
		if f.k(j) == 's' && (toEnter.MatchString(f.ts[j].t) || f.py && enterName.MatchString(f.ts[j].t)) {
			return true
		}
	}
	return false
}

func (f *source) denies(i int) string {
	if f.py || !f.is(i, "!") || !f.conditionOf(i) {
		return ""
	}
	if i++; f.k(i) != 'i' {
		return ""
	}
	for f.is(i+1, ".") && f.k(i+2) == 'i' {
		i += 2
	}
	if !isAllowed.MatchString(f.ts[i].t) {
		return ""
	}
	return f.ts[i].t
}

func (f *source) ifAbove(i int) (span, bool) {
	for i > 0 && !f.ts[i].first {
		i--
	}
	for j := i - 1; j >= 0; j-- {
		if !f.ts[j].first || f.ts[j].col >= f.ts[i].col {
			continue
		}
		if !f.is(j, "if") {
			return span{}, false
		}
		end := j
		for end < i && (!f.is(end, ":") || f.up[end] != f.up[j]) {
			end++
		}
		return span{j + 1, end}, true
	}
	return span{}, false
}
