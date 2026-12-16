package hooks

import "testing"

// A suggested sidebar place is one of HolyArrs' sections, or a new one with a
// short heading; weights go from 0 to 1000.
func TestCheckPagesSidebar(t *testing.T) {
	for in, ok := range map[string]bool{
		`{"section":"activity"}`:                                       true,
		`{"section":"activity","weight":0}`:                            true,
		`{"section":"live-tv","heading":"Live TV","section_weight":3}`: true,
		`{"section":"live-tv"}`:                                        false,
		`{"section":"Live TV","heading":"Live TV"}`:                    false,
		`{}`:                                 false,
		`{"section":"activity","weight":-1}`: false,
		`{"section":"tv","heading":"TV","section_weight":1001}`:                     false,
		`{"section":"tv","heading":"A heading far too long to fit in the sidebar"}`: false,
		`{"section":"activity","order":1}`:                                          false,
	} {
		_, err := CheckPages([]byte(`[{"id":"p","title":"P","file":"p.html","sidebar":` + in + `}]`))
		if (err == nil) != ok {
			t.Errorf("%s: %v", in, err)
		}
	}
}
