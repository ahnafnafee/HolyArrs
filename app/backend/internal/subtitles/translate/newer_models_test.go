package translate

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// strictServer answers like a model that thinks first: it refuses the given
// fields one by one, takes no limit over most, and its thinking uses up the
// answer's token limit. It returns the sampling and limit fields of every call.
func strictServer(t *testing.T, thinking, most int, refuse map[string]string) (*OpenAI, *[]map[string]float64) {
	t.Helper()
	calls := &[]map[string]float64{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("body: %v", err)
			return
		}
		got := map[string]float64{}
		for _, f := range []string{"temperature", "max_tokens", "max_completion_tokens"} {
			if body[f] != nil {
				var v float64
				_ = json.Unmarshal(body[f], &v)
				got[f] = v
			}
		}
		*calls = append(*calls, got)
		limit := int(max(got["max_tokens"], got["max_completion_tokens"]))
		for _, f := range []string{"max_tokens", "temperature"} {
			if why := refuse[f]; why != "" && body[f] != nil {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": why}})
				return
			}
		}
		if limit > most {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"the limit is too large"}}`))
			return
		}
		var msgs []chatMessage
		_ = json.Unmarshal(body["messages"], &msgs)
		content, finish := msgs[1].Content, "stop"
		if thinking+len(content)/3 > limit && refuse["cut"] != "" {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": refuse["cut"]}})
			return
		}
		if thinking+len(content)/3 > limit {
			content, finish = "", "length"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}, "finish_reason": finish}}})
	}))
	t.Cleanup(srv.Close)
	return &OpenAI{URL: srv.URL + "/v1", Model: "lab-thinks"}, calls
}

const (
	claudeTemp = "`temperature` is deprecated for this model."
	openaiCap  = "Unsupported parameter: 'max_tokens' is not supported with this model. Use 'max_completion_tokens' instead."
	openaiFull = "Could not finish the message because max_tokens or model output limit was reached. Please try again with higher max_tokens."
	openaiTemp = "Unsupported value: 'temperature' does not support 0.2 with this model. Only the default (1) value is supported."
)

// Every kind of server translates the whole file with no more calls than it
// needs. One that refuses nothing and doesn't think gets the call it always got.
func TestOpenAI_NewerModels(t *testing.T) {
	noTemp := map[string]string{"temperature": claudeTemp}
	full := map[string]string{"max_tokens": openaiCap, "temperature": openaiTemp, "cut": openaiFull}
	both := map[string]string{"max_tokens": openaiCap, "temperature": openaiTemp}
	for _, c := range []struct {
		name           string
		thinking, most int
		refuse         map[string]string
		calls          int
		last           map[string]float64
	}{
		{"refuses nothing", 0, 1 << 20, nil, 1, map[string]float64{"temperature": 0.2, "max_tokens": 512}},
		{"no temperature", 0, 1 << 20, noTemp, 2, map[string]float64{"max_tokens": 512}},
		{"no temperature, small limit", 0, 4096, noTemp, 2, map[string]float64{"max_tokens": 512}},
		{"no temperature, thinks", 6000, 1 << 20, noTemp, 3, map[string]float64{"max_tokens": maxAnswer}},
		{"thinks, refuses nothing", 6000, 1 << 20, nil, 2, map[string]float64{"temperature": 0.2, "max_tokens": maxAnswer}},
		{"new limit name, thinks, refuses when full", 6000, 1 << 20, full, 4, map[string]float64{"max_completion_tokens": maxAnswer}},
		{"new limit name, thinks", 6000, 1 << 20, both, 4, map[string]float64{"max_completion_tokens": maxAnswer}},
	} {
		cl, calls := strictServer(t, c.thinking, c.most, c.refuse)
		res, err := Run(context.Background(), cl, job(2))
		if err != nil || res.Translated != 2 || len(*calls) != c.calls || !maps.Equal((*calls)[len(*calls)-1], c.last) {
			t.Errorf("%s: translated %d of 2, err=%v, calls=%v", c.name, res.Translated, err, *calls)
		}
		// What was learned holds for the rest of the file.
		n := len(*calls)
		if res, err = Run(context.Background(), cl, job(100)); err != nil || res.Translated != 100 || len(*calls) != n+3 {
			t.Errorf("%s: translated %d of 100, err=%v, calls=%v", c.name, res.Translated, err, (*calls)[n:])
		}
	}
}

// More room is tried once: a model that never finishes, or a server that takes
// no higher limit, ends the way it always did.
func TestOpenAI_MoreRoomTriedOnce(t *testing.T) {
	for _, most := range []int{4096, 1 << 20} {
		c, calls := strictServer(t, 1<<30, most, nil)
		_, err := Run(context.Background(), c, job(100))
		big := 0
		for _, got := range *calls {
			if got["max_tokens"] == maxAnswer {
				big++
			}
		}
		if KindOf(err) != KindCut || big != 1 || len(*calls) != maxFruitless+1 {
			t.Fatalf("limit %d: err=%v, %d big calls of %d", most, err, big, len(*calls))
		}
	}
}

// A busy server doesn't use up the try with more room, a server that stops
// taking the higher limit gets the normal one back, and a stopped run stops.
func TestOpenAI_MoreRoomInTrouble(t *testing.T) {
	old := wait
	wait = func(context.Context, time.Duration) error { return nil }
	t.Cleanup(func() { wait = old })
	fits := 0 // lines that fit without more room
	run := func(ctx context.Context, big func(n int, w http.ResponseWriter) bool) (Result, error) {
		n := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Limit    int           `json:"max_tokens"`
				Messages []chatMessage `json:"messages"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			content, finish := body.Messages[1].Content, "stop"
			if body.Limit == maxAnswer {
				if n++; big(n, w) {
					return
				}
			} else if (fits == 0 && n < 2) || (fits > 0 && strings.Count(content, `"n"`) > fits) {
				content, finish = "", "length"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}, "finish_reason": finish}}})
		}))
		defer srv.Close()
		return Run(ctx, &OpenAI{URL: srv.URL + "/v1", Model: "lab"}, job(100))
	}
	for _, code := range []int{http.StatusTooManyRequests, http.StatusBadGateway} {
		if res, err := run(context.Background(), func(n int, w http.ResponseWriter) bool {
			if n == 1 {
				w.WriteHeader(code)
			}
			return n == 1
		}); err != nil || res.Translated != 100 {
			t.Errorf("busy with %d: translated %d, err=%v", code, res.Translated, err)
		}
	}
	for _, code := range []int{http.StatusBadRequest, http.StatusPaymentRequired} {
		if res, err := run(context.Background(), func(n int, w http.ResponseWriter) bool {
			if n > 1 {
				w.WriteHeader(code)
			}
			return n > 1
		}); err != nil || res.Translated != 100 {
			t.Errorf("no more room with %d: translated %d, err=%v", code, res.Translated, err)
		}
	}
	// One that is always too busy for more room goes on with smaller chunks.
	fits = 10
	if res, err := run(context.Background(), func(_ int, w http.ResponseWriter) bool {
		w.WriteHeader(http.StatusTooManyRequests)
		return true
	}); err != nil || res.Translated != 100 {
		t.Errorf("always busy: translated %d, err=%v", res.Translated, err)
	}
	fits = 0
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := run(ctx, func(int, http.ResponseWriter) bool { cancel(); return true }); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped run: %v", err)
	}
}

// A server that keeps refusing is asked once more per field, never in a loop.
func TestOpenAI_RefusalsNeverLoop(t *testing.T) {
	for why, want := range map[string]int{claudeTemp: 2, openaiCap: 2, openaiCap + " No temperature either.": 3} {
		var n int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			n++
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": why}})
		}))
		c := &OpenAI{URL: srv.URL + "/v1", Model: "lab-no"}
		_, err := c.Translate(context.Background(), job(1).Batch)
		srv.Close()
		if KindOf(err) != KindRefused || n != want {
			t.Fatalf("%s: calls=%d err=%v", why, n, err)
		}
	}
}
