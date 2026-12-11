package main

import (
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/storage"
)

// newStorage builds the Storage service over the pieces it measures and clears.
func newStorage(s *database.Store, lib *library.Service) *storage.Service {
	st := &storage.Service{Store: s}
	if lib != nil && lib.Artwork != nil {
		st.Artwork, st.SetArtworkCap = lib.Artwork, lib.Artwork.SetCap
	}
	return st
}
