package accounts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The network search finds Silo by its own info page, and only Silo.
func TestProbeSilo(t *testing.T) {
	answer := func(code int, body string) string {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/v2/system/info" {
				http.NotFound(w, r)
				return
			}
			w.WriteHeader(code)
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(s.Close)
		return s.URL
	}
	c := &http.Client{}
	ctx := context.Background()
	if f, ok := probeSilo(ctx, c, answer(200, `{"server_version":"0.9.0","api_major":2}`)); !ok || f.Kind != ProviderSilo || f.Name != "Silo" {
		t.Fatalf("silo: %+v %v", f, ok)
	}
	for name, url := range map[string]string{
		"other api":  answer(200, `{"server_version":"1","api_major":1}`),
		"no version": answer(200, `{"api_major":2}`),
		"not json":   answer(200, `<html>hi</html>`),
		"refused":    answer(401, `{"server_version":"0.9.0","api_major":2}`),
		"other app":  httptest.NewServer(http.NotFoundHandler()).URL,
	} {
		if f, ok := probeSilo(ctx, c, url); ok {
			t.Fatalf("%s counted as Silo: %+v", name, f)
		}
	}
}
