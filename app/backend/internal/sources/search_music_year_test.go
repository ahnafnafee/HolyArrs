package sources

import "testing"

func TestMusicSearchYearRequiresCapability(t *testing.T) {
	for _, year := range []int{0, 2000} {
		for _, supported := range []bool{false, true} {
			params := []string{"artist", "album"}
			if supported {
				params = append(params, "year")
			}
			caps := Caps{MusicSearch: true, Params: map[string][]string{"music": params}}
			v, ids, err := searchValues(Query{Music: true, Artist: "Artist", Album: "Album", Year: year}, caps, true)
			want := ""
			if supported && year > 0 {
				want = "2000"
			}
			if ids != (want != "") {
				t.Fatalf("year=%d supported=%v: ids=%v, want a retry without the year exactly when it is sent", year, supported, ids)
			}
			if w, _, _ := searchValues(Query{Music: true, Artist: "Artist", Album: "Album", Year: year}, caps, false); w.Get("year") != "" {
				t.Fatalf("the retry by words still sends the year: %v", w)
			}
			if err != nil || v.Get("year") != want || v.Get("artist") != "Artist" || v.Get("album") != "Album" {
				t.Fatalf("year=%d supported=%v: %v, %v", year, supported, v, err)
			}
		}
	}
}
