package rules

import (
	"regexp"
	"strings"
)

var tag = regexp.MustCompile(`^\$\w*\$`)

type kind int

const (
	none kind = iota
	comment
	literal
	name
)

func blank(s string, kinds ...kind) string {
	b := []byte(s)
	for i := 0; i < len(s); {
		k, end := stretch(s, i)
		for _, x := range kinds {
			for j := i; x == k && j < end; j++ {
				if b[j] != '\n' {
					b[j] = ' '
				}
			}
		}
		i = end
	}
	return string(b)
}

func stretch(s string, i int) (kind, int) {
	until := func(from int, mark string) int {
		if j := strings.Index(s[min(from, len(s)):], mark); j >= 0 {
			return from + j + len(mark)
		}
		return len(s)
	}
	switch rest := s[i:]; {
	case strings.HasPrefix(rest, "--"):
		return comment, until(i, "\n")
	case strings.HasPrefix(rest, "/*"):
		return comment, until(i+2, "*/")
	case rest[0] == '\'':
		return literal, until(i+1, "'")
	case rest[0] == '"':
		return name, until(i+1, `"`)
	case tag.MatchString(rest):
		t := tag.FindString(rest)
		return literal, until(i+len(t), t)
	}
	return none, i + 1
}
