package model

import "testing"

func TestSameClientNonASCIIHost(t *testing.T) {
	a := Downloader{Adapter: "qbittorrent", URL: "http://qbit:8080"}
	if SameClient(a, Downloader{Adapter: "qbittorrent", URL: "http://qbİt:8080"}) {
		t.Fatal("a non-ASCII host matched the saved ASCII host")
	}
	if !SameClient(a, Downloader{Adapter: "qbittorrent", URL: "http://QBIT:8080/"}) {
		t.Fatal("plain addresses changed")
	}
}
