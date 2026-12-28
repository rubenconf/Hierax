package drawing

import (
	"fmt"
	"net/http"
	"slices"

	"hierax/internal/web"
)

func seenIn(x web.Route) []Request {
	r := []Request{}
	put := func(method, says string) {
		q := newRequest(method, x.Route)
		q.From, q.Says = append(q.From, x.SeenIn...), says
		asks := x.State == http.StatusUnauthorized || x.State == http.StatusForbidden
		if asks || method == "GET" {
			q.Says = x.Reading
		}
		switch {
		case asks:
			q.Access = append(q.Access, fmt.Sprintf("permission (%d)", x.State))
		case method != "GET" || x.State < 200 || x.State > 299:
			q.Untried = true
		case x.Format == "text/html":
			q.Page = true
		}
		r = append(r, q)
	}
	for _, m := range x.Methods {
		put(m, "used by the web")
	}
	for _, m := range x.Allows {
		if m != "OPTIONS" && m != "HEAD" && !slices.Contains(x.Methods, m) {
			put(m, "the server says it accepts it")
		}
	}
	if len(r) == 0 {
		put(likelyMethod(x), x.Reading)
	}
	return r
}

func likelyMethod(x web.Route) string {
	if x.State == http.StatusMethodNotAllowed {
		return "POST?"
	}
	return "GET"
}
