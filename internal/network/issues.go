package network

import (
	"regexp"
	"slices"
	"strings"
)

type Issue struct {
	Title    string `json:"title"`
	About    string `json:"about"`
	Severity string `json:"severity"`
	Reason   string `json:"reason"`
	Fix      string `json:"fix"`
	Site     string `json:"site"`
}

var (
	noChecks = regexp.MustCompile(`\bverify\s*=\s*False\b|rejectUnauthorized["']?\s*:\s*false|CURLOPT_SSL_VERIFY(PEER|HOST)\s*(,|=>)\s*(false|0)\b|withoutVerifying\(|InsecureSkipVerify:\s*true|["']verify["']\s*=>\s*false|enable_server_certificate_verification\(\s*false|NODE_TLS_REJECT_UNAUTHORIZED\W+0|danger_accept_invalid_certs\(\s*true|_create_unverified_context`)
	foreign  = regexp.MustCompile(`(?i)<script\b[^>]*\bsrc\s*=\s*["']https?://`)
	inBrowse = regexp.MustCompile(`(?i)\.(html?|vue|svelte|jsx|tsx)$|(^|/)(public|static|resources|assets|components|client|frontend)/`)
	query    = regexp.MustCompile(`[?&]([\w-]+)=([^&]*)`)
)

func ofCall(f File, p place, t talker, l, where string) (r []Issue) {
	internet := p.host != "" && zoneOf(p.host) == "internet"
	if internet && slices.Contains([]string{"http", "ws", "ftp"}, p.scheme) && p.variable == "" {
		r = append(r, Issue{"Travels without encryption", p.url, "medium", "It uses " + p.scheme + "://, so anyone on the way can read and change what is sent and received.", "Use " + map[string]string{"http": "https", "ws": "wss", "ftp": "ftps"}[p.scheme] + ":// if the service has it.", where})
	}
	if p.asked && !inBrowse.MatchString(f.Path) {
		r = append(r, Issue{"Whoever calls chooses the address", p.expr, "high", "The address comes from the request (inferred). The server could be made to ask inside its own network. It was not checked whether it is filtered before.", "Accept only a list of known hosts, and reject private addresses.", where})
	}
	if t.how == "what the page loads" && foreign.MatchString(l) && !strings.Contains(l, "integrity") {
		r = append(r, Issue{"Runs code from another site", p.url, "low", "The page runs whatever that site sends. If it changes, so does the page.", "Serve the file from the application, or fix its content with integrity.", where})
	}
	if internet {
		for _, m := range query.FindAllStringSubmatch(p.url, -1) {
			if !secretName.MatchString(m[1]) {
				continue
			}
			x := Issue{"A key travels in the address", p.url, "medium", "Addresses are kept in the logs of servers and proxies, with the key in them.", "Send it in a header, if the service allows it.", where}
			if m[2] == "…" {
				x.Title, x.Severity, x.Reason, x.Fix = "A key is written in the code", "high", "Whoever can read the code has the key.", "Change the key and keep it in an environment variable."
			}
			r = append(r, x)
		}
	}
	return r
}

func unchecked(files []File, b *book) (r []Issue) {
	for _, f := range files {
		if !mentions(f.Text, "verify rejectunauthorized reject_unauthorized invalid_certs unverified") {
			continue
		}
		for i, l := range b.lines[f.Path] {
			if noChecks.MatchString(l) {
				r = append(r, Issue{"Does not check who answers", f.Path, "high", "The certificate of the other side is not checked, so someone on the way can pretend to be it.", "Remove the option. If the certificate is your own, give it to the call as trusted.", site(f, i+1)})
			}
		}
	}
	return r
}

func tidy(all []Issue) []Issue {
	r := []Issue{}
	for _, severity := range []string{"high", "medium", "low"} {
		for _, x := range all {
			if x.Severity == severity && !slices.ContainsFunc(r, func(o Issue) bool {
				return o.Title == x.Title && o.About == x.About && (o.Site == x.Site || x.About != "")
			}) {
				r = append(r, x)
			}
		}
	}
	return r
}
