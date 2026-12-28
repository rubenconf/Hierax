package report

import (
	"regexp"
	"slices"

	"hierax/internal/schema"
)

var ofPeople = regexp.MustCompile(`(?i)e?mail|phone|user_?id|owner|customer|client|address|birth|surname|last_?name|full_?name|password|token|secret`)

func openTables(tables []schema.Table) (r []Problem) {
	for _, t := range tables {
		if t.Rules == nil {
			continue
		}
		add := func(who string, verbs []string, severity string) {
			if len(verbs) == 0 {
				return
			}
			p := Problem{Title: who + " can " + t.Rules.Say(verbs), Severity: severity, Site: t.Rules.Site,
				Reason: "A rule of the project lets everything through, and " + t.Rules.Of + " is asked by the pages without a backend in between.",
				Fix:    "if it is not on purpose, change the rule so that it only lets each person reach their own " + t.Rules.Rows + "."}
			if !t.Rules.Secured {
				p.Reason = "The SQL of the project does not turn on row level security for this table, and the pages ask Supabase for it without a backend in between. If it was turned on from the panel of Supabase, it cannot be seen here."
				p.Fix = "turn on row level security for this table, and write a rule for what each person can do."
			}
			r = append(r, p)
		}
		writes := func(verbs []string) bool {
			return slices.ContainsFunc(verbs, func(v string) bool { return v != "read" })
		}
		reading := "low"
		if !t.Rules.Secured || slices.ContainsFunc(t.Columns, func(c schema.Column) bool { return ofPeople.MatchString(c.Name) }) {
			reading = "medium"
		}
		add("Anyone", t.Rules.Anyone, map[bool]string{true: "high", false: reading}[writes(t.Rules.Anyone)])
		add("Anyone with an account", t.Rules.SignedIn, map[bool]string{true: "medium", false: "low"}[writes(t.Rules.SignedIn)])
	}
	return r
}
