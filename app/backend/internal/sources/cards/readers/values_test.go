package readers

import (
	"testing"
	"time"
)

func TestSizeReadsBothDecimalMarks(t *testing.T) {
	for in, want := range map[string]int64{
		"1.234,5 GB": 1234.5 * (1 << 30),
		"1.234.567":  1234567,
		"1,5 GB":     1.5 * (1 << 30),
		"1,234 KB":   1234 << 10,
		"1,234.5 MB": 1234.5 * (1 << 20),
	} {
		if got := Size(in); got != want {
			t.Errorf("Size(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestSlashedDates(t *testing.T) {
	day := func(y, m, d int) time.Time { return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC) }
	for _, c := range []struct {
		in, order string
		want      time.Time
	}{
		{"03/04/2025", "", day(2025, 4, 3)},
		{"03/04/2025", "mdy", day(2025, 3, 4)},
		{"12/31/2025", "", day(2025, 12, 31)},
		{"31/12/2025", "mdy", day(2025, 12, 31)},
		{"2025/12/31", "", day(2025, 12, 31)},
		{"2025-12-31 01:30 PM", "", day(2025, 12, 31).Add(13*time.Hour + 30*time.Minute)},
		{"31/02/2025", "", time.Time{}},
	} {
		if got := Date(c.in, c.order); !got.Equal(c.want) {
			t.Errorf("Date(%q, %q) = %v, want %v", c.in, c.order, got, c.want)
		}
	}
}
