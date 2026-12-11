package downloads

import (
	"errors"
	"testing"
)

func TestWindowsDownloadMount(t *testing.T) {
	t.Setenv("HOLYARRS_WINDOWS_DOWNLOADS_MOUNT", `F:\Torrent\HolyArrs Downloads|/downloads/qbittorrent`)
	for input, want := range map[string]string{
		`f:/torrent/holyarrs downloads/Manual/Models`: "/downloads/qbittorrent/Manual/Models",
		`F:\Torrent\HolyArrs Downloads\`:              "/downloads/qbittorrent",
		"Manual/Models":                               "Manual/Models",
		"/downloads/qbittorrent/Manual":               "/downloads/qbittorrent/Manual",
	} {
		got, err := windowsDownloadPath(input)
		if err != nil || got != want {
			t.Errorf("windowsDownloadPath(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{
		`E:\Downloads`, `F:\Torrent\HolyArrs Downloads2`, `F:\Torrent\HolyArrs Downloads\..\Other`,
		`F:\Torrent\HolyArrs Downloads\.. \Other`, `\\server\share`,
	} {
		if _, err := windowsDownloadPath(input); !errors.Is(err, errWindowsDownloadFolder) {
			t.Errorf("windowsDownloadPath(%q) = %v; want mount error", input, err)
		}
	}
	if got := displayWindowsDownloadPath("/downloads/qbittorrent/Manual/Models/"); got != `F:\Torrent\HolyArrs Downloads\Manual\Models` {
		t.Errorf("displayWindowsDownloadPath = %q", got)
	}
	if got := displayWindowsDownloadPath("/downloads/qbittorrent-other"); got != "" {
		t.Errorf("displayWindowsDownloadPath on a different mount = %q", got)
	}
}
