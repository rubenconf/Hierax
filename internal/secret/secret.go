package secret

import (
	"bytes"
	"regexp"
	"strings"
)

var line = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=`)

func Names(contents []byte) []string {
	defer clear(contents)
	var names []string
	visited := map[string]bool{}
	quoteChar := byte(0)
	for _, l := range bytes.Split(contents, []byte("\n")) {
		if quoteChar != 0 {
			if bytes.IndexByte(l, quoteChar) >= 0 {
				quoteChar = 0
			}
			continue
		}
		m := line.FindSubmatchIndex(l)
		if m == nil {
			continue
		}
		if n := string(l[m[2]:m[3]]); !visited[n] {
			visited[n] = true
			names = append(names, n)
		}
		val := bytes.TrimSpace(l[m[1]:])
		if len(val) > 0 && (val[0] == '"' || val[0] == '\'') && bytes.IndexByte(val[1:], val[0]) < 0 {
			quoteChar = val[0]
		}
	}
	return names
}

const masked = "«hidden»"

var (
	withName    = regexp.MustCompile(`(?i)([\w-]*(?:passw|pwd|secret|token|api_?-?key|private_?key|access_?key|clave|credential|dsn)[\w-]*["'\x60]?\s*(?:=>|:=|[:=,({])\s*)("[^"]+"|'[^']+'|\x60[^\x60]+\x60)`)
	inURL       = regexp.MustCompile(`(://)[^/\s"'@]+@`)
	bearer      = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[\w.~+/=-]{8,}`)
	longOne     = regexp.MustCompile(`[\w+/=-]{24,}`)
	madeOfWords = regexp.MustCompile(`^[a-z]{2,15}(_([a-z]{1,15}|[0-9]{1,4}))+$`)
	merge       = []*regexp.Regexp{regexp.MustCompile(`[0-9]`), regexp.MustCompile(`[A-Za-z]`)}
)

func Mask(line string) string {
	line = withName.ReplaceAllString(line, "${1}"+masked)
	line = inURL.ReplaceAllString(line, "${1}"+masked+"@")
	line = bearer.ReplaceAllString(line, "${1} "+masked)
	return longOne.ReplaceAllStringFunc(line, func(s string) string {
		constant := strings.Contains(s, "_") && strings.ToUpper(s) == s
		if madeOfWords.MatchString(s) {
			return s
		}
		if merge[0].MatchString(s) && merge[1].MatchString(s) && !constant {
			return masked
		}
		return s
	})
}
