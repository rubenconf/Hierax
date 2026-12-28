package scripts

import "slices"

func (a *asker) lastSet(name string, use int) (set int, isParameter bool) {
	f := a.f
	if f.py {
		return a.lastSetInPython(name, use)
	}
	for level := f.up[use]; ; level = f.up[level] {
		found := -1
		for _, s := range a.sets[name] {
			if f.up[s] == level && !f.is(s-1, ".") && (s < use || found < 0) {
				found = s
			}
		}
		if found >= 0 {
			return found, false
		}
		if level < 0 {
			return -1, false
		}
		if f.is(level, "{") && slices.Contains(f.parametersBefore(level), name) {
			return -1, true
		}
	}
}

func (f *source) parametersBefore(body int) (names []string) {
	for i := body - 1; i >= 0 && i > body-12; i-- {
		if f.is(i, "=>") && f.k(i-1) == 'i' {
			return []string{f.ts[i-1].t}
		}
		if !f.is(i, ")") {
			continue
		}
		open := i - 1
		for open >= 0 && f.par[open] != i {
			open--
		}
		for j := open + 1; open >= 0 && j < i; j++ {
			if f.k(j) == 'i' && !f.is(j-1, ":") && !f.is(j-1, ".") && !f.is(j-1, "=") {
				names = append(names, f.ts[j].t)
			}
		}
		return names
	}
	return nil
}

func (a *asker) lastSetInPython(name string, use int) (set int, isParameter bool) {
	f, top := a.f, -1
	def := use
	for def >= 0 && !(f.is(def, "def") && f.ts[def].col < f.ts[use].col) {
		def--
	}
	set = -1
	for _, s := range a.sets[name] {
		switch {
		case f.is(s-1, ".") || f.up[s] >= 0:
		case s > def && s < use && def >= 0:
			set = s
		case f.ts[s].col == 0:
			top = s
		}
	}
	if set >= 0 || def < 0 {
		return max(set, top), false
	}
	for j := def + 3; f.is(def+2, "(") && j < f.par[def+2]; j++ {
		if f.is(j, name) && !f.is(j-1, ":") {
			return -1, true
		}
	}
	return top, false
}

func (a *asker) memberSet(name string) int {
	for _, s := range a.sets[name] {
		if a.f.is(s-1, ".") || !a.f.is(s-1, "const") && !a.f.is(s-1, "let") && !a.f.is(s-1, "var") {
			return s
		}
	}
	return -1
}
