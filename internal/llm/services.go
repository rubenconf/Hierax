package llm

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

type mapText = map[string]any

type service struct {
	company, base, variable string
	list                    string
	usable                  *regexp.Regexp
	signature               func(accessKey string) []string
	send                    func(model, system, text, schema string) (route string, payload mapText)
	reads                   func(b []byte) (text string, whole bool)
}

var services = map[string]service{
	"Claude": {
		company: "Anthropic", base: "https://api.anthropic.com/v1", variable: "ANTHROPIC_API_KEY", list: "/models?limit=100", usable: regexp.MustCompile(`^claude-`),
		signature: func(c string) []string { return []string{"x-api-key", c, "anthropic-version", "2026-10-21"} },
		send: func(model, system, text, schema string) (string, mapText) {
			return "/messages", mapText{"model": model, "max_tokens": 32000, "system": system, "messages": []mapText{{"role": "user", "content": text}},
				"output_config": mapText{"format": mapText{"type": "json_schema", "schema": json.RawMessage(schema)}}}
		},
		reads: func(b []byte) (string, bool) {
			var x struct {
				Content    []struct{ Type, Text string }
				StopReason string `json:"stop_reason"`
			}
			json.Unmarshal(b, &x)
			t := ""
			for _, c := range x.Content {
				if c.Type == "text" {
					t += c.Text
				}
			}
			return t, x.StopReason == "end_turn"
		},
	},
	"ChatGPT": {
		company: "OpenAI", base: "https://api.openai.com/v1", variable: "OPENAI_API_KEY", list: "/models", usable: regexp.MustCompile(`^(gpt-[4-9]|o\d)[\w.-]*$`),
		signature: func(c string) []string { return []string{"Authorization", "Bearer " + c} },
		send: func(model, system, text, schema string) (string, mapText) {
			return "/chat/completions", mapText{"model": model, "messages": []mapText{{"role": "system", "content": system}, {"role": "user", "content": text}},
				"response_format": mapText{"type": "json_schema", "json_schema": mapText{"name": "response", "strict": true, "schema": json.RawMessage(schema)}}}
		},
		reads: func(b []byte) (string, bool) {
			var x struct {
				Choices []struct {
					FinishReason string `json:"finish_reason"`
					Message      struct{ Content string }
				}
			}
			if json.Unmarshal(b, &x); len(x.Choices) == 0 {
				return "", false
			}
			return x.Choices[0].Message.Content, x.Choices[0].FinishReason == "stop"
		},
	},
	"Gemini": {
		company: "Google", base: "https://generativelanguage.googleapis.com/v1beta", variable: "GEMINI_API_KEY", list: "/models?pageSize=1000", usable: regexp.MustCompile(`^gemini-`),
		signature: func(c string) []string { return []string{"x-goog-api-key", c} },
		send: func(model, system, text, schema string) (string, mapText) {
			parts := func(s string) []mapText { return []mapText{{"text": s}} }
			return "/models/" + model + ":generateContent", mapText{"systemInstruction": mapText{"parts": parts(system)}, "contents": []mapText{{"role": "user", "parts": parts(text)}},
				"generationConfig": mapText{"responseMimeType": "application/json", "responseJsonSchema": json.RawMessage(schema)}}
		},
		reads: func(b []byte) (string, bool) {
			var x struct {
				Candidates []struct {
					FinishReason string
					Content      struct{ Parts []struct{ Text string } }
				}
			}
			if json.Unmarshal(b, &x); len(x.Candidates) == 0 {
				return "", false
			}
			t := ""
			for _, p := range x.Candidates[0].Content.Parts {
				t += p.Text
			}
			return t, x.Candidates[0].FinishReason == "STOP"
		},
	},
}

type LMStudio struct{ WithKey }

func (LMStudio) Company() string { return "" }

const lmStudio = "http://127.0.0.1:1234/v1"

func fromLMStudio(base string) (r []Model) {
	c := http.Client{Timeout: 700 * time.Millisecond}
	q, err := c.Get(base + "/models")
	if err != nil {
		return nil
	}
	defer q.Body.Close()
	var x struct{ Data []struct{ ID string } }
	if json.NewDecoder(io.LimitReader(q.Body, 1<<20)).Decode(&x) != nil {
		return nil
	}
	s := services["ChatGPT"]
	s.company, s.base = "LM Studio", base
	for _, m := range x.Data {
		if !notWriters.MatchString(m.ID) {
			r = append(r, LMStudio{WithKey{service: s, mark: "LM Studio", model: m.ID}})
		}
	}
	return r
}

var notWriters = regexp.MustCompile(`audio|image|realtime|tts|transcribe|search|embedding|live|instruct|robotics|computer-use`)

type WithKey struct {
	service
	mark, accessKey, model string
}

func (c WithKey) Name() string    { return c.mark + " (" + c.model + ")" }
func (c WithKey) Company() string { return c.company }

func (c WithKey) Ask(ctx context.Context, system, text, schema string) ([]byte, error) {
	route, payload := c.send(c.model, system, text, schema)
	b, err := c.request(ctx, "POST", route, payload)
	if err != nil {
		return nil, err
	}
	t, whole := c.reads(b)
	if t == "" || !whole {
		return nil, fmt.Errorf("%s did not finish the response. Try another model", c.mark)
	}
	return []byte(t), nil
}

var noRedirects = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c WithKey) request(ctx context.Context, method, route string, payload any) ([]byte, error) {
	var carries io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		carries = bytes.NewReader(b)
	}
	q, err := http.NewRequestWithContext(ctx, method, c.base+route, carries)
	if err != nil {
		return nil, err
	}
	q.Header.Set("Content-Type", "application/json")
	for f := c.signature(c.accessKey); len(f) > 1; f = f[2:] {
		q.Header.Set(f[0], f[1])
	}
	r, err := noRedirects.Do(q)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("cannot connect to %s", c.company)
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("%s cut the response short", c.company)
	}
	switch r.StatusCode {
	case 200:
		return b, nil
	case 401, 403:
		return nil, fmt.Errorf("%s does not accept that key", c.company)
	case 429:
		return nil, fmt.Errorf("%s says a limit was reached or there is no credit left", c.company)
	}
	var x struct{ Error struct{ Message string } }
	json.Unmarshal(b, &x)
	return nil, fmt.Errorf("%s answered %d: %s", c.company, r.StatusCode, short(strings.ReplaceAll(x.Error.Message, c.accessKey, "«hidden»"), 200))
}

func ConnectKey(ctx context.Context, mark, accessKey string) (r []Model, err error) {
	s, found := services[mark]
	if !found {
		return nil, errors.New("unknown service")
	}
	c := WithKey{service: s, mark: mark, accessKey: cmp.Or(strings.TrimSpace(accessKey), os.Getenv(s.variable))}
	if c.accessKey == "" || strings.ContainsAny(c.accessKey, "\r\n") {
		return nil, fmt.Errorf("type the key, or save it in the variable %s", s.variable)
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	b, err := c.request(ctx, "GET", s.list, nil)
	if err != nil {
		return nil, err
	}
	var x struct {
		Data   []struct{ ID string }
		Models []struct {
			Name                       string
			SupportedGenerationMethods []string
		}
	}
	json.Unmarshal(b, &x)
	ids := []string{}
	for _, m := range x.Data {
		ids = append(ids, m.ID)
	}
	for _, m := range x.Models {
		if strings.Contains(strings.Join(m.SupportedGenerationMethods, " "), "generateContent") {
			ids = append(ids, strings.TrimPrefix(m.Name, "models/"))
		}
	}
	for _, id := range ids {
		if s.usable.MatchString(id) && !notWriters.MatchString(id) {
			m := c
			m.model = id
			r = append(r, m)
		}
	}
	if len(r) == 0 {
		return nil, fmt.Errorf("that %s key gives access to no text model", s.company)
	}
	return r, nil
}
