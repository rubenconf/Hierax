package drawing

import (
	"cmp"
	"hierax/internal/scripts"
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	bigInside = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	aThing    = regexp.MustCompile(`^[a-zA-Z][a-zA-Z_-]+$`)
	oneOfMany = regexp.MustCompile(`[^siu'-]s$`)

	usual = regexp.MustCompile(`(?i)^(log-?(in|out)|sign-?(in|up|out)|join|register|registration|auth|authenticate|oauth2?|session|sessions|token|refresh(-?token)?|csrf(-?(token|cookie))?|(forgot|reset|recover|new)[-_]?password|password[-_]?(reset|recovery)|verify|verify-?email|confirm|callback|health(z|check)?|livez|readyz|ping|up|version|robots\.txt|sitemap\.xml|favicon\.ico|manifest\.json)$`)
)

var withKey = regexp.MustCompile(`(?i)/\.well-known/|[{:<\[]\w*(token|signed|signature|payload)\w*[}>\]]?`)

var waysIn = regexp.MustCompile(`(?i)^(log-?in|sign-?(in|up)|register|password|(two|multi)[-_]?factor[\w-]*|2fa|mfa|otp|webauthn|passkey[\w-]*|saml2?|oauth2?|(send-)?magic-?links?)$`)

func inPlain(q Request) string {
	if name, of := nameOf(q); name != "" {
		if q.Method == "QUERY" && verbsOfNames[strings.Fields(wordsOf(name))[0]] == "" {
			return "Read " + wordsOf(name)
		}
		return told(name, of)
	}
	verb := map[string]string{"GET": "Read", "POST": "Create", "PUT": "Change", "PATCH": "Change", "DELETE": "Delete"}[q.Method]
	parts, written := partsOf(q.Path), strings.FieldsFunc(q.Path, func(c rune) bool { return c == '/' })
	last := len(parts) - 1
	one := last > 0 && parts[last] == "{}"
	if one {
		last--
	}
	if last < 0 || verb == "" || !oneOfMany.MatchString(written[last]) && !(one && aThing.MatchString(written[last])) || one && q.Method == "POST" {
		return cmp.Or(map[string]string{"POST": "Send something to"}[q.Method], verb, "Use") + " " + q.Path
	}
	thing := wordsOf(written[last])
	switch {
	case one || q.Method == "POST":
		thing = aOrAn(single(thing))
	case last > 1 && parts[last-1] == "{}" && oneOfMany.MatchString(written[last-2]):
		thing = "the " + thing + " of " + aOrAn(single(wordsOf(written[last-2])))
	}
	return verb + " " + thing
}

func wordsOf(s string) string {
	return strings.ToLower(strings.NewReplacer("-", " ", "_", " ").Replace(bigInside.ReplaceAllString(s, "$1 $2")))
}

func single(s string) string {
	if !oneOfMany.MatchString(s) {
		return s
	}
	for _, end := range [][2]string{{"movies", "movie"}, {"cookies", "cookie"}, {"ies", "y"}, {"sses", "ss"}, {"xes", "x"}, {"ches", "ch"}, {"shes", "sh"}, {"s", ""}} {
		if r, is := strings.CutSuffix(s, end[0]); is {
			return r + end[1]
		}
	}
	return s
}

func aOrAn(s string) string {
	if strings.ContainsAny(s[:1], "aeio") {
		return "an " + s
	}
	return "a " + s
}

func isUsual(q Request) bool {
	if withKey.MatchString(q.Path) {
		return true
	}
	if name, _ := nameOf(q); name != "" {
		return getsIn.MatchString(name) || usual.MatchString(name)
	}
	parts := partsOf(q.Path)
	for len(parts) > 0 && parts[len(parts)-1] == "{}" {
		parts = parts[:len(parts)-1]
	}
	if q.Method == "DELETE" || len(parts) == 0 {
		return false
	}
	return usual.MatchString(parts[len(parts)-1]) || !slices.Contains(parts, "{}") && slices.ContainsFunc(parts, waysIn.MatchString)
}

var (
	getsIn = regexp.MustCompile(`(?i)^(sign|log)[-_]?(in|up|out)|(forgot|reset|recover)\w*password|request\w*password|^register$|^verifyEmail`)
	inTRPC = regexp.MustCompile(`trpc/(?:.*\.)?(\w+)\.(\w+)$`)

	verbsOfNames = map[string]string{"create": "Create", "add": "Create", "insert": "Create", "new": "Create", "delete": "Delete", "remove": "Delete", "destroy": "Delete",
		"update": "Change", "edit": "Change", "change": "Change", "set": "Change", "save": "Change", "get": "Read", "list": "Read", "find": "Read", "fetch": "Read", "all": "Read", "by": "Read"}
	methodsOfVerbs = map[string]string{"Create": "POST", "Delete": "DELETE", "Change": "PUT", "Read": "GET"}
)

func byName(method string) bool {
	return method == "ACTION" || method == "QUERY" || method == "MUTATION" || method == scripts.Tool
}

func nameOf(q Request) (name, of string) {
	if q.Method == scripts.Tool {
		return path.Base(q.Path), ""
	}
	if byName(q.Method) {
		if i := strings.LastIndexByte(q.Path, '.'); i >= 0 {
			return q.Path[i+1:], path.Base(q.Path[:i])
		}
		return q.Path, ""
	}
	if in, action, is := strings.Cut(q.Path, "?/"); is {
		for strings.HasSuffix(in, "}") {
			in = path.Dir(in)
		}
		return action, path.Base(in)
	}
	if m := inTRPC.FindStringSubmatch(q.Path); m != nil {
		return m[2], m[1]
	}
	return "", ""
}

func told(name, of string) string {
	words := strings.Fields(strings.TrimSuffix(wordsOf(name), " action"))
	verb := verbsOfNames[words[0]]
	switch thing := strings.Join(words[1:], " "); {
	case verb == "":
		s := strings.Join(words, " ")
		if of != "" {
			s += ", of " + wordsOf(of)
		}
		return strings.ToUpper(s[:1]) + s[1:]
	case thing == "" && of == "":
		return "Use " + name
	case thing == "" && (words[0] == "list" || words[0] == "all"):
		return verb + " " + wordsOf(of)
	case thing == "" || words[0] == "by":
		return verb + " " + aOrAn(single(wordsOf(of)))
	case oneOfMany.MatchString(thing) || verb == "Read" || verb == "Change":
		return verb + " " + thing
	default:
		return verb + " " + aOrAn(thing)
	}
}

func methodOf(q Request) string {
	if name, _ := nameOf(q); name != "" {
		return cmp.Or(methodsOfVerbs[verbsOfNames[strings.Fields(wordsOf(name))[0]]], map[string]string{"QUERY": "GET"}[q.Method], "POST")
	}
	return q.Method
}
