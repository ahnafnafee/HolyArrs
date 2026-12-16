package cards

import (
	"strings"
	"testing"
)

const good = `{"format":1,"id":"demo","name":"Demo","about":"A test site.","languages":["en"],"kinds":["movie","tv"],
"private":false,"addresses":["https://demo.example"],"sign_in":{"type":"none"},
"pacing":{"gap_ms":2000,"per_hour":100,"timeout_ms":20000},
"search":{"path":"/s?q={text}&imdb={imdb}&cat={category}"},
"categories":{"movie":["2000"],"tv":["5000","5040"]},
"reader":{"type":"json","items":"r","fields":{"title":"t","link":"l"}},"maintainers":["someone"]}`

func TestGoodCard(t *testing.T) {
	c, err := Parse([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.Build(&c.Search, c.Addresses[0], Query{Text: "the thing", Kind: "tv"})
	if err != nil {
		t.Fatal(err)
	}
	if b.Method != "GET" || b.URL != "https://demo.example/s?q=the+thing&cat=5000" {
		t.Fatalf("unused {imdb} should drop out: %s", b.URL)
	}
	b, _ = c.Build(&c.Search, c.Addresses[0], Query{Text: "x", IMDb: "tt113277", Kind: "movie"})
	if !strings.Contains(b.URL, "imdb=tt0113277") {
		t.Fatalf("imdb padded to 7 digits: %s", b.URL)
	}
}

func TestBodySlotsKeepTypes(t *testing.T) {
	s := strings.Replace(good, `"search":{"path":"/s?q={text}&imdb={imdb}&cat={category}"}`,
		`"search":{"method":"POST","path":"/v1","body":{"query":"{text}","size":100,"categories":"{categories}","imdb":"{imdb}"}}`, 1)
	c, err := Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := c.Build(&c.Search, c.Addresses[0], Query{Text: "123", Kind: "tv"})
	if string(b.Body) != `{"categories":[5000,5040],"query":"123","size":100}` {
		t.Fatalf("%s", b.Body)
	}
	if b.Headers["Content-Type"] != "application/json" {
		t.Fatal("content type")
	}
}

func TestEscapingAndTypes(t *testing.T) {
	s := strings.Replace(good, `"search":{"path":"/s?q={text}&imdb={imdb}&cat={category}"}`,
		`"search":{"method":"POST","path":"/find/{text}?q={text}","body":{"q":"{text}","cat":"{category}","season":"{season}"}}`, 1)
	c, err := Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := c.Build(&c.Search, c.Addresses[0], Query{Text: "big buck", Kind: "movie", Season: 2})
	if b.URL != "https://demo.example/find/big%20buck?q=big+buck" {
		t.Fatalf("url %s", b.URL)
	}
	if string(b.Body) != `{"cat":2000,"q":"big buck","season":2}` {
		t.Fatalf("body %s", b.Body)
	}
}

func TestRefusals(t *testing.T) {
	cases := map[string][2]string{
		"unknown key":        {`"private":false`, `"private":false,"colour":"red"`},
		"bad id":             {`"id":"demo"`, `"id":"Demo Site"`},
		"http address":       {`https://demo.example"`, `http://demo.example"`},
		"unknown slot":       {`{text}&imdb`, `{text}&x={year}&imdb`},
		"no text slot":       {`q={text}&imdb={imdb}&`, `q=1&`},
		"key without slot":   {`{"type":"none"}`, `{"type":"key"}`},
		"private no sign-in": {`"private":false`, `"private":true`},
		"too fast":           {`"gap_ms":2000`, `"gap_ms":10`},
		"category kind":      {`"tv":["5000","5040"]`, `"book":["1"]`},
		"no maintainers":     {`["someone"]`, `[]`},
		"reader":             {`"fields":{"title":"t","link":"l"}`, `"fields":{"title":"t"}`},
	}
	for name, c := range cases {
		s := strings.Replace(good, c[0], c[1], 1)
		if s == good {
			t.Fatalf("%s: replace did not apply", name)
		}
		if _, err := Parse([]byte(s)); err == nil {
			t.Errorf("%s: should be refused", name)
		}
	}
}
