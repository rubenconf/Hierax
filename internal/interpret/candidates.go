package interpret

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type candidate struct {
	what, text string
	line       int
	kinds      []string
}

var (
	literal    = regexp.MustCompile("\"([^\"\\\\]{1,160})\"|'([^'\\\\]{1,160})'|\\x60([^\\x60]{1,160})\\x60")
	withPort   = regexp.MustCompile(`^[\w.*:\[\]-]*:(\d{2,5})$`)
	hasURL     = regexp.MustCompile(`^(https?|wss?|ftps?|amqps?|mongodb(\+srv)?|postgres(ql)?|mysql|rediss?)://`)
	aNumber    = regexp.MustCompile(`\b\d{2,5}\b`)
	aRoute     = regexp.MustCompile(`^/[\w{}:$<>*./-]*$`)
	aFile      = regexp.MustCompile(`^[\w.~{}$-]*[/\\][\w.{}$/\\ -]*$|^[\w-]+\.(db|sqlite3?|json|ya?ml|toml|begin|conf|cfg|env|log|txt|csv|xml|pem|key|crt)$`)
	aName      = regexp.MustCompile(`^[A-Za-z_][\w.-]*$`)
	inSQL      = regexp.MustCompile(`(?i)\b(?:from|into|update|join|table)\s+["\x60\[]?(\w+)`)
	isSQL      = regexp.MustCompile(`(?i)\b(select\s.*\sfrom|insert\s+into|update\s+\S+\s+set|delete\s+from|(create|drop|alter)\s+table)\b`)
	listening  = regexp.MustCompile(`(?i)port|bind|listen|serve`)
	launching  = regexp.MustCompile(`(?i)(?:^|\W|_)(?:exec\w*|command|process\w*|spawn\w*|system|popen)\b`)
	storing    = regexp.MustCompile(`(?i)(?:^|\W)(?:table|entity|collection|document)(?:_?name)?$`)
	guarding   = regexp.MustCompile(`@?\b(?i:\w*(?:pre_?authorize|authoriz|authenticat|require_?(?:auth|role|login|user)|has_?(?:any_?)?(?:role|authority|permission)|is_?admin|roles_?allowed|permission|guard|secured)\w*)\b(?:\(\s*["'][^"')]*["']\s*\))?`)
	notGuard   = regexp.MustCompile(`(?i)^(get|set|new|from|to|with|handle|on)|invalid|unauthori|forbidden|exception|error|token|details|entry|principal|service|config`)
	isDeclared = regexp.MustCompile(`^\s*(?:(?:pub|public|private|protected|internal|static|async|open|override|suspend|abstract|final)\b[^=]*?\s)?(?:fn|func|fun|class|interface|struct|enum|trait|record|object)\s|^\s*(?:public|private|protected|internal)\s[\w<>\[\], ?]+\(`)
	verb       = regexp.MustCompile(`(?i)(?:\b|_|@|Map)(get|post|put|patch|delete)(?:mapping|async)?\b`)
	inImport   = regexp.MustCompile(`^\s*(?:[\w.]+\s+)?"[\w./-]+"\s*$`)
	mime       = regexp.MustCompile(`^(application|text|image|audio|video|multipart|font)/`)
	listensAt  = regexp.MustCompile(`^https?://(?:0\.0\.0\.0|\*|\+|\[::\]):(\d{2,5})/?$`)
	callFor    = regexp.MustCompile(`([\w.:]+)\s*[(\[][^()"'\x60]*$`)
	withFiles  = regexp.MustCompile(`(?i)file|read|write|open|folder|dir|path\.|save|load`)
	isImport   = regexp.MustCompile(`^\s*(import|use|using|package|#include|from|require|mod|namespace)\b`)
)

func (p Part) candidates() []candidate {
	if !p.looked {
		p.found = p.look()
	}
	return slices.DeleteFunc(slices.Clone(p.found), func(c candidate) bool {
		return p.unused[c.line] || slices.ContainsFunc(c.kinds, func(k string) bool { return p.settled[fmt.Sprintf("%s %s:%d", k, p.File, c.line)] })
	})
}

func (p Part) look() (r []candidate) {
	for i, l := range p.Lines {
		if isComment.MatchString(l) || isImport.MatchString(l) || inImport.MatchString(l) && strings.HasSuffix(p.File, ".go") {
			continue
		}
		add := func(what string, kinds ...string) {
			if !slices.ContainsFunc(r, func(c candidate) bool { return c.line == p.First+i && c.what == what }) {
				r = append(r, candidate{what, l, p.First + i, kinds})
			}
		}
		for _, at := range literal.FindAllStringIndex(l, -1) {
			s, given := strings.TrimSpace(l[at[0]+1:at[1]-1]), ""
			if m := callFor.FindStringSubmatch(l[:at[0]]); m != nil {
				given = m[1]
			}
			port := withPort.FindStringSubmatch(s)
			if port == nil {
				port = listensAt.FindStringSubmatch(s)
			}
			switch {
			case mime.MatchString(s) || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "@"):
			case port != nil:
				add(port[1], "port")
			case hasURL.MatchString(s):
				add(s, "talks")
			case isSQL.MatchString(s):
				for _, t := range inSQL.FindAllStringSubmatch(s, -1) {
					add(t[1], "table")
				}
			case s == "/" && !verb.MatchString(given):
			case aRoute.MatchString(s):
				if m := verb.FindStringSubmatch(given); m != nil {
					add(strings.ToUpper(m[1])+" "+s, "request")
				} else if withFiles.MatchString(given) {
					add(s, "file")
				} else {
					if m := verb.FindStringSubmatch(l[at[1]:]); m != nil {
						s = strings.ToUpper(m[1]) + " " + s
					}
					add(s, "request", "file")
				}
			case launching.MatchString(given) && !strings.Contains(s, " "):
				add(s, "runs", "file")
			case aFile.MatchString(s):
				add(s, "file")
			case storing.MatchString(given) && aName.MatchString(s):
				add(s, "table")
			}
		}
		if listening.MatchString(l) {
			for _, n := range aNumber.FindAllString(literal.ReplaceAllString(l, ""), -1) {
				add(n, "port")
			}
		}
		for _, at := range guarding.FindAllStringIndex(l, -1) {
			g, called := l[at[0]:at[1]], strings.HasPrefix(l[at[1]:], "(") || at[0] > 0 && l[at[0]-1] == '['
			if (called || strings.HasPrefix(g, "@") || strings.HasSuffix(g, ")")) && !notGuard.MatchString(g) && !isDeclared.MatchString(l) {
				add(g, "access")
			}
		}
	}
	return r
}

var asks = map[string]string{
	"port": "a port this program listens on", "request": "a route this program answers", "access": "a check of who can use something",
	"talks": "an address this program calls", "table": "a database table it uses", "file": "a file or folder it reads or writes", "runs": "another program it launches",
}

func (c candidate) question(n int, hint string) string {
	options := []string{}
	for _, k := range c.kinds {
		options = append(options, k+" ("+asks[k]+")")
	}
	if hint != "" {
		hint = "   " + hint + "\n"
	}
	return fmt.Sprintf("%d. line %d: %s → %s, or none\n%s", n, c.line, c.what, strings.Join(options, ", "), hint)
}
