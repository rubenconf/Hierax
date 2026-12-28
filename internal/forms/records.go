package forms

import (
	"regexp"
	"slices"
	"strings"
)

var (
	namesAddress = regexp.MustCompile("[\"']?\\b(\\w+)[\"']?\\s*(?:=>|:|=)\\s*[\"'`]/")
	beforeRecord = regexp.MustCompile(`(\w+)\(\s*$|(=)\s*$`)
)

const longestRecord = 2000

func (s *sheet) recordsIn(n int) (r []called) {
	line := s.line(n)
	for _, m := range namesAddress.FindAllStringSubmatchIndex(line, -1) {
		open := s.opening(s.starts[n-1] + m[0])
		if open < 0 {
			continue
		}
		mark := ""
		if b := beforeRecord.FindStringSubmatch(s.Text[max(0, open-60):open]); b != nil {
			mark = b[1] + b[2]
		}
		c := called{from: open, mark: mark + "{", name: line[m[2]:m[3]], isRecord: true}
		c.args, c.end = s.args(open+1, false)
		r = append(r, c)
	}
	return r
}

func (s *sheet) opening(i int) int {
	depth := 0
	for from := i; i > 0 && from-i < longestRecord; {
		i--
		switch s.Text[i] {
		case ')', ']', '}':
			depth++
		case '(', '[', '{':
			if depth == 0 {
				if s.Text[i] == '(' {
					return -1
				}
				return i
			}
			depth--
		}
	}
	return -1
}

func (c called) saysVerb() bool {
	return slices.ContainsFunc(c.args, func(a stretch) bool {
		verbs := verbsIn(a.text)
		return a.key != "" && len(verbs) == 1 && strings.Contains(a.text, verbs[0])
	})
}
