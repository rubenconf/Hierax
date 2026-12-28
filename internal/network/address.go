package network

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

type place struct {
	url, host string
	scheme    string
	variable  string
	expr      string
	own       bool
	asked     bool
}

func (p place) known() bool { return p.host != "" || p.own || p.asked || p.variable != "" }

var (
	fullAddress = regexp.MustCompile("(?i)\\b(https?|wss?|ftps?|stuns?|turns?|smtps?|postgres(?:ql)?|mysql|mongodb(?:\\+srv)?|rediss?|amqps?):(?://)?((?:\\$?\\{[^{}]*\\}|[^\\s\"'\\x60<>\\\\)])+)")
	aGap        = regexp.MustCompile(`[$#]?\{+[^{}]*\}+|%[sdv]|\$\w+(?:->\w+)*`)
	lastName    = regexp.MustCompile(`(\w+)\W*$`)
	bareHost    = regexp.MustCompile(`["']((?:[a-z0-9-]+\.)+[a-z]{2,}|\d{1,3}(?:\.\d{1,3}){3}|localhost)["']`)
	fileName    = regexp.MustCompile(`(?i)\.(js|ts|json|html?|css|php|py|xml|txt|png|jpe?g|svg|go|vue)$`)
	secretName  = regexp.MustCompile(`(?i)(key|token|secret|passw(or)?d|pwd|signature|credential)`)
	longCode    = regexp.MustCompile(`^[\w-]{24,}$`)
	digit       = regexp.MustCompile(`\d`)
	ownStart    = regexp.MustCompile("^[\"'\\x60](/[^/]|/[\"'\\x60]|\\./)|^(app_url|route|url|action|reverse|asset)\\(|^new URL\\([\"']/|\\blocation\\.|import\\.meta\\.url")
	fromRequest = regexp.MustCompile(`\breq(uest)?\.(query|body|params|args|form|GET|POST|json|values|query_params)\b|\$_(GET|POST|REQUEST)\b|\$request->\w+|\brequest\(\s*["']|\bc\.(Query|Param|PostForm)\(|\br\.(FormValue|URL\.Query)\(|[sS]earchParams\.get\(`)
	envName     = regexp.MustCompile(`(?:\benv|\bgetenv|os\.getenv|os\.environ\.get|os\.Getenv)\(\s*["'](\w+)["']|(?:process\.env|import\.meta\.env)\.(\w+)|(?:process\.env|os\.environ|\$_ENV)\[["'](\w+)["']\]`)
	setting     = regexp.MustCompile(`\bconfig\(\s*["']([\w.-]+)["']`)
	method      = regexp.MustCompile(`^(ctx|\$?method|context\.\w+\(\)|["'](?i:get|post|put|patch|delete|head)["']|http\.Method\w+)$`)
	inChain     = regexp.MustCompile(`->(?:get|post|put|patch|delete|head|send|baseUrl)\(`)
	inOption    = regexp.MustCompile(`\b(?:url|uri|baseURL)["']?\s*:\s*`)
	names       = regexp.MustCompile(`(?:[A-Za-z_][\w]*(?:\.|->|::))*[A-Za-z_]\w*`)
	declares    = regexp.MustCompile(`([A-Za-z_]\w*)["'\]]*\s*(?::\s*[\w|]+\s*)?(?:=>|:=|=|:|,|\s)\s*\(?\s*[furb]{0,2}["'\x60]?$`)
	aHead       = regexp.MustCompile(`\b(fn|func|fun|function|def)\b|=>\s*\{?\s*$|^\s*(?:(?:public|private|protected|internal|static|async|override|final|virtual)\s+)+[\w<>\[\], ?.]+\(`)
	isPlain     = regexp.MustCompile(`^[$\w.:>\[\]'"-]{1,40}$`)
)

type book struct {
	lines map[string][]string
	names map[string][]targets
}

type targets struct {
	file, text string
}

func newBook(files []File) *book {
	b := &book{map[string][]string{}, map[string][]targets{}}
	for _, f := range files {
		ls := lines(f)
		b.lines[f.Path] = ls
		if !strings.Contains(f.Text, "://") && !strings.Contains(f.Text, "env") && !strings.Contains(f.Text, "ENV") {
			continue
		}
		for _, l := range ls {
			if !mayHoldAddress(l) {
				continue
			}
			at := fullAddress.FindStringIndex(l)
			if e := envName.FindStringIndex(l); e != nil && (at == nil || e[0] < at[0]) {
				at = e
			}
			if at == nil {
				continue
			}
			if m := declares.FindStringSubmatch(l[:at[0]]); m != nil {
				b.names[m[1]] = append(b.names[m[1]], targets{f.Path, l[max(0, at[0]-1):]})
			}
		}
	}
	return b
}

var schemes = regexp.MustCompile(`(?i)^(https?|wss?|ftps?|stuns?|turns?|smtps?|postgres(ql)?|mysql|mongodb|srv|rediss?|amqps?)$`)

func mayHoldAddress(l string) bool {
	if strings.Contains(l, "env") || strings.Contains(l, "ENV") {
		return true
	}
	for rest := l; ; {
		before, after, found := strings.Cut(rest, ":")
		if !found {
			return false
		}
		word := before[strings.LastIndexFunc(before, func(c rune) bool { return !unicode.IsLetter(c) })+1:]
		if len(word) > 1 && len(word) < 11 && schemes.MatchString(word) {
			return true
		}
		rest = after
	}
}

func parse(s string) (p place) {
	m := fullAddress.FindStringSubmatch(s)
	if m == nil {
		return p
	}
	scheme, rest := strings.ToLower(m[1]), strings.TrimRight(m[2], ",;.}")
	if strings.Count(m[2], "{") > strings.Count(rest, "}") {
		rest = strings.TrimRight(m[2], ",;.")
	}
	rest = strings.TrimLeft(rest, "/")
	rest = aGap.ReplaceAllStringFunc(rest, func(g string) string {
		n := "…"
		if m := lastName.FindStringSubmatch(g); m != nil && !strings.HasPrefix(g, "%") {
			n = m[1]
		}
		return "{" + n + "}"
	})
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	host, tail := rest[:end], rest[end:]
	host = host[strings.LastIndex(host, "@")+1:]
	port := ""
	if i := strings.LastIndex(host, ":"); i >= 0 {
		host, port = host[:i], host[i:]
	}
	if strings.HasSuffix(m[2], ".") && !strings.Contains(host, ".") {
		return p
	}
	solid := gap.ReplaceAllString(host, "")
	if solid == "" || solid != host && !strings.Contains(strings.Trim(solid, "."), ".") || strings.ContainsAny(solid, "%+*|()[]$^") {
		return p
	}
	p.scheme, p.host = scheme, strings.ToLower(host)
	p.url = scheme + "://" + p.host + port + withoutSecrets(tail)
	return p
}

func withoutSecrets(tail string) string {
	tail, _, _ = strings.Cut(tail, "#")
	route, query, _ := strings.Cut(tail, "?")
	parts := strings.Split(route, "/")
	for i, s := range parts {
		if longCode.MatchString(s) && digit.MatchString(s) {
			parts[i] = "…"
		}
	}
	route = strings.Join(parts, "/")
	if query == "" {
		return route
	}
	pairs := strings.Split(query, "&")
	for i, s := range pairs {
		name, value, _ := strings.Cut(s, "=")
		if value != "" && !strings.HasPrefix(value, "{") && (secretName.MatchString(name) || len(value) > 20) {
			pairs[i] = name + "=…"
		}
	}
	return route + "?" + strings.Join(pairs, "&")
}

func solidAddress(ls []string) bool {
	return slices.ContainsFunc(ls, func(l string) bool { return strings.Contains(l, "://") && parse(l).host != "" })
}

func statement(ls []string, i, from int) string {
	var b strings.Builder
	deep := strings.Count(ls[i][:from], "(") - strings.Count(ls[i][:from], ")")
	for j := i; j < min(i+7, len(ls)); j++ {
		l := ls[j]
		if j == i {
			l = l[from:]
		} else if next := strings.TrimSpace(l); deep <= 0 && next != "" && !strings.HasPrefix(next, "->") && !strings.HasPrefix(next, ".") && !strings.HasPrefix(next, "?->") && !strings.HasPrefix(next, "{") && !strings.HasSuffix(strings.TrimSpace(b.String()), "{") {
			break
		}
		b.WriteString(strings.TrimSpace(l) + " ")
		deep += strings.Count(l, "(") - strings.Count(l, ")")
		if strings.HasSuffix(strings.TrimSpace(l), ";") && deep <= 0 {
			break
		}
	}
	return b.String()
}

func argument(s string) (arg, rest string) {
	s = strings.TrimSpace(s)
	deep, quote := 0, byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
		case strings.IndexByte("([{", c) >= 0:
			deep++
		case strings.IndexByte(")]}", c) >= 0:
			if deep--; deep < 0 {
				return s[:i], ""
			}
		case (c == ',' || c == ';') && deep == 0:
			return s[:i], s[i+1:]
		}
	}
	return s, ""
}

func (b *book) whom(file string, i, from int) place {
	ls := b.lines[file]
	whole := ls[i][:from]
	for from > 0 && !strings.HasSuffix(whole, "(") && strings.Contains(whole, "(") && !strings.ContainsAny(ls[i][strings.LastIndex(whole, "(")+1:from], " ") {
		from = strings.LastIndex(whole, "(") + 1
		whole = ls[i][:from]
	}
	s := statement(ls, i, from)
	text := s
	if at := inChain.FindStringIndex(s); at != nil && strings.Contains(ls[i], "Http::") {
		text = s[at[1]:]
	}
	text = strings.TrimLeft(text, ", =>:")
	arg, rest := argument(text)
	for method.MatchString(strings.TrimSpace(arg)) && rest != "" {
		arg, rest = argument(rest)
	}
	if m := inOption.FindStringSubmatchIndex(arg); m != nil && strings.HasPrefix(arg, "{") {
		arg, _ = argument(arg[m[1]:])
	}
	if p := b.follow(file, i, arg, 4); p.known() {
		return p
	}
	for _, more := range []string{s, ls[i]} {
		if p := parse(more); p.host != "" {
			return p
		}
	}
	if m := setting.FindString(s); m != "" {
		if p := b.follow(file, i, m+")", 4); p.known() {
			return p
		}
	}
	if m := bareHost.FindStringSubmatch(s); m != nil && !fileName.MatchString(m[1]) {
		return place{host: m[1], url: m[1]}
	}
	p := place{}
	if arg = strings.TrimSpace(arg); isPlain.MatchString(arg) && names.MatchString(arg) {
		p.expr = strings.Trim(arg, `"'`)
	}
	return p
}

func (b *book) follow(file string, line int, expr string, left int) place {
	expr = strings.TrimSpace(expr)
	if expr == "" || left == 0 {
		return place{}
	}
	if ownStart.MatchString(expr) {
		return place{own: true}
	}
	p := parse(expr)
	if m := envName.FindStringSubmatch(expr); m != nil {
		p.variable = cmp.Or(m[1], m[2], m[3])
		if strings.Contains(p.variable, "PATH") && p.host == "" {
			return place{own: true}
		}
	}
	if p.host != "" || p.variable != "" {
		return p
	}
	if m := setting.FindStringSubmatch(expr); m != nil {
		return b.setting(m[1], left)
	}
	if fromRequest.MatchString(expr) {
		return place{asked: true}
	}
	outside := expr
	if q := expr[0]; q == '"' || q == '\'' {
		if !strings.HasPrefix(expr[1:], "$") && !strings.HasPrefix(expr[1:], "{") {
			return place{}
		}
	}
	for n, name := range names.FindAllString(outside, 4) {
		if n > 0 && !strings.ContainsAny(expr[:1], "\"'`fF") && !strings.Contains(expr, "+") && !strings.Contains(expr, "(") {
			break
		}
		if p := b.held(file, line, name, left-1); p.known() {
			if p.host != "" {
				p.url += ending(expr, name)
			}
			return p
		}
	}
	return place{}
}

func ending(expr, name string) string {
	_, tail, _ := strings.Cut(expr, name)
	tail = strings.TrimLeft(tail, "} +.")
	if tail != "" && strings.ContainsAny(tail[:1], "\"'`") {
		tail = tail[1:]
	}
	if i := strings.IndexAny(tail, "\"'` "); i >= 0 {
		tail = tail[:i]
	}
	if tail == "" || !strings.ContainsAny(tail[:1], "/?") {
		return ""
	}
	p := parse("https://a.b" + tail)
	return strings.TrimPrefix(p.url, "https://a.b")
}

func (b *book) held(file string, line int, name string, left int) place {
	short := name[strings.LastIndexAny(name, ".>:")+1:]
	ls := b.lines[file]
	for i := line - 1; i >= max(0, line-40); i-- {
		if !strings.Contains(ls[i], short) {
			continue
		}
		if name == short && receives(ls[i], short) {
			return place{}
		}
		_, after, ok := strings.Cut(ls[i], short)
		after = strings.TrimLeft(after, " \t")
		if t := regexp.MustCompile(`^:\s*[\w|]+\s*=`).FindString(after); t != "" {
			after = after[len(t)-1:]
		}
		if !ok || !strings.HasPrefix(after, "=") && !strings.HasPrefix(after, "??=") && !strings.HasPrefix(after, ":=") || strings.HasPrefix(after, "==") || strings.HasPrefix(after, "=>") {
			continue
		}
		value, _ := argument(statement(ls, i, len(ls[i])-len(strings.TrimLeft(after, "?:= "))))
		return b.follow(file, i, value, left)
	}
	hs := b.names[short]
	same := slices.DeleteFunc(slices.Clone(hs), func(h targets) bool { return h.file != file })
	if len(same) == 0 && b.shared(file, name, short) {
		same = hs
	}
	found := place{}
	for _, h := range same {
		p := b.follow(h.file, 0, h.text, left)
		if found.known() && (p.host != found.host || p.variable != found.variable) {
			return place{}
		}
		found = p
	}
	return found
}

func (b *book) shared(file, name, short string) bool {
	owner := strings.Trim(strings.TrimSuffix(name, short), ".->:")
	owner = owner[strings.LastIndexAny(owner, ".>:")+1:]
	imported := func(n string) bool {
		whole := regexp.MustCompile(`\b` + regexp.QuoteMeta(n) + `\b`)
		return slices.ContainsFunc(b.lines[file], func(l string) bool {
			return (imports.MatchString(l) || strings.Contains(l, "require(") || strings.HasPrefix(strings.TrimSpace(l), "}") && strings.Contains(l, " from ")) && whole.MatchString(l)
		})
	}
	if owner == "" {
		return len(short) > 3 && short == strings.ToUpper(short) || imported(short)
	}
	return owner == "window" || owner[0] >= 'A' && owner[0] <= 'Z' || imported(owner)
}

func receives(l, name string) bool {
	at := strings.Index(l, "(")
	if at < 0 || !aHead.MatchString(l) {
		return false
	}
	return regexp.MustCompile(`[(,\s&$]` + regexp.QuoteMeta(name) + `\s*[,):?]|[(,]\s*` + regexp.QuoteMeta(name) + `\s+[\w*.\[]`).MatchString(l[at:])
}

func (b *book) setting(key string, left int) place {
	parts := strings.Split(key, ".")
	unknown := place{variable: "config " + key}
	for file, ls := range b.lines {
		if !strings.EqualFold(path.Base(path.Dir(file)), "config") || path.Base(file) != parts[0]+".php" {
			continue
		}
		from, to := 0, len(ls)
		for n, part := range parts[1:] {
			at := -1
			for i, deep := from, 0; i < to; i++ {
				if deep <= 1 && regexp.MustCompile(`^\s*["']`+regexp.QuoteMeta(part)+`["']\s*=>`).MatchString(ls[i]) {
					at = i
					break
				}
				deep += strings.Count(ls[i], "[") - strings.Count(ls[i], "]")
			}
			if at < 0 {
				return unknown
			}
			if n == len(parts)-2 {
				_, value, _ := strings.Cut(ls[at], "=>")
				value, _ = argument(value)
				if p := b.follow(file, at, value, left-1); p.known() {
					return p
				}
				return unknown
			}
			from, to = at+1, closes(ls, at)
		}
	}
	return unknown
}

func closes(ls []string, i int) int {
	deep := 0
	for j := i; j < len(ls); j++ {
		if deep += strings.Count(ls[j], "[") - strings.Count(ls[j], "]"); deep <= 0 {
			return j
		}
	}
	return len(ls)
}
