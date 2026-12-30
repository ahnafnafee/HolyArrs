package mediafiles

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// groupList is a release group alternation of exactly size bytes, shaped
// like the long ones Dictionarry's formats hold. Its last name is LASTGRP,
// so a match has to try every other one first.
func groupList(size int) string {
	const head, tail = `^(?:`, `LASTGRP)$`
	var b strings.Builder
	b.WriteString(head)
	for i := 0; b.Len()+len(tail)+16 <= size; i++ {
		b.WriteString("Grp" + strconv.Itoa(1000+i) + "|")
	}
	b.WriteString(strings.Repeat("q", size-b.Len()-len(tail)-1) + "|" + tail)
	return b.String()
}

// TestPatternLimits: a release group pattern holds up to 2000 bytes and
// every other pattern up to 1000, counted in bytes, and the refusal gives
// the pattern's length and the limit. A synced trait and a hand-made one
// follow the same limits.
func TestPatternLimits(t *testing.T) {
	cases := []struct {
		kind  string
		value string
		limit int // 0 when the pattern is taken
	}{
		{"group", groupList(1000), 0},
		{"group", groupList(1001), 0},
		{"group", groupList(2000), 0},
		{"group", groupList(2001), 2000},
		{"name", groupList(1000), 0},
		{"name", groupList(1001), 1000},
		{"name", groupList(2000), 1000},
		{"name", groupList(2001), 1000},
		{"edition", groupList(1000), 0},
		{"edition", groupList(1001), 1000},
		{"edition", groupList(2000), 1000},
		{"edition", groupList(2001), 1000},
		// Bytes, not characters: é takes two.
		{"name", strings.Repeat("é", 500), 0},
		{"name", strings.Repeat("é", 501), 1000},
		{"group", strings.Repeat("é", 1000), 0},
		{"group", strings.Repeat("é", 1001), 2000},
	}
	for _, c := range cases {
		n := len(c.value)
		_, err := CompileSpecPattern(c.kind, c.value)
		_, hand := CheckOwnSpecs([]OwnSpec{{Kind: c.kind, Value: c.value}})
		if c.limit == 0 {
			if err != nil || hand != nil {
				t.Errorf("%s of %d bytes refused: %v / %v", c.kind, n, err, hand)
			}
			continue
		}
		want := "the pattern is " + strconv.Itoa(n) + " bytes long; the limit is " + strconv.Itoa(c.limit)
		if err == nil || err.Error() != want {
			t.Errorf("%s of %d bytes: %v, want %q", c.kind, n, err, want)
		}
		var field *FieldError
		if want = "Condition 1: " + want + "."; !errors.As(hand, &field) || field.Field != "specs" || field.Text != want {
			t.Errorf("%s of %d bytes by hand: %v, want %q", c.kind, n, hand, want)
		}
	}
}

// TestLongGroupPatternJudges: the traits read at start (and after a backup
// is put back) take a 2000-byte group pattern beside a title pattern, and
// a trait with a pattern over its limit never matches.
func TestLongGroupPatternJudges(t *testing.T) {
	t.Cleanup(func() { SetOwnTraits(nil) })
	trait := func(id int64, group, name string) OwnTrait {
		return OwnTrait{Meta: database.Meta{ID: id}, Name: "t", Match: "name", Source: "import", Specs: []OwnSpec{
			{Name: "tier", Kind: "group", Value: group, Required: true},
			{Name: "x265", Kind: "name", Value: name, Required: true},
		}}
	}
	SetOwnTraits([]OwnTrait{
		trait(1, groupList(1001), `\bx265\b`),
		trait(2, groupList(2000), `\bx265\b`),
		trait(3, groupList(2001), `\bx265\b`),
		trait(4, groupList(2000), groupList(1001)),
	})
	p := releasename.Parse("Film.2020.1080p.WEB-DL.x265-LASTGRP", releasename.Hints{})
	for id, want := range map[int64]bool{1: true, 2: true, 3: false, 4: false} {
		if ok, why := ownMatches(id, p); ok != want {
			t.Errorf("trait %d = %v (%s), want %v", id, ok, why, want)
		}
	}
	if ok, why := ownMatches(2, releasename.Parse("Film.2020.1080p.WEB-DL.x265-OTHER", releasename.Hints{})); ok {
		t.Errorf("a group not in the list fit: %s", why)
	}
}
