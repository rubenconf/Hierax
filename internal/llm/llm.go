package llm

import (
	"context"
	"strings"
)

type Model interface {
	Name() string
	Company() string
	Ask(ctx context.Context, system, text, schema string) ([]byte, error)
}

func short(s string, most int) string {
	r := []rune(strings.TrimSpace(s))
	return strings.TrimSpace(string(r[:min(most, len(r))]))
}
