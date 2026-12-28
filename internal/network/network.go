package network

import (
	"cmp"
	"net"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type File struct{ Path, Text string }

type Trait struct {
	Topic string `json:"topic"`
	Says  string `json:"says"`
	Site  string `json:"site"`
	Found bool   `json:"found"`
}

type Request struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	What   string `json:"what"`
	Site   string `json:"site"`
}

type Server struct {
	File      string    `json:"file"`
	Template  string    `json:"template"`
	Address   string    `json:"address"`
	Port      string    `json:"port"`
	Encrypted bool      `json:"encrypted"`
	Requests  []Request `json:"requests"`
	Traits    []Trait   `json:"traits"`
	Visible   []string  `json:"visible"`
	Concealed []string  `json:"concealed"`
}

var (
	listens   = regexp.MustCompile(`(?i)\b(bind_to_\w*port|listen_after_bind|ListenAndServe(TLS)?|createServer|createSecureServer|HTTPServer|app\.listen|server\.listen|\.bind|\w*(?:Listener|Server)::bind|embeddedServer|uvicorn\.run|app\.run)\s*\(`)
	handles   = regexp.MustCompile(`(?i)(?:server|svr|srv|app|router|http|mux|@app|@router)\.(Get|Post|Put|Patch|Delete|HandleFunc|route)\(\s*["'\x60](?:(GET|POST|PUT|PATCH|DELETE) )?(/[^"'\x60\s]*)["'\x60]`)
	address   = regexp.MustCompile(`["'\x60](https?|wss?)://([^/"'\x60\s:]+)(?::([^/"'\x60\s?]+))?([^"'\x60\s]*)["'\x60]`)
	gap       = regexp.MustCompile(`\$?\{[^}]*\}|%[sdv]`)
	withPort  = regexp.MustCompile(`(?i)\b(?:\w*_)?port\b\s*[{=:(,]+\s*(\d[\d'_]{1,6})\b`)
	parameter = regexp.MustCompile(`[?&]([\w-]+)=$`)
	onlyHere  = regexp.MustCompile(`["'](127\.0\.0\.1|localhost|::1)["']`)
	allOf     = regexp.MustCompile(`["'](0\.0\.0\.0|::)["']`)
	isScript  = regexp.MustCompile(`\.(vue|svelte|[cm]?[jt]sx?)$`)
	commented = regexp.MustCompile(`^\s*(//|\*|/\*|#(?:\s|include))`)
)

type rule struct {
	topic      string
	lookup     *regexp.Regexp
	yes, no    string
	everywhere bool
	untold     bool
}

var rules = []rule{
	{topic: "Certificate", lookup: regexp.MustCompile(`(?i)x509write_crt|x509\.CreateCertificate|X509_sign\(|selfsigned|self[_-]signed`), everywhere: true, untold: true,
		yes: "The program creates its own certificate. No public authority vouches for it, so the browser will warn unless it is installed first."},
	{topic: "Who can enter", lookup: regexp.MustCompile(`(?i)\b(forbidden|unauthorized|StatusForbidden|StatusUnauthorized)\b|\b40[13]\b|WWW-Authenticate`),
		yes: "Rejects requests that do not meet a condition.", no: "Nothing was found that rejects anyone: whoever reaches the port could use it."},
	{topic: "Access key", lookup: regexp.MustCompile(`(?i)\b(same|constant|safe|secure|timing)\w*(key|token|secret|compare|equal)\w*\(|ConstantTimeCompare|hmac\.compare_digest|timingSafeEqual`), untold: true,
		yes: "Compares a key that the request brings."},
	{topic: "From where", lookup: regexp.MustCompile(`(?i)\w*(isPrivate|is_private|isLocal|privateAddress|allowed_?ip)\w*\s*\(.*(addr|ip|remote)|remote_?addr\w*.*(private|local)`), untold: true,
		yes: "Looks at the caller's address to decide whether to serve it."},
	{topic: "Maximum size", lookup: regexp.MustCompile(`(?i)payload_max_length|MaxBytesReader|MAX_CONTENT_LENGTH|bodyLimit|maxHttpBufferSize`),
		yes: "Limits how much each request can send.", no: "No size limit was found."},
	{topic: "Maximum time", lookup: regexp.MustCompile(`(?i)set_read_timeout|ReadTimeout|ReadHeaderTimeout|requestTimeout|setTimeout\(\d|settimeout\(`),
		yes: "Cuts off connections that take too long.", no: "No time limit was found."},
	{topic: "Browser", lookup: regexp.MustCompile(`(?i)Content-Security-Policy|X-Content-Type-Options|Strict-Transport-Security`), untold: true,
		yes: "Gives the browser instructions to limit what the page can do."},
}

func Read(files []File, ip string) (r []Server) {
	for _, a := range files {
		if path.Ext(a.Path) == ".html" || !mentions(a.Text, opening) {
			continue
		}
		ls := lines(a)
		usable := firstDoor(ls)
		if isScript.MatchString(a.Path) {
			usable = 1 + slices.IndexFunc(ls, func(l string) bool { return opens(strings.ReplaceAll(l, ".bind(", "(")) })
		}
		if usable == 0 {
			continue
		}
		s := Server{File: a.Path, Requests: []Request{}, Traits: []Trait{}}
		for i, l := range ls {
			for _, m := range handles.FindAllStringSubmatch(l, -1) {
				method := strings.ToUpper(cmp.Or(m[2], m[1]))
				if method == "HANDLEFUNC" || method == "ROUTE" {
					method = "GET"
				}
				s.Requests = append(s.Requests, Request{method, m[3], "", site(a, i+1)})
			}
		}
		neighbors := []File{a}
		for _, b := range files {
			if b.Path != a.Path && path.Dir(b.Path) == path.Dir(a.Path) {
				neighbors = append(neighbors, b)
			}
		}
		s.putAddress(a, neighbors, ls, ip)
		s.putTraits(a, neighbors, ls, usable)
		s.Visible, s.Concealed = seenBy(s.Encrypted)
		r = append(r, s)
	}
	return r
}

func mentions(text, words string) bool {
	text = strings.ToLower(text)
	for w := range strings.FieldsSeq(words) {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

func lines(a File) []string {
	ls := strings.Split(a.Text, "\n")
	for i, l := range ls {
		if t := strings.TrimLeft(l, " \t\f\r"); t != "" && strings.Contains("/*#", t[:1]) && commented.MatchString(l) {
			ls[i] = ""
		}
	}
	return ls
}

const opening = "bind listen server uvicorn app.run"

func opens(l string) bool {
	return strings.Contains(l, "(") && mentions(l, opening) && listens.MatchString(l)
}

func firstDoor(ls []string) int { return 1 + slices.IndexFunc(ls, opens) }

func first(ls []string, r *regexp.Regexp) int {
	return 1 + slices.IndexFunc(ls, r.MatchString)
}

func lastLine(ls []string, r *regexp.Regexp) int {
	for i, l := range slices.Backward(ls) {
		if r.MatchString(l) {
			return i + 1
		}
	}
	return 0
}

func site(a File, line int) string { return a.Path + ":" + strconv.Itoa(line) }

func (s *Server) putAddress(a File, neighbors []File, ls []string, ip string) {
	declared, where := "", ""
	for _, v := range neighbors {
		if v.Path != a.Path && strings.TrimSuffix(path.Base(v.Path), path.Ext(v.Path)) != strings.TrimSuffix(path.Base(a.Path), path.Ext(a.Path)) {
			continue
		}
		for i, l := range lines(v) {
			if m := withPort.FindStringSubmatch(l); m != nil && declared == "" {
				if port := strings.NewReplacer("'", "", "_", "").Replace(m[1]); len(port) > 3 || port == "80" || port == "443" {
					declared, where = port, site(v, i+1)
				}
			}
		}
	}
	sure := first(ls, regexp.MustCompile(`SSLServer|ListenAndServeTLS|createSecureServer|https\.createServer|ssl_context|SSLContext`))
	schema, host, rest, from := map[bool]string{true: "https", false: "http"}[sure > 0], "{ip}", "/", 0
	for i, l := range ls {
		if m := address.FindStringSubmatch(l); m != nil && gap.MatchString(m[2]) {
			schema, rest, from = m[1], naming(m[4]), i+1
			if m[3] != "" && !gap.MatchString(m[3]) {
				declared, where = m[3], site(a, i+1)
			}
			break
		}
	}
	if i := first(ls, onlyHere); i > 0 && from == 0 {
		host = "127.0.0.1"
	}
	s.Port = declared
	s.Encrypted = sure > 0 || schema == "https" || schema == "wss"
	s.Template = schema + "://" + host + ":" + cmp.Or(declared, "{port}") + rest
	s.Address = strings.ReplaceAll(s.Template, "{ip}", cmp.Or(ip, "{ip}"))
	if from > 0 {
		s.record("Address", "The program composes this address and gives it to the other device.", site(a, from))
	}
	if where != "" {
		s.record("Port", ""+declared+" is the one the code asks for.", where)
	}
	if i := first(ls, regexp.MustCompile(`bind_to_any_port|port\s*==\s*0`)); i > 0 {
		s.record("Another port", "If it cannot use that port, the system gives it another free one.", site(a, i))
	}
}

func naming(rest string) string {
	r := ""
	for rest != "" {
		m := gap.FindStringIndex(rest)
		if m == nil {
			return cmp.Or(r+rest, "/")
		}
		r += rest[:m[0]]
		name := "{value}"
		if p := parameter.FindStringSubmatch(r); p != nil && regexp.MustCompile(`(?i)^(k|key|token|t|secret|auth|clave|code|pin)$`).MatchString(p[1]) {
			name = "{key}"
		}
		r, rest = r+name, rest[m[1]:]
	}
	return cmp.Or(r, "/")
}

func (s *Server) record(topic, says, site string) {
	s.Traits = append(s.Traits, Trait{topic, says, site, true})
}

func (s *Server) putTraits(a File, neighbors []File, ls []string, usable int) {
	if i := first(ls, regexp.MustCompile(`SSLServer|ListenAndServeTLS|createSecureServer|https\.createServer|ssl_context|SSLContext|(https|wss)://`)); s.Encrypted {
		s.record("Encryption", "The conversation is encrypted with TLS.", site(a, i))
	} else {
		s.Traits = append(s.Traits, Trait{"Encryption", "No encryption was found: the content travels as it is.", site(a, usable), false})
	}
	switch i, j := first(ls, onlyHere), first(ls, allOf); {
	case strings.Contains(s.Template, "127.0.0.1"):
		s.record("Reach", "It can only be reached from this same computer.", site(a, i))
	case j > 0:
		s.record("Reach", "It listens on all the networks of the computer.", site(a, j))
	default:
		s.record("Reach", "Any device that reaches this computer's IP can get there, if the firewall allows it.", site(a, usable))
	}
	for _, x := range rules {
		where := ""
		for _, v := range neighbors {
			if v.Path != a.Path && !x.everywhere {
				continue
			}
			if i := lastLine(lines(v), x.lookup); i > 0 {
				where = site(v, i)
				break
			}
		}
		if where != "" {
			s.record(x.topic, x.yes, where)
		} else if !x.untold {
			s.Traits = append(s.Traits, Trait{x.topic, x.no, "", false})
		}
	}
}

func seenBy(encrypted bool) (visible, concealed []string) {
	if encrypted {
		return []string{"The IPs of both devices and the port", "When they talk, for how long and how much data goes by"},
			[]string{"The full address and its key", "What is asked and what is answered"}
	}
	return []string{"The IPs of both devices and the port", "The full address, with its keys", "Everything that is asked and answered"}, []string{}
}

func LocalIP() string {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return ""
	}
	defer c.Close()
	if ip := c.LocalAddr().(*net.UDPAddr).IP; ip.IsPrivate() {
		return ip.String()
	}
	return ""
}
