package metadata

import (
	"bytes"
	"compress/gzip"
	"io"
)

// packMin is the smallest answer worth compressing; shorter ones save
// nothing next to the row's own overhead.
const packMin = 512

// packMax bounds what one stored answer may grow to when read back, so a
// damaged row cannot fill memory.
const packMax = 64 << 20

// pack gzips body when that makes it smaller. Stored answers are JSON,
// which never starts with the gzip marker (0x1f 0x8b), so packed and plain
// rows live in one column and rows written before packing still read.
func pack(body []byte) []byte {
	if len(body) < packMin || isPacked(body) {
		return body
	}
	var b bytes.Buffer
	w, _ := gzip.NewWriterLevel(&b, gzip.BestSpeed)
	if _, err := w.Write(body); err != nil || w.Close() != nil || b.Len() >= len(body) {
		return body
	}
	return b.Bytes()
}

// unpack undoes pack; a plain row comes back as it is, and a row that
// cannot be read is reported as missing so it is fetched again.
func unpack(body []byte) ([]byte, bool) {
	if !isPacked(body) {
		return body, true
	}
	r, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, false
	}
	defer r.Close()
	out, err := io.ReadAll(io.LimitReader(r, packMax+1))
	if err != nil || len(out) > packMax {
		return nil, false
	}
	return out, true
}

func isPacked(b []byte) bool { return len(b) > 2 && b[0] == 0x1f && b[1] == 0x8b }
