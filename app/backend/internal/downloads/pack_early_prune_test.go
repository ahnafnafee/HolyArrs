package downloads

import (
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestKeepEarlyMarksPrunesInactive(t *testing.T) {
	m := &Manager{early: map[int64]earlyMark{
		1: {at: time.Now()},
		2: {at: time.Now()},
	}}
	m.keepEarlyMarks([]domain.Download{{ID: 2}})
	if _, ok := m.early[1]; ok {
		t.Fatal("expected inactive download 1 to be pruned from m.early")
	}
	if _, ok := m.early[2]; !ok {
		t.Fatal("expected active download 2 to stay in m.early")
	}
	m.keepEarlyMarks(nil)
	if m.early != nil {
		t.Fatalf("expected m.early to be nil when no downloads are active, got %v", m.early)
	}
}
