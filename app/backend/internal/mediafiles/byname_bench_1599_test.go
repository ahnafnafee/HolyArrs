package mediafiles

import (
	"fmt"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A 10,000-episode show and a name that agrees with nothing: the worst case.
func BenchmarkMatchEpisodesByName1599(b *testing.B) {
	var eps []EpisodeRef
	for i := 0; i < 10000; i++ {
		eps = append(eps, EpisodeRef{ItemID: int64(i), Season: 1 + i/100, Episode: 1 + i%100, Name: fmt.Sprintf("Episode name number %d", i)})
	}
	p := releasename.Parse("Show.S05E10.Something.Else.Entirely.1080p.WEB-DL-GRP", releasename.Hints{})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		MatchEpisodes(p, "aired", eps)
	}
}
