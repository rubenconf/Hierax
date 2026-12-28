package secret

import (
	"slices"
	"testing"
)

func TestNames(t *testing.T) {
	b := []byte("# note\nDB_PASSWORD=invented\nexport APP_KEY='abc'\nKEY=\"one\nINSIDE=no\nend\"\nAPP_KEY=other\n<html a=b>\n")
	if got, want := Names(b), []string{"DB_PASSWORD", "APP_KEY", "KEY"}; !slices.Equal(got, want) {
		t.Errorf("Names = %v, expected %v", got, want)
	}
	for _, c := range b {
		if c != 0 {
			t.Fatal("the content was not zeroed")
		}
	}
}

func TestMask(t *testing.T) {
	for enters, exits := range map[string]string{
		`$apiKey = "invented1";`:                         `$apiKey = «hidden»;`,
		`'password' => 'invented',`:                      `'password' => «hidden»,`,
		`env('DB_PASSWORD', 'invented')`:                 `env('DB_PASSWORD', «hidden»)`,
		`connect("mysql://ana:invented@db/x")`:           `connect("mysql://«hidden»@db/x")`,
		`h.Set("X", "Bearer invented.123")`:              `h.Set("X", "Bearer «hidden»")`,
		`x("sk0a1b2c3d4e5f6a7b8c9d0e1f")`:                `x("«hidden»")`,
		`if (x == V4L2_FRMIVAL_TYPE_DISCRETE) {`:         `if (x == V4L2_FRMIVAL_TYPE_DISCRETE) {`,
		`FROM view_shelves_of_every_shop_24 AS u`:        `FROM view_shelves_of_every_shop_24 AS u`,
		`x("sk_live_0a1b2c3d4e5f6a7b8c9d")`:              `x("«hidden»")`,
		`server.bind_to_port(*address, 8443);`:           `server.bind_to_port(*address, 8443);`,
		`await ask('/api/video', { take: current.id });`: `await ask('/api/video', { take: current.id });`,
	} {
		if r := Mask(enters); r != exits {
			t.Errorf("Mask(%s) = %s", enters, r)
		}
	}
}
