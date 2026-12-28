package web

import (
	"html"
	"net/url"
	"path"
	"regexp"
	"strings"
)

type mention struct{ route, method string }

type extracted struct {
	routes         []mention
	pages, scripts []string
}

var (
	isStatic  = regexp.MustCompile(`(?i)\.(css|js|mjs|map|png|jpe?g|gif|svg|ico|webp|avif|woff2?|ttf|eot|mp4|webm|pdf|zip)$`)
	tag       = regexp.MustCompile(`(?is)<([a-z][\w-]*)\b([^>]*)>`)
	attribute = regexp.MustCompile(`(?is)\b(href|action|formaction|method|src|name|value|hx-get|hx-post|hx-put|hx-patch|hx-delete)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	inline    = regexp.MustCompile(`(?is)<script\b[^>]*>(.*?)</script>`)

	withMethod  = regexp.MustCompile("(?i)\\.(get|post|put|patch|delete)\\(\\s*[\"'`](/[^\"'`\\s]*)[\"'`]")
	withFetch   = regexp.MustCompile("(?i)\\bfetch\\(\\s*[\"'`](/[^\"'`\\s]*)[\"'`](?:\\s*,\\s*\\{[^{}]{0,200}?\\bmethod\\s*:\\s*[\"'`]([A-Za-z]+))?")
	withOpen    = regexp.MustCompile("(?i)\\.open\\(\\s*[\"'`](GET|POST|PUT|PATCH|DELETE)[\"'`]\\s*,\\s*[\"'`](/[^\"'`\\s]*)[\"'`]")
	withBeacon  = regexp.MustCompile("\\bsendBeacon\\(\\s*[\"'`](/[^\"'`\\s]*)[\"'`]")
	withOptions = regexp.MustCompile(`(?:\.ajax|\baxios|\.request)\(\s*\{([^{}]{0,400})`)
	itsURL      = regexp.MustCompile("\\burl\\s*:\\s*[\"'`](/[^\"'`\\s]*)[\"'`]")
	itsMethod   = regexp.MustCompile("(?i)\\b(?:method|type)\\s*:\\s*[\"'`](GET|POST|PUT|PATCH|DELETE)[\"'`]")
	joined      = regexp.MustCompile("([\"'`])(/[^\"'`\\s]+/)[\"'`]\\s*(?:\\+\\s*[\\w$.]+(?:\\([^()]*\\))?|\\.concat\\([^()]*\\))(?:\\s*\\+\\s*[\"'`]([^\"'`\\s]*)[\"'`])?")
	aScript     = regexp.MustCompile("[\"'`]((?:\\.{0,2}/)?[\\w./@-]+\\.m?js)[\"'`]")
	release     = regexp.MustCompile("[\"'`](/(?:api|v[0-9]+|admin|ajax|graphql|rest)(?:/[^\"'`\\s<>\\\\]*)?)[\"'`]")
	gap         = regexp.MustCompile(`\$\{[^}]*\}`)
	validRoute  = regexp.MustCompile(`^/[A-Za-z0-9_\-./{}~@:%]*$`)
)

func extractJS(js string) (r []mention) {
	js = joined.ReplaceAllString(js, "$1$2{value}$3$1")
	put := func(route, method string) {
		route = gap.ReplaceAllString(route, "{value}")
		route, _, _ = strings.Cut(route, "?")
		if validRoute.MatchString(route) {
			r = append(r, mention{route, strings.ToUpper(method)})
		}
	}
	for _, m := range withMethod.FindAllStringSubmatch(js, -1) {
		put(m[2], m[1])
	}
	for _, m := range withFetch.FindAllStringSubmatch(js, -1) {
		if m[2] == "" {
			m[2] = "GET"
		}
		put(m[1], m[2])
	}
	for _, m := range withOpen.FindAllStringSubmatch(js, -1) {
		put(m[2], m[1])
	}
	for _, m := range withBeacon.FindAllStringSubmatch(js, -1) {
		put(m[1], "POST")
	}
	for _, m := range withOptions.FindAllStringSubmatch(js, -1) {
		address, method := itsURL.FindStringSubmatch(m[1]), "GET"
		if x := itsMethod.FindStringSubmatch(m[1]); x != nil {
			method = x[1]
		}
		if address != nil {
			put(address[1], method)
		}
	}
	for _, m := range release.FindAllStringSubmatch(js, -1) {
		put(m[1], "")
	}
	return r
}

func scriptsOf(js, here string) (r []string) {
	for _, m := range aScript.FindAllStringSubmatch(js, -1) {
		switch p := m[1]; {
		case strings.HasPrefix(p, "."):
			r = append(r, path.Join(path.Dir(here), p))
		case strings.Contains(p, "/"):
			r = append(r, path.Join("/", p))
		}
	}
	return r
}

func extractHTML(doc string, base *url.URL, cameFrom string) (e extracted) {
	here := *base
	here.Path = cameFrom
	own := func(ref string) string {
		u, err := here.Parse(html.UnescapeString(strings.TrimSpace(ref)))
		if err != nil || u.Host != base.Host || (u.Scheme != "http" && u.Scheme != "https") {
			return ""
		}
		if u.Path == "" {
			return "/"
		}
		return u.Path
	}
	form := -1
	for _, m := range tag.FindAllStringSubmatch(doc, -1) {
		at := map[string]string{}
		for _, a := range attribute.FindAllStringSubmatch(m[2], -1) {
			at[strings.ToLower(a[1])] = a[2] + a[3] + a[4]
		}
		for name, ref := range at {
			if method, is := strings.CutPrefix(name, "hx-"); is && own(ref) != "" {
				e.routes = append(e.routes, mention{own(ref), strings.ToUpper(method)})
			}
		}
		switch strings.ToLower(m[1]) {
		case "a":
			if p := own(at["href"]); at["href"] != "" && p != "" && !isStatic.MatchString(p) {
				e.routes = append(e.routes, mention{p, "GET"})
				e.pages = append(e.pages, p)
			}
		case "form":
			method := strings.ToUpper(at["method"])
			if method == "" {
				method = "GET"
			}
			if p := own(at["action"]); p != "" {
				form = len(e.routes)
				e.routes = append(e.routes, mention{p, method})
			}
		case "input":
			if at["name"] == "_method" && form >= 0 {
				e.routes[form].method = strings.ToUpper(at["value"])
			}
		case "button":
			if p := own(at["formaction"]); at["formaction"] != "" && p != "" {
				e.routes = append(e.routes, mention{p, "POST"})
			}
		case "link":
			if p := own(at["href"]); strings.HasSuffix(p, ".js") {
				e.scripts = append(e.scripts, p)
			}
		case "script":
			if p := own(at["src"]); at["src"] != "" && p != "" {
				e.scripts = append(e.scripts, p)
			}
		}
	}
	for _, m := range inline.FindAllStringSubmatch(doc, -1) {
		e.routes = append(e.routes, extractJS(m[1])...)
	}
	return e
}
