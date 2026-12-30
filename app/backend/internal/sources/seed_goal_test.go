package sources

import (
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestCleanSeedGoal(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	i := func(v int) *int { return &v }
	cases := []struct {
		name  string
		in    domain.SourceSeedGoal
		nil_  bool
		valid bool
	}{
		{"empty clears", domain.SourceSeedGoal{}, true, true},
		{"zeros clear", domain.SourceSeedGoal{Ratio: f(0), Minutes: i(0), PackMinutes: i(-5)}, true, true},
		{"ratio only", domain.SourceSeedGoal{Ratio: f(1.5)}, false, true},
		{"one year", domain.SourceSeedGoal{Minutes: i(525600)}, false, true},
		{"over a year", domain.SourceSeedGoal{PackMinutes: i(525601)}, false, false},
		{"zero pack ratio clears", domain.SourceSeedGoal{PackRatio: f(0)}, true, true},
		{"only a pack ratio", domain.SourceSeedGoal{PackRatio: f(1000)}, false, true},
		{"pack ratio over 1000", domain.SourceSeedGoal{PackRatio: f(1001)}, false, false},
		{"ratio over 1000", domain.SourceSeedGoal{Ratio: f(1001)}, false, false},
	}
	for _, c := range cases {
		g := CleanSeedGoal(c.in)
		if (g == nil) != c.nil_ {
			t.Errorf("%s: nil=%v", c.name, g == nil)
			continue
		}
		if g != nil && validSeedGoal(*g) != c.valid {
			t.Errorf("%s: valid=%v", c.name, !c.valid)
		}
	}
}
