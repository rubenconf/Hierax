package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTheListThatThePageNames(t *testing.T) {
	mux := http.NewServeMux()
	give := func(route, kind, text string) {
		mux.HandleFunc("GET "+route, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", kind)
			w.Write([]byte(text))
		})
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()
	give("/{$}", "text/html", `<script src="/start.js"></script>`)
	give("/start.js", "text/javascript", `show({ url: "`+srv.URL+`/v2/swagger.json" })`)
	give("/v2/swagger.json", "application/json", `{"swagger":"2.0","basePath":"/v2","paths":{"/pet":{"post":{}},"/pet/{id}":{"delete":{}}}}`)
	r, err := Analyze(t.Context(), srv.URL, Options{})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, x := range r.Routes {
		if len(x.Methods) > 0 {
			found[x.Route] = x.Methods[0]
		}
	}
	if found["/v2/pet"] != "POST" || found["/v2/pet/{id}"] != "DELETE" {
		t.Error(found)
	}
}
