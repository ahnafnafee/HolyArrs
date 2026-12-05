package library

import "testing"

// A set of Titles never shares a Job with the whole Library or with another set (#1132).
func TestRenameKey(t *testing.T) {
	all, one := renameKey(nil), renameKey([]int64{7})
	a, b := renameKey([]int64{3, 1, 3}), renameKey([]int64{1, 3})
	c := renameKey([]int64{1, 4})
	if all != "rename_files" || one != "rename_files:7" {
		t.Fatalf("all %q one %q", all, one)
	}
	if a != b {
		t.Fatalf("same set, order and repeats aside: %q %q", a, b)
	}
	for _, k := range []string{all, one, c} {
		if k == a {
			t.Fatalf("set key %q clashes", a)
		}
	}
}
