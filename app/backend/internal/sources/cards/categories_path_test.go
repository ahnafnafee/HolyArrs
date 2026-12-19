package cards

import "testing"

// A list of category ids in a path is sent as the site writes it, 8,9, while
// each value and the search words stay escaped.
func TestCategoriesInPathKeepPlainCommas(t *testing.T) {
	c := &Card{Categories: map[string][]string{"movie": {"8", "9"}, "tv": {"26"}}}
	r := &Request{Path: "/list/categories/{categories}/query/{text}?c={categories}"}
	for _, tc := range []struct {
		q    Query
		want string
	}{
		{Query{Text: "a, b #1?", Kind: "movie"}, "https://x.test/list/categories/8,9/query/a%2C%20b%20%231%3F?c=8,9"},
		{Query{Kinds: []string{"movie", "tv"}, Text: "x"}, "https://x.test/list/categories/8,9,26/query/x?c=8,9,26"},
	} {
		b, err := c.Build(r, "https://x.test", tc.q)
		if err != nil || b.URL != tc.want {
			t.Errorf("%+v: got %s want %s (%v)", tc.q, b.URL, tc.want, err)
		}
	}
}
