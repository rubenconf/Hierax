package network

import (
	"regexp"
	"strings"

	"hierax/internal/secret"
)

var (
	toEveryone = regexp.MustCompile(`(?i)\.(html?|vue|svelte)$|(^|/)(public|static)/`)
	forTrying  = regexp.MustCompile(`(?i)(^|[/._-])(tests?|specs?|examples?|fixtures?|mocks?|testdata|docs?)([/._-]|$)`)
)

func written(files []File) (r []Issue) {
	for _, f := range files {
		if forTrying.MatchString(f.Path) {
			continue
		}
		for _, k := range secret.Keys([]byte(f.Text)) {
			x := Issue{Title: "A secret key is written in the code", About: k.Of, Severity: "medium", Reason: "Whoever can read the code has it, and it stays in the history of git.",
				Fix: "Change the key and keep the new one in an environment variable of the backend.", Site: site(f, k.Line)}
			if start := f.Text[:min(len(f.Text), 200)]; toEveryone.MatchString(f.Path) || strings.Contains(start, "use client") {
				x.Title, x.Severity, x.Reason = GivenKey, "high", "This file is sent to the browser, so every visitor has it."
			}
			r = append(r, x)
		}
	}
	return r
}

const GivenKey = "A secret key reaches the browser"
