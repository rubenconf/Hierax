package network

import "testing"

func TestMayHoldAddress(t *testing.T) {
	for _, l := range []string{`x = "https://a.com"`, `a: 1, b: 'HTTP://A'`, `"mysql:host=db"`, `"mongodb+srv://x"`, `stun:s.com`, `("ws://a")`, `git+https://a`, `v1http ws:a`} {
		if (fullAddress.MatchString(l) || envName.MatchString(l)) && !mayHoldAddress(l) {
			t.Errorf("%q has an address and it would be skipped", l)
		}
	}
	for _, l := range []string{`case 1: return`, `{ a: b, "c": d }`, `Route::get($x)`, ``} {
		if mayHoldAddress(l) {
			t.Errorf("%q has no address", l)
		}
	}
}
