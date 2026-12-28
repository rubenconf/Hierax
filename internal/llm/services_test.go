package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var responses = map[string]struct{ header, val, models, route, good, cutOff string }{
	"Claude": {"X-Api-Key", "invented", `{"data":[{"type":"model","id":"claude-a"}]}`, "/messages",
		`{"content":[{"type":"thinking","thinking":""},{"type":"text","text":"{}"}],"stop_reason":"end_turn"}`, `{"content":[{"type":"text","text":"{"}],"stop_reason":"max_tokens"}`},
	"ChatGPT": {"Authorization", "Bearer invented", `{"data":[{"id":"gpt-9-a"},{"id":"gpt-9-audio"},{"id":"whisper-1"}]}`, "/chat/completions",
		`{"choices":[{"finish_reason":"stop","message":{"content":"{}"}}]}`, `{"choices":[{"finish_reason":"length","message":{"content":"{"}}]}`},
	"Gemini": {"X-Goog-Api-Key", "invented", `{"models":[{"name":"models/gemini-a","supportedGenerationMethods":["generateContent"]},{"name":"models/gemini-b","supportedGenerationMethods":["embedContent"]}]}`, "/models/gemini-a:generateContent",
		`{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"{}"}]}}]}`, `{"candidates":[{"finishReason":"MAX_TOKENS","content":{"parts":[{"text":"{"}]}}]}`},
}

func TestConnectKey(t *testing.T) {
	for mark, x := range responses {
		t.Run(mark, func(t *testing.T) {
			reply := x.good
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get(x.header) != x.val {
					w.WriteHeader(401)
				} else if r.Method == "GET" {
					io.WriteString(w, x.models)
				} else if b, _ := io.ReadAll(r.Body); r.URL.Path == x.route && strings.Contains(string(b), `"properties"`) {
					io.WriteString(w, reply)
				}
			}))
			defer s.Close()
			before := services[mark]
			defer func() { services[mark] = before }()
			other := before
			other.base = s.URL
			services[mark] = other

			t.Setenv(before.variable, "")
			if _, err := ConnectKey(context.Background(), mark, ""); err == nil {
				t.Error("without a key it does not connect")
			}
			if _, err := ConnectKey(context.Background(), mark, "another"); err == nil || strings.Contains(err.Error(), "another") {
				t.Errorf("bad key: %v", err)
			}
			ms, err := ConnectKey(context.Background(), mark, "invented")
			if err != nil || len(ms) != 1 || ms[0].Company() != before.company || strings.Contains(ms[0].Name(), "invented") {
				t.Fatalf("models = %v, %v", ms, err)
			}
			if b, err := ms[0].Ask(context.Background(), "s", "t", `{"properties":{}}`); err != nil || string(b) != "{}" {
				t.Errorf("response = %s, %v", b, err)
			}
			reply = x.cutOff
			if _, err := ms[0].Ask(context.Background(), "s", "t", `{"properties":{}}`); err == nil {
				t.Error("a response cut short is not valid")
			}
		})
	}
}

func TestLMStudio(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			fmt.Fprint(w, `{"data":[{"id":"qwen-coder"},{"id":"text-embedding-x"}]}`)
			return
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{}"}}]}`)
	}))
	defer s.Close()
	ms := fromLMStudio(s.URL + "/v1")
	if len(ms) != 1 || ms[0].Name() != "LM Studio (qwen-coder)" || ms[0].Company() != "" {
		t.Fatalf("models = %+v", ms)
	}
	if b, err := ms[0].Ask(context.Background(), "s", "t", `{}`); err != nil || string(b) != "{}" {
		t.Errorf("%s, %v", b, err)
	}
}

func TestOllama(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Model  string
			Format json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&q) != nil || q.Model != "small" || len(q.Format) == 0 {
			w.Write([]byte(`{"error":"bad request"}`))
			return
		}
		w.Write([]byte(`{"message":{"content":"{\"title\":\"x\"}"}}`))
	}))
	defer s.Close()
	if b, err := (Ollama{s.URL, "small"}).Ask(context.Background(), "", "", `{}`); err != nil || string(b) != `{"title":"x"}` {
		t.Errorf("%s %v", b, err)
	}
	if _, err := (Ollama{s.URL, "other"}).Ask(context.Background(), "", "", `{}`); err == nil || !strings.Contains(err.Error(), "bad request") {
		t.Errorf("error = %v", err)
	}
}
