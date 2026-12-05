package downloads

import (
	"errors"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestFillNonASCIIHost(t *testing.T) {
	var d domain.Downloader
	err := fill(Input{Name: "q", Adapter: "qbittorrent", URL: "http://qbİt:8080"}, &d, true)
	if !errors.Is(err, ErrURL) || !strings.Contains(err.Error(), "xn--") {
		t.Fatalf("got %v", err)
	}
}
