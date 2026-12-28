package report

import (
	"fmt"

	"hierax/internal/web"
)

const soon = 14

func served(es []web.Entrance) (r []Problem) {
	if len(es) < 2 {
		return nil
	}
	for _, e := range es {
		p := Problem{Site: "web, port " + e.Port}
		switch {
		case !e.Open:
			continue
		case e.Invalid != "":
			p.Title, p.Severity = "The certificate is refused: "+e.Invalid, "high"
			p.Reason, p.Fix = "Browsers warn whoever visits it, and whoever goes on cannot tell the real web from a copy.", "put a certificate for this name, from a known company, that renews itself."
		case e.Until != "" && e.Days < soon:
			p.Title, p.Severity = "The certificate ends on "+e.Until, "medium"
			p.Reason, p.Fix = fmt.Sprintf("%d days are left. After that browsers do not let people in.", e.Days), "renew it, and look at why it did not renew itself."
		case !e.Encrypts() && e.State >= 200 && e.State < 400:
			p.Title, p.Severity = "It also answers without encryption", "medium"
			p.Reason, p.Fix = "Whoever is on the same network can read and change what is sent.", "send everything that comes by this port to https."
		default:
			continue
		}
		r = append(r, p)
	}
	return r
}
