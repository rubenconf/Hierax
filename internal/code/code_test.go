package code

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnalyze(t *testing.T) {
	d := t.TempDir()
	for f, c := range map[string]string{
		"artisan":                  "",
		".env":                     "DB_PASSWORD=invented-value-1\nVITE_KEY=invented-value-2\nEXTRA=invented-value-3\n",
		"config/database.php":      "<?php\nreturn ['p' => env('DB_PASSWORD', 'x')];",
		"app/Payment.php":          "<?php\n\n$k = env(\"PAYMENT_KEY\"); $z = getenv('DB_PASSWORD');",
		"resources/js/app.js":      "const k = import.meta.env.VITE_KEY",
		"vendor/other/nothing.php": "<?php env('FROM_OTHER');",
	} {
		p := filepath.Join(d, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := Analyze(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]Variable{}
	for _, v := range r.Variables {
		m[v.Name] = v
	}
	if len(m) != 4 || !r.Laravel {
		t.Fatalf("variables = %+v", r)
	}
	if v := m["DB_PASSWORD"]; len(v.WasRead) != 2 || len(v.OutsideConfig) != 0 || v.Undeclared || v.Browser {
		t.Errorf("DB_PASSWORD = %+v", v)
	}
	if v := m["PAYMENT_KEY"]; !v.Undeclared || len(v.OutsideConfig) != 1 || v.WasRead[0] != "app/Payment.php:3" {
		t.Errorf("PAYMENT_KEY = %+v", v)
	}
	if !m["VITE_KEY"].Browser || len(m["EXTRA"].WasRead) != 0 {
		t.Errorf("VITE_KEY or EXTRA: %+v", m)
	}
	if j, _ := json.Marshal(r); strings.Contains(string(j), "invented") {
		t.Error("the result contains a value")
	}
}
