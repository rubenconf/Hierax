package schema

import (
	"regexp"
	"slices"
	"strings"
)

const EveryColumn = "every column"

var (
	fromTable = regexp.MustCompile("(?i)\\b(?:from|join)\\s+[`\"\\[]?(\\d*[A-Za-z_][\\w.]*)[`\"\\]]?")
	thenAlias = regexp.MustCompile(`(?i)^\s+(?:as\s+)?([A-Za-z_]\w*)`)
	aColumn   = regexp.MustCompile(`^(?:([\w.]+)\.)?(\w+|\*)$`)
	itsAlias  = regexp.MustCompile(`(?i)\s+(?:as\s+)?\w+$`)
	notAlias  = regexp.MustCompile(`(?i)^(where|on|inner|left|right|full|cross|natural|join|using|order|group|having|limit|offset|union|for|window)$`)
	startsAs  = regexp.MustCompile(`(?i)^[\s(]*select\s+(?:distinct\s+|all\s+)?`)
)

func Selected(sql string) map[string][]string {
	start := startsAs.FindStringIndex(sql)
	if start == nil {
		return nil
	}
	list, rest := untilFrom(sql[start[1]:])
	named, aliases, only, tables := map[string]string{}, map[string]string{}, "", []string{}
	for _, m := range fromTable.FindAllStringSubmatchIndex(rest, -1) {
		t := rest[m[2]:m[3]]
		tables, named[strings.ToLower(t)] = append(tables, t), t
		if a := thenAlias.FindStringSubmatch(rest[m[1]:]); a != nil && !notAlias.MatchString(a[1]) {
			named[strings.ToLower(a[1])], aliases[strings.ToLower(a[1])] = t, t
		}
	}
	if len(tables) == 1 {
		only = tables[0]
	}
	r := map[string][]string{}
	for _, x := range list {
		x = strings.NewReplacer("`", "", `"`, "", "[", "", "]", "").Replace(strings.TrimSpace(x))
		m := aColumn.FindStringSubmatch(itsAlias.ReplaceAllString(x, ""))
		if m == nil {
			continue
		}
		if m[2] == "*" {
			m[2] = EveryColumn
		}
		if row := aliases[strings.ToLower(m[2])]; m[1] == "" && row != "" {
			m[1], m[2] = row, EveryColumn
		}
		of := only
		if m[1] != "" {
			of = named[strings.ToLower(m[1])]
		} else if m[2] == EveryColumn {
			for _, t := range tables {
				r[t] = WithColumns(r[t], m[2])
			}
			continue
		}
		if of != "" {
			r[of] = WithColumns(r[of], m[2])
		}
	}
	return r
}

func WithColumns(have []string, more ...string) []string {
	r := slices.Clone(have)
	for _, c := range more {
		if c == EveryColumn {
			return []string{c}
		}
		if !slices.Contains(r, c) && !slices.Contains(r, EveryColumn) {
			r = append(r, c)
		}
	}
	return r
}

func untilFrom(s string) (list []string, rest string) {
	depth, last := 0, 0
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '(':
			depth++
		case s[i] == ')':
			depth--
		case depth == 0 && s[i] == ',':
			list, last = append(list, s[last:i]), i+1
		case depth == 0 && i > 0 && len(s) > i+4 && strings.EqualFold(s[i:i+4], "from") && isSpace(s[i-1]) && isSpace(s[i+4]):
			return append(list, s[last:i]), s[i:]
		}
	}
	return nil, ""
}

func isSpace(c byte) bool { return strings.IndexByte(" \t\r\n", c) >= 0 }
