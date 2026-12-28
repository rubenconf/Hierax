package secret

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strings"
)

type Key struct {
	Of   string
	Line int
}

var kinds = []struct {
	of, sign string
	rest     *regexp.Regexp
}{
	{"Stripe", "sk_live_", regexp.MustCompile(`^[0-9A-Za-z]{20,}`)},
	{"Stripe", "rk_live_", regexp.MustCompile(`^[0-9A-Za-z]{20,}`)},
	{"Stripe (test)", "sk_test_", regexp.MustCompile(`^[0-9A-Za-z]{20,}`)},
	{"Anthropic", "sk-ant-", regexp.MustCompile(`^[\w-]{30,}`)},
	{"OpenAI", "sk-proj-", regexp.MustCompile(`^[\w-]{30,}`)},
	{"OpenAI", "sk-", regexp.MustCompile(`^[0-9A-Za-z]{40,}`)},
	{"Amazon Web Services", "AKIA", regexp.MustCompile(`^[0-9A-Z]{16}\b`)},
	{"GitHub", "ghp_", regexp.MustCompile(`^[0-9A-Za-z]{36,}`)},
	{"GitHub", "gho_", regexp.MustCompile(`^[0-9A-Za-z]{36,}`)},
	{"GitHub", "github_pat_", regexp.MustCompile(`^\w{50,}`)},
	{"Slack", "xoxb-", regexp.MustCompile(`^[0-9]{8,}-[0-9A-Za-z-]{10,}`)},
	{"Slack", "xoxp-", regexp.MustCompile(`^[0-9]{8,}-[0-9A-Za-z-]{10,}`)},
	{"SendGrid", "SG.", regexp.MustCompile(`^[\w-]{20,}\.[\w-]{40,}`)},
	{"Supabase", "sb_secret_", regexp.MustCompile(`^[\w-]{20,}`)},
	{"Supabase", "eyJ", regexp.MustCompile(`^[\w-]{10,}\.eyJ[\w-]{10,}\.[\w-]{20,}`)},
	{"a private certificate", "PRIVATE KEY-----", regexp.MustCompile(`^(?:\\n|\s)*[0-9A-Za-z+/]{40,}`)},
}

func Keys(text []byte) (r []Key) {
	for _, k := range kinds {
		for from := 0; ; {
			i := bytes.Index(text[from:], []byte(k.sign))
			if i < 0 {
				break
			}
			at := from + i
			from = at + len(k.sign)
			if at > 0 && (inWord(text[at-1]) || k.sign == "AKIA" && text[at-1] == '=') {
				continue
			}
			value := k.sign + string(k.rest.Find(text[from:]))
			if value == k.sign || looksMadeUp(value) || k.sign == "eyJ" && !skipsRules(value) {
				continue
			}
			r = append(r, Key{k.of, 1 + bytes.Count(text[:at], []byte("\n"))})
		}
	}
	return r
}

func inWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

var example = regexp.MustCompile(`(?i)x{5}|\*{3}|example|your|placeholder|1234567|abcdefg`)

func looksMadeUp(value string) bool {
	different := map[rune]bool{}
	for _, c := range value {
		different[c] = true
	}
	return len(different) < 12 || example.MatchString(value)
}

func skipsRules(token string) bool {
	b, _ := base64.RawURLEncoding.DecodeString(strings.Split(token, ".")[1])
	var says struct{ Role, Iss string }
	return json.Unmarshal(b, &says) == nil && says.Role == "service_role" && says.Iss != "supabase-demo"
}
