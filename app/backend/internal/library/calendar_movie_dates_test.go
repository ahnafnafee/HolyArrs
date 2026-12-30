package library

import (
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestMovieDetailsCarriesReleaseDates(t *testing.T) {
	t.Parallel()
	cinema := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	digital := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	physical := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	ti := mediafiles.Title{
		ID:           42,
		CinemaDate:   &cinema,
		DigitalDate:  &digital,
		PhysicalDate: &physical,
	}
	var e CalendarEntry
	movieDetails(&e, ti, nil)

	if e.CinemaDate == nil || !e.CinemaDate.Equal(cinema) {
		t.Fatalf("CinemaDate = %v, want %v", e.CinemaDate, cinema)
	}
	if e.DigitalDate == nil || !e.DigitalDate.Equal(digital) {
		t.Fatalf("DigitalDate = %v, want %v", e.DigitalDate, digital)
	}
	if e.PhysicalDate == nil || !e.PhysicalDate.Equal(physical) {
		t.Fatalf("PhysicalDate = %v, want %v", e.PhysicalDate, physical)
	}
	if e.HomeDate == nil || !e.HomeDate.Equal(physical) {
		t.Fatalf("HomeDate = %v, want %v", e.HomeDate, physical)
	}
}
