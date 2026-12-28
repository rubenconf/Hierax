package schema

import (
	"reflect"
	"testing"
)

func TestSelected(t *testing.T) {
	for sql, want := range map[string]map[string][]string{
		"SELECT id, name FROM users WHERE id = 1":                                              {"users": {"id", "name"}},
		"select u.name as who, o.total, count(o.id) from users as u join `24_orders` o on 1=1": {"users": {"name"}, "24_orders": {"total"}},
		"SELECT u.*, o.total FROM users u INNER JOIN orders o":                                 {"users": {EveryColumn}, "orders": {"total"}},
		"SELECT * FROM users": {"users": {EveryColumn}},
		"SELECT (SELECT max(x) FROM other) AS m, name FROM users\n": {"users": {"name"}},
		"SELECT c FROM Customer c WHERE c.username = :name":         {"Customer": {EveryColumn}},
		"SELECT c, o.total FROM Customer c JOIN c.orders o":         {"Customer": {EveryColumn}, "c.orders": {"total"}},
		"SELECT status FROM status":                                 {"status": {"status"}},
		"SELECT name FROM a JOIN b":                                 {},
		"DELETE FROM users":                                         nil,
	} {
		if got := Selected(sql); !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %v, want %v", sql, got, want)
		}
	}
}
