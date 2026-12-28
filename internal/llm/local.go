package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

type ClaudeCode struct{ route, model string }

func (c ClaudeCode) Name() string { return "Claude (" + c.model + ")" }

func (ClaudeCode) Company() string { return "Anthropic" }

func (c ClaudeCode) Ask(ctx context.Context, system, text, schema string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, c.route, "-p", "--safe-mode", "--tools", "", "--strict-mcp-config", "--no-session-persistence",
		"--model", c.model, "--effort", "low", "--output-format", "json", "--json-schema", schema, "--system-prompt", system)
	cmd.Dir = os.TempDir()
	cmd.Stdin = strings.NewReader(text)
	var output, failure bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &failure
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var r struct {
		Error  bool            `json:"is_error"`
		Result string          `json:"result"`
		Data   json.RawMessage `json:"structured_output"`
	}
	if json.Unmarshal(output.Bytes(), &r) != nil || r.Error || len(r.Data) == 0 {
		m := strings.TrimSpace(r.Result)
		if m == "" {
			m = strings.TrimSpace(failure.String())
		}
		if m == "" && err != nil {
			m = err.Error()
		}
		return nil, fmt.Errorf("Claude could not draw it: %s", short(m, 200))
	}
	return r.Data, nil
}

type Ollama struct{ base, model string }

const minContext = 4096

func (o Ollama) Name() string { return "Ollama (" + o.model + ")" }

func (Ollama) Company() string { return "" }

func (o Ollama) Ask(ctx context.Context, system, text, schema string) ([]byte, error) {
	contextLen := max(minContext, (len(system)+len(text))/3+6000)
	if len(system)+len(text) < 7000 {
		contextLen = minContext
	}
	b, _ := json.Marshal(map[string]any{"model": o.model, "stream": false, "keep_alive": "1m", "format": json.RawMessage(schema),
		"options":  map[string]any{"num_ctx": contextLen, "num_predict": contextLen / 2, "temperature": 0, "seed": 1},
		"messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": text}}})
	q, err := http.NewRequestWithContext(ctx, "POST", o.base+"/api/chat", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		return nil, errors.New("Ollama does not answer")
	}
	defer r.Body.Close()
	var x struct {
		Message struct{ Content string }
		Error   string
	}
	if json.NewDecoder(r.Body).Decode(&x) != nil || x.Message.Content == "" {
		return nil, fmt.Errorf("Ollama could not draw it: %s", short(x.Error, 200))
	}
	return []byte(x.Message.Content), nil
}

func Available() (r []Model) {
	if p, err := exec.LookPath("claude"); err == nil {
		r = append(r, ClaudeCode{p, "sonnet"})
	}
	c := http.Client{Timeout: 700 * time.Millisecond}
	if q, err := c.Get("http://127.0.0.1:11434/api/tags"); err == nil {
		defer q.Body.Close()
		var x struct{ Models []struct{ Name string } }
		if json.NewDecoder(q.Body).Decode(&x) == nil {
			for _, m := range x.Models {
				if !strings.Contains(m.Name, "embed") {
					r = append(r, Ollama{"http://127.0.0.1:11434", m.Name})
				}
			}
		}
	}
	return append(r, fromLMStudio(lmStudio)...)
}
