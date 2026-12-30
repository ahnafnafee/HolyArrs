package sites

import (
	"context"
	"net/http/httptest"
	"testing"
)

// A subtitle is known by its number, whatever the site puts behind the link,
// and a download works with the settings of the moment, also for an older link.
func TestSubdlKnowsASubtitleByItsNumber(t *testing.T) {
	f := subdlFake()
	f.AccountLinks, f.Quota = true, 9
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	ctx := context.Background()
	site := func() Site {
		s, err := New("subdl", Config{Name: "subdl", URL: srv.URL + "/api/v1", Key: f.Key, GapMS: 1, AllowLocal: true})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	find := func() Candidate {
		got, err := site().Search(ctx, Query{Kind: "movie", Title: "The Lantern", Year: 2010, Languages: []string{"en"}})
		if err != nil || len(got) != 1 {
			t.Fatalf("%+v %v", got, err)
		}
		return got[0]
	}
	before := find()
	if before.Key != "3197-3290" || before.Link != "/subtitle/3197-3290.zip" {
		t.Fatalf("id %q, link %q", before.Key, before.Link)
	}
	f.Key = "another made-up&key=1"
	if after := find(); after.Key != before.Key || after.Link != before.Link {
		t.Fatalf("the id changed: %+v", after)
	}
	for _, link := range []string{before.Link, before.Link + "?api_key=" + fakeKey, before.Link + "?"} {
		if _, err := site().Download(ctx, Candidate{Link: link}); err != nil {
			t.Errorf("download %s: %v", link, err)
		}
	}
	if _, err := site().Download(ctx, Candidate{Link: "?api_key=x"}); kindOf(err) != KindUnreadable {
		t.Errorf("no path: %v", err)
	}
}
