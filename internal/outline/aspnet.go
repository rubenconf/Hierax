package outline

import "regexp"

var (
	aFilter     = regexp.MustCompile(`\bFilters\s*\.\s*Add(?:Service)?\s*(?:<\s*|\(\s*(?:new\s+|typeof\s*\(\s*)?)(\w+)`)
	onMapped    = regexp.MustCompile(`\bMapControllers\s*\(\s*\)\s*\.\s*(RequireAuthorization)\b`)
	theFallback = regexp.MustCompile(`\b(FallbackPolicy)\s*=[^;]*\bRequireAuthenticatedUser\b|\b(SetFallbackPolicy)\s*\([^;]*\bRequireAuthenticatedUser\b`)
)

func (s *source) forAll() (r []rule) {
	for _, m := range aFilter.FindAllStringSubmatchIndex(s.bare, -1) {
		if n := s.cut(m[2], m[3]); isCheck.MatchString(n) && !noCheck.MatchString(n) {
			r = append(r, rule{says: n, site: s.site(m[0]), controllers: true})
		}
	}
	for _, m := range onMapped.FindAllStringSubmatchIndex(s.bare, -1) {
		r = append(r, rule{says: s.cut(m[2], m[3]), site: s.site(m[2]), controllers: true})
	}
	for _, m := range theFallback.FindAllStringIndex(s.bare, -1) {
		r = append(r, rule{says: "FallbackPolicy: RequireAuthenticatedUser", site: s.site(m[0])})
	}
	return r
}
