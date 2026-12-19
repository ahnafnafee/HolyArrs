package sources_test

import (
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

func init() { sources.SetNoDownloadWaited(downloads.NoDownloadWaitedSQL) }
