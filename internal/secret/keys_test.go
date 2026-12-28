package secret

import (
	"encoding/base64"
	"fmt"
	"testing"
)

func TestKeys(t *testing.T) {
	odd := "aB3dE5fG7hJ9kL2mN4pQ6rS8tU1vW0xYzC5bV7nM"
	token := func(role string) string {
		return "eyJhbGciOiJIUzI1NiJ9." + base64.RawURLEncoding.EncodeToString([]byte(`{"role":"`+role+`","iss":"supabase"}`)) + "." + odd
	}
	for text, want := range map[string]string{
		"a\nconst k = 'sk_" + "live_" + odd + "'":              "[{Stripe 2}]",
		"pk_" + "live_" + odd:                                  "[]",
		"sk_" + "live_xxxxxxxxxxxxxxxxxxxxxxxx":                "[]",
		"key: '" + token("service_role") + "'":                 "[{Supabase 1}]",
		"key: '" + token("anon") + "'":                         "[]",
		"?AWSAccessKeyId=AK" + "IAQ7RT2WEK4PLM9ZXC":            "[]",
		"id: 'AK" + "IAQ7RT2WEK4PLM9ZXC'":                      "[{Amazon Web Services 1}]",
		"sk-" + "proj-" + odd:                                  "[{OpenAI 1}]",
		"-----BEGIN PRIVATE KEY-----\\n" + odd + odd:           "[{a private certificate 1}]",
		"if (s.includes('-----BEGIN PRIVATE KEY-----')) ok();": "[]",
	} {
		if got := fmt.Sprint(Keys([]byte(text))); got != want {
			t.Errorf("%s: got %s, want %s", text, got, want)
		}
	}
}
