package downloads

import "net"

// The test Releases link to http://fake-indexer/, which no resolver knows. A
// qBittorrent grab reads that link first, and on Windows the failed lookup of a
// one-word name takes about 3 seconds, on nearly every test here. An address
// without a port gives the same failed read at once, as a plain failure and not
// a refused address. fakeDNS swaps this out and puts it back.
func init() {
	grabDial = func(addr string) string {
		if host, _, err := net.SplitHostPort(addr); err == nil && host == "fake-indexer" {
			return "fake-indexer"
		}
		return addr
	}
}
