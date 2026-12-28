package report

import (
	"cmp"
	"fmt"
	"regexp"
	"strings"

	"hierax/internal/code"
	"hierax/internal/web"
)

type Problem struct {
	Title    string `json:"title"`
	Severity string `json:"severity"`
	Reason   string `json:"reason"`
	Fix      string `json:"fix"`
	Site     string `json:"site"`
}

type Line struct {
	Route    string `json:"route"`
	Says     string `json:"says"`
	Site     string `json:"site"`
	Unlisted bool   `json:"unlisted"`
}

type Report struct {
	Summary  []string  `json:"summary"`
	Problems []Problem `json:"problems"`
	Routes   []Line    `json:"routes"`
	Notices  []string  `json:"notices"`
}

var looksSecret = regexp.MustCompile(`SECRET|PASS|TOKEN|PRIVATE`)

func describe(n int, one, someOf string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprint(n, " ", someOf)
}

func fresh(notices []string) *Report {
	return &Report{Summary: []string{}, Problems: []Problem{}, Routes: []Line{}, Notices: append([]string{}, notices...)}
}

func FromCode(r *code.Result) *Report {
	i := fresh(r.Notices)
	noAccess := 0
	for _, x := range r.Routes {
		says := "No access control found"
		if x.Page && len(x.Access) == 0 {
			says = "It only shows a page"
		} else if len(x.Access) > 0 {
			var a []string
			for _, c := range x.Access {
				a = append(a, c.Text)
			}
			says = "Access: " + strings.Join(a, ", ")
		} else if o := x.Opened(); o != "" {
			says = "Open on purpose: " + o
		} else {
			noAccess++
		}
		if len(r.Languages) > 0 && !r.Followed {
			says = "Access control not checked"
		}
		i.Routes = append(i.Routes, Line{Route: x.Method + " " + x.Path, Says: says, Site: x.Site, Unlisted: len(x.UsedFrom) == 0})
	}
	for _, v := range r.Variables {
		if v.Browser && len(v.WasRead) > 0 && looksSecret.MatchString(v.Name) {
			i.Problems = append(i.Problems, Problem{
				Title: v.Name + " reaches the browser", Severity: "high",
				Reason: "Its prefix makes the value end up in the JavaScript every visitor receives, and by its name it looks like a secret.",
				Fix:    "use it only in the backend, without that prefix, and change its value.",
				Site:   v.WasRead[0],
			})
		}
		if len(v.OutsideConfig) > 0 {
			i.Problems = append(i.Problems, Problem{
				Title: v.Name + " is read with env() outside config/", Severity: "low",
				Reason: "In Laravel, with the configuration cached, the .env file is not loaded and env() can return null.",
				Fix:    "read it in a config/ file and use config() everywhere else.",
				Site:   v.OutsideConfig[0],
			})
		}
	}
	i.Problems = append(i.Problems, openTables(r.Data)...)
	if r.Followed {
		i.Summary = []string{strings.Join(r.Languages, ", ") + ".", fmt.Sprintf("%s. No access control was found in %d.", describe(len(r.Routes), "route", "routes"), noAccess)}
		return i
	}
	if len(r.Languages) > 0 {
		i.Summary = []string{strings.Join(r.Languages, ", ") + ".", describe(len(r.Modules), "folder", "folders") + " with code and " + describe(len(r.Routes), "endpoint.", "endpoints.")}
		return i
	}
	if r.Empty() {
		i.Summary = []string{"There is no code here that can be read."}
		return i
	}
	base := "PHP " + cmp.Or(r.PHP, "of unknown version")
	if r.Laravel {
		base = "Laravel " + cmp.Or(r.LaravelVersion, "of unknown version") + ", " + base
	}
	i.Summary = []string{
		base + ".",
		fmt.Sprintf("%s. No access control was found in %d.", describe(len(r.Routes), "route", "routes"), noAccess),
		fmt.Sprintf("%s from third parties and %s.", describe(len(r.Packages), "package", "packages"), describe(len(r.Variables), "environment variable", "environment variables")),
	}
	return i
}

func FromWeb(r *web.Result) *Report {
	i := fresh(r.Notices)
	answering, notShown := 0, 0
	for _, x := range r.Routes {
		if x.Group == "no-signs" && len(x.SeenIn) == 0 {
			continue
		}
		if x.State != 0 && x.Group != "no-signs" {
			answering++
		}
		l := Line{Route: strings.TrimSpace(strings.Join(x.Methods, "|") + " " + x.Route), Says: x.Reading, Site: strings.Join(x.SeenIn, ", "), Unlisted: x.Group == "unused"}
		if x.State != 0 {
			l.Says = fmt.Sprintf("%d, %s", x.State, x.Reading)
		}
		if l.Unlisted {
			notShown++
		}
		i.Routes = append(i.Routes, l)
		if x.Group != "file" {
			continue
		}
		p := Problem{Title: x.Route + " can be read from the browser", Severity: "high", Reason: "Its content matches that of an internal file.", Fix: "make the web server publish only the public folder."}
		if x.Reading == web.Unread {
			p.Title, p.Reason = x.Route+" seems to be published", "The server says it is there. Its content was not asked for, so as not to read secrets."
		}
		if len(x.Names) > 0 {
			p.Reason = "It contains " + strings.Join(x.Names, ", ") + ". The values were not saved."
			p.Fix = "change all the exposed values and " + p.Fix
		}
		i.Problems = append(i.Problems, p)
	}
	for _, k := range r.Keys {
		i.Problems = append(i.Problems, Problem{Title: "A secret key reaches the browser: " + k.Of, Severity: "high", Site: k.In,
			Reason: "It is written in what the web sends to every visitor. Its value was not saved.", Fix: "change the key now, since it has already been given, and use the new one only in the backend."})
	}
	if len(r.Maps) > 0 {
		i.Problems = append(i.Problems, Problem{Title: "The original code of the page can be read", Severity: "low", Site: strings.Join(r.Maps, ", "),
			Reason: "These files give back the code as it was written, with its names and comments. They were not read.", Fix: "do not publish the .map files, unless the code is open."})
	}
	i.Problems = append(i.Problems, served(r.Entrances)...)
	if len(r.Lacks) > 0 {
		i.Problems = append(i.Problems, Problem{Title: "The page does not send " + strings.Join(r.Lacks, ", "), Severity: "low",
			Reason: "With these headers the browser refuses what the page does not expect: to go without encryption, scripts from elsewhere, being shown inside another web, or a file taken for what it is not.",
			Fix:    "add them where the web is published. Content-Security-Policy has to be tried first: it can block what the page uses."})
	}
	i.Summary = []string{
		describe(answering, "route answers", "routes answer") + ".",
		fmt.Sprintf("%d answer without the frontend or the documentation mentioning them. They may be forgotten, or used by another application.", notShown),
		describe(r.Requests, "request sent", "requests sent") + ": only GET, HEAD and OPTIONS, without data and without logging in.",
	}
	return i
}

func (r *Report) Text() string {
	if len(r.Problems) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("PROBLEMS: what can be fixed. That there is no other does not mean that the application is secure\n")
	for _, p := range r.Problems {
		fmt.Fprintf(&b, "- [%s] %s. %s Fix: %s", p.Severity, p.Title, p.Reason, p.Fix)
		if p.Site != "" {
			fmt.Fprintf(&b, " (%s)", p.Site)
		}
		b.WriteString("\n")
	}
	return b.String()
}
