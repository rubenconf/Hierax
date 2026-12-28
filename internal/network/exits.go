package network

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"
)

type Exit struct {
	Name     string   `json:"name"`
	Host     string   `json:"host"`
	Zone     string   `json:"zone"`
	Variable string   `json:"variable"`
	From     string   `json:"from"`
	How      string   `json:"how"`
	URLs     []Target `json:"urls"`
	Sites    []string `json:"sites"`
	Guessed  bool     `json:"guessed"`
	Asks     []Ask    `json:"asks"`
}

type Ask struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Site   string `json:"site"`
	Sends  string `json:"sends"`
	Keys   string `json:"keys"`
}

type Target struct {
	URL  string `json:"url"`
	Site string `json:"site"`
}

func (e Exit) called() string {
	switch {
	case e.How == "database":
		return "Database" + map[bool]string{true: " · " + cmp.Or(e.Variable, e.Host)}[e.Variable+e.Host != ""]
	case e.How == "mail" && e.Host == "":
		return "Mail server"
	}
	return cmp.Or(e.Host, e.Variable, "Decided at run time")
}

func (e Exit) Quiet() bool { return e.Zone == "nobody" || e.Zone == "own" }

type talker struct {
	how    string
	lookup *regexp.Regexp
	words  string
	sure   bool
	web    bool
}

const verbs = `(?i:get|post|put|patch|delete|head|request)`

var talkers = []talker{
	{how: "request", lookup: regexp.MustCompile("(?:^|[^.\\w$>]|\\b(?:window|globalThis|self)\\.)fetch\\(\\s*(?:[^)\\s]|$)|\\baxios(\\.\\w+)?\\(|\\.open\\(\\s*[\"'](?:GET|POST|PUT|PATCH|DELETE)[\"']|new EventSource\\(|sendBeacon\\(|\\$\\.(ajax|get|post|getJSON)\\("), web: true, words: `fetch( axios .open( EventSource( sendBeacon( $.`},
	{how: "open conversation", lookup: regexp.MustCompile(`new WebSocket\(|websocket\.(create_connection|connect)|websockets\.connect`), words: `WebSocket( websocket`},
	{how: "direct connection between browsers", lookup: regexp.MustCompile(`RTCPeerConnection\(|["'](stun|turns?):`), words: `RTCPeerConnection( stun: turn: turns:`},
	{how: "request", lookup: regexp.MustCompile(`httplib::(SSL)?Client\b|CURLOPT_URL|curl_init\(\s*[^)\s]|\bHttp::(\w+)\(|new Guzzle\w*\(|file_get_contents\(\s*["']https?:|\b(requests|curl)\.(get|post|put|patch|delete|head|request)\(|urllib\.request\.(urlopen|Request)\(|\burlopen\(|\bhttpx\.(get|post|put|patch|delete|head|request|stream)\(|\bhttp\.(Get|Post|NewRequest\w*)\(|reqwest::(get|blocking::get)\(|QNetworkRequest|WinHttpConnect|InternetOpenUrl|\bgot(\.\w+)?\(\s*["']|juce::URL\s*[({]`), words: `httplib:: CURLOPT_URL curl_init( Http:: Guzzle file_get_contents( requests. curl. urllib urlopen( httpx. http. reqwest:: QNetworkRequest WinHttpConnect InternetOpenUrl got( got. juce::URL`},
	{how: "request", lookup: regexp.MustCompile("(?:\\.|->)" + verbs + "\\(\\s*(?:[\"']" + verbs + "[\"']\\s*,\\s*)?[\"'\\x60]https?://"), words: `://`},
	{how: "request", lookup: regexp.MustCompile(`function resolveBaseUrl\(|(?i)\bbase_?ur[il]\b["']?\s*(=>|[:=(])`), words: `aseUrl aseURL ase_ur ASE_UR`, sure: true, web: true},
	{how: "request", lookup: regexp.MustCompile(`(?:\b(?:self|this|client|http|api)|\$this|\$\w*(?:client|http))(?:(?:\.|->)\w+)?(?:\.|->)` + verbs + `\(`), words: `.get( .post( .put( .patch( .delete( .request( ->get( ->post( ->put( ->patch( ->delete( ->request(`, sure: true},
	{how: "request", lookup: regexp.MustCompile(`\b[cC]lient(?:\(\))?\.(?:execute\(|` + verbs + `\(.*\)\.send\(\))|\b\w*[cC]lient\.Do\(|\bhttp\.(?:DefaultClient\.\w+|PostForm|Head)\(`), words: `lient. lient(). http.`},
	{how: "request", lookup: regexp.MustCompile(`new RestTemplate\(|\bWebClient\.(?:create|builder)\(|\bHttpClient\.(?:newHttpClient|newBuilder)\(|\.newCall\(|\bRetrofit\.Builder\(|@FeignClient|\(HttpURLConnection\)`), words: `RestTemplate( WebClient. HttpClient. .newCall( Retrofit. @FeignClient HttpURLConnection`},
	{how: "request", lookup: regexp.MustCompile(`(?i:\b\w*client)\.(?:Get|Post|Put|Patch|Delete|Send)(?:String|Stream|ByteArray|FromJson|AsJson)?Async\(|\bURLSession\.shared\.|\bhttp\.(?:get|post|put|delete)\(\s*Uri`), words: `Async( URLSession. Uri`},
	{how: "database", lookup: regexp.MustCompile(`\bsql\.Open\(|\bgorm\.Open\(|\bPgConnection::establish\(|\b(?:Pg|MySql)Pool(?:Options)?::\w+\(|\bDriverManager\.getConnection\(|\.Use(?:Npgsql|SqlServer|MySql)\(`), words: `sql.Open( gorm.Open( PgConnection:: Pool:: PoolOptions:: DriverManager. .UseNpgsql( .UseSqlServer( .UseMySql(`},
	{how: "mail", lookup: regexp.MustCompile(`\b(?:Async)?SmtpTransport(?:::<\w+>)?::\w+\(|\bsmtp\.(?:SendMail|Dial|NewClient)\(|\bgomail\.NewDialer\(|new SmtpClient\(`), words: `SmtpTransport smtp. gomail. SmtpClient(`},
	{how: "connection", lookup: regexp.MustCompile(`net\.(Dial\w*|createConnection|connect)\(|socket\.create_connection\(|fsockopen\(|stream_socket_client\(|(::|[=(!&|]\s*)connect\(\s*\w*(sock|fd)\w*\s*,`), words: `net. create_connection( fsockopen( stream_socket_client( connect(`},
	{how: "database", lookup: regexp.MustCompile(`new PDO\(|\bmysqli_connect\(|new mysqli\(|\bcreatePool\(|new Pool\(|new PrismaClient\(|psycopg2?\.connect\(|new MongoClient\(|\bMongoClient\(|mongoose\.connect\(|new Redis\(|\bredis\.Redis\(|redis\.from_url\(|\bcreate_(async_)?engine\(|["'](host|HOST)["']\s*(=>|:)\s*(env|getenv|os\.getenv|os\.environ\.get)\(\s*["']\w*(DB|REDIS|DATABASE|MONGO)\w*|\burl\s*=\s*env\(\s*"`), words: `PDO( mysqli createPool( Pool( PrismaClient( psycopg MongoClient( mongoose.connect( edis engine( host HOST env(`},
	{how: "mail", lookup: regexp.MustCompile(`\bMail::(to|send|raw|queue)\(|smtplib\.SMTP\w*\(|nodemailer\.createTransport\(|new PHPMailer|\bmail\(\s*\$`), words: `Mail:: smtplib nodemailer PHPMailer mail(`},
	{how: "what the page loads", lookup: regexp.MustCompile(`(?i)<(script|link|img|iframe|video|audio|source)\b[^>]*\b(src|href)\s*=\s*["']https?://|@import\s+(url\()?["']https?://`), words: `://`},
	{how: "opens the browser", lookup: regexp.MustCompile(`launchInDefaultBrowser\(|ShellExecute\w*\([^)]*https?:|webbrowser\.open\(|window\.open\(\s*["']https?:`), words: `launchInDefaultBrowser( ShellExecute webbrowser window.open(`},
}

var (
	noPage   = regexp.MustCompile(`\.(go|rs|cs|java|kt|swift|dart)$`)
	codeFile = regexp.MustCompile(`(?i)\.(md|txt|json|lock|yml|yaml|svg|css\.map)$`)
	sends    = regexp.MustCompile(`\b(send|sendto|write|WSASend)\s*\(`)
	notInUse = regexp.MustCompile(`(^|/)(e2e|cypress|__mocks__)/|(playwright|cypress|vitest|jest)[\w.-]*config`)
	imports  = regexp.MustCompile(`^\s*(import|use|from|export\s+[{*])\s`)
	defines  = regexp.MustCompile(`\bfunction\s+fetch\(|\basync\s+fetch\(|\b(def|func)\s`)
	pageFile = regexp.MustCompile(`(?i)\.(html?|vue|svelte|[jt]sx?|mjs|php|twig)$`)
)

func (t talker) near(text string) bool {
	for w := range strings.FieldsSeq(t.words) {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

func talks(files []File) *Reach {
	r := &Reach{Doors: []Door{}, Exits: []Exit{}, Loose: []Target{}, Issues: []Issue{}}
	files = slices.DeleteFunc(slices.Clone(files), func(f File) bool { return codeFile.MatchString(f.Path) || notInUse.MatchString(f.Path) })
	b := newBook(files)
	for _, f := range files {
		able := slices.DeleteFunc(slices.Clone(talkers), func(t talker) bool { return !t.near(f.Text) || t.web && noPage.MatchString(f.Path) })
		if len(able) == 0 {
			continue
		}
		ls := b.lines[f.Path]
		for i, l := range ls {
			if imports.MatchString(l) {
				continue
			}
			for _, t := range able {
				if !t.near(l) || !t.lookup.MatchString(l) || t.how == "request" && defines.MatchString(l) && !strings.Contains(l, "resolveBaseUrl") {
					continue
				}
				if t.how == "database" && strings.Contains(strings.ToLower(l), "sqlite") {
					continue
				}
				where := site(f, i+1)
				p := b.whom(f.Path, i, t.lookup.FindStringIndex(l)[1])
				if p.own {
					break
				}
				if t.sure && p.host == "" && (p.variable == "" || !strings.Contains(strings.ToLower(l), "base")) {
					continue
				}
				p.asked = p.asked && t.how != "database" && t.how != "mail"
				if m := envName.FindStringSubmatch(l); t.how == "database" && m != nil {
					p.variable = cmp.Or(p.variable, m[1], m[2], m[3])
				}
				if t.how == "mail" || t.how == "database" {
					p.expr = ""
				}
				e := Exit{Host: p.host, Zone: zoneOf(p.host), Variable: p.variable, How: t.how, URLs: []Target{}, Sites: []string{where}}
				if p.url != "" {
					e.URLs = append(e.URLs, Target{p.url, where})
					if e.How == "request" && !isBase.MatchString(l) {
						e.Asks = []Ask{{Method: verbIn(l), Path: pathOf(p.url), Site: where}}
					}
				}
				if e.Host == "" && e.Variable == "" {
					e.From = p.expr
				}
				if e.Host == "" && e.Variable == "" && !p.asked && strings.Contains(l, "fetch(") && pageFile.MatchString(f.Path) && !solidAddress(ls) {
					e.Zone, e.How = "own", "request; no other address appears in its file (inferred)"
				}
				if t.how == "connection" && strings.Contains(f.Text, "SOCK_DGRAM") && first(ls, sends) == 0 {
					e = Exit{Zone: "nobody", How: "asks the system for its own address, without sending anything", URLs: []Target{}, Sites: e.Sites}
				}
				r.Exits = addExit(r.Exits, e)
				r.Issues = append(r.Issues, ofCall(f, p, t, l, where)...)
				break
			}
		}
	}
	for _, e := range throughLibraries(files, b) {
		if !slices.ContainsFunc(r.Exits, func(x Exit) bool { return x.Host == e.Host }) {
			r.Exits = addExit(r.Exits, e)
		}
	}
	zones := []string{"internet", "unknown", "network", "computer", "own", "nobody"}
	slices.SortStableFunc(r.Exits, func(a, b Exit) int {
		return cmp.Compare(slices.Index(zones, a.Zone), slices.Index(zones, b.Zone))
	})
	for i := range r.Exits {
		r.Exits[i].Name = r.Exits[i].called()
	}
	r.Loose = loose(files, b, r.Exits)
	r.Issues = append(append(r.Issues, unchecked(files, b)...), written(files)...)
	r.Issues = tidy(r.Issues)
	return r
}

func addExit(r []Exit, e Exit) []Exit {
	for i, x := range r {
		if x.Host == e.Host && x.How == e.How && x.Variable == e.Variable && x.From == e.From && x.Zone == e.Zone {
			for _, u := range e.URLs {
				if !slices.ContainsFunc(x.URLs, func(o Target) bool { return o.URL == u.URL }) {
					r[i].URLs = append(r[i].URLs, u)
				}
			}
			r[i].Sites, r[i].Asks = append(r[i].Sites, e.Sites...), append(r[i].Asks, e.Asks...)
			return r
		}
	}
	return append(r, e)
}

func zoneOf(host string) string {
	switch {
	case host == "":
		return "unknown"
	case kindOf(host) == "this" || host == "localhost":
		return "computer"
	case kindOf(host) == "private" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".lan") || !strings.Contains(host, "."):
		return "network"
	}
	return "internet"
}

var libraries = map[string]string{
	"stripe": "api.stripe.com", "openai": "api.openai.com", "anthropic": "api.anthropic.com", "@anthropic-ai/sdk": "api.anthropic.com",
	"twilio": "api.twilio.com", "@sendgrid/mail": "api.sendgrid.com", "sendgrid": "api.sendgrid.com", "resend": "api.resend.com",
	"mailgun.js": "api.mailgun.net", "sentry_sdk": "sentry.io", "@sentry/node": "sentry.io", "@sentry/browser": "sentry.io", "@sentry/react": "sentry.io",
	"@sentry/vue": "sentry.io", "@sentry/nextjs": "sentry.io", "sentry": "sentry.io", "aws-sdk": "amazonaws.com", "@aws-sdk": "amazonaws.com",
	"boto3": "amazonaws.com", "aws": "amazonaws.com", "firebase": "googleapis.com", "firebase-admin": "googleapis.com", "firebase_admin": "googleapis.com",
	"googleapis": "googleapis.com", "@google-cloud": "googleapis.com", "@slack/web-api": "slack.com", "slack_sdk": "slack.com",
	"@octokit/rest": "api.github.com", "octokit": "api.github.com", "algoliasearch": "algolia.net", "cloudinary": "api.cloudinary.com",
	"posthog-js": "posthog.com", "posthog": "posthog.com", "mixpanel-browser": "mixpanel.com", "discord.js": "discord.com", "dropbox": "api.dropboxapi.com",
}

var (
	quoted   = regexp.MustCompile(`(?:\bfrom\s*|\brequire\(\s*|\bimport\s*)["'](@?[\w.-]+(?:/[\w.-]+)?)`)
	unquoted = regexp.MustCompile(`^\s*(?:from|import|use)\s+([\w.]+)[^"']*$`)
)

func throughLibraries(files []File, b *book) (r []Exit) {
	for _, f := range files {
		php := path.Ext(f.Path) == ".php"
		for i, l := range b.lines[f.Path] {
			if !strings.Contains(l, "import") && !strings.Contains(l, "require(") && !strings.Contains(l, "use ") {
				continue
			}
			all := quoted.FindAllStringSubmatch(l, -1)
			if all == nil {
				all = unquoted.FindAllStringSubmatch(l, -1)
			}
			if strings.Contains(l, "import type") {
				continue
			}
			for _, m := range all {
				name := m[1]
				if php {
					name = strings.ToLower(name)
				}
				if host := HostOfLibrary(name); host != "" {
					r = addExit(r, Exit{Host: host, Zone: "internet", How: "through its library " + name + " (inferred)", URLs: []Target{}, Sites: []string{site(f, i+1)}})
				}
			}
		}
	}
	return r
}

var (
	notCalled = regexp.MustCompile(`(?i)<a\b|\bhref\b|xmlns|<!DOCTYPE|placeholder|@(see|link)|^\s*(<!--|"""|#)`)
	notAPlace = regexp.MustCompile(`(?i)(^|\.)(w3\.org|schema\.org|xmlsoap\.org|openxmlformats\.org|purl\.org|example\.(com|org|net)|example|test|invalid)$`)
)

func loose(files []File, b *book, exits []Exit) []Target {
	r, seen := []Target{}, map[string]bool{}
	for _, e := range exits {
		seen[e.Host] = true
	}
	for _, f := range files {
		if !strings.Contains(f.Text, "://") {
			continue
		}
		for i, l := range b.lines[f.Path] {
			if !strings.Contains(l, "://") || notCalled.MatchString(l) {
				continue
			}
			for _, at := range fullAddress.FindAllStringIndex(l, -1) {
				p := parse(l[at[0]:at[1]])
				before := strings.TrimSpace(l[:at[0]])
				if p.host == "" || zoneOf(p.host) != "internet" || notAPlace.MatchString(p.host) || seen[p.host] || strings.Contains(before, "// ") || strings.HasSuffix(before, "//") {
					continue
				}
				seen[p.host] = true
				r = append(r, Target{p.url, site(f, i+1)})
			}
		}
	}
	return r
}
