package downloads

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
)

func torrentFileHash(b []byte) (string, error) {
	info, err := torrentFileInfo(b)
	if err != nil {
		return "", err
	}
	h := sha1.Sum(info)
	return hex.EncodeToString(h[:]), nil
}

// reviewFileHashes lets the picker find both legacy torrent IDs and the
// truncated SHA-256 IDs qBittorrent uses for v2 and hybrid torrents.
func reviewFileHashes(b []byte, v1 string) []string {
	info, err := torrentFileInfo(b)
	if err != nil {
		return []string{v1}
	}
	h := sha256.Sum256(info)
	return []string{v1, hex.EncodeToString(h[:sha1.Size])}
}

func torrentFileInfo(b []byte) ([]byte, error) {
	bad := errors.New("the Source did not return a valid torrent file")
	if len(b) < 2 || b[0] != 'd' {
		return nil, bad
	}
	var value func(int, int) (int, error)
	str := func(pos int) (int, int, error) {
		if pos >= len(b) {
			return 0, 0, bad
		}
		off := bytes.IndexByte(b[pos:], ':')
		if off <= 0 || off > 10 {
			return 0, 0, bad
		}
		for _, c := range b[pos : pos+off] {
			if c < '0' || c > '9' {
				return 0, 0, bad
			}
		}
		n, err := strconv.ParseUint(string(b[pos:pos+off]), 10, 32)
		start := pos + off + 1
		if err != nil || n > uint64(len(b)-start) {
			return 0, 0, bad
		}
		return start, start + int(n), nil
	}
	value = func(pos, depth int) (int, error) {
		if pos >= len(b) || depth > 32 {
			return 0, bad
		}
		switch b[pos] {
		case 'i':
			off := bytes.IndexByte(b[pos+1:], 'e')
			if off <= 0 || off > 20 {
				return 0, bad
			}
			if _, err := strconv.ParseInt(string(b[pos+1:pos+1+off]), 10, 64); err != nil {
				return 0, bad
			}
			return pos + off + 2, nil
		case 'l', 'd':
			dict := b[pos] == 'd'
			pos++
			for pos < len(b) && b[pos] != 'e' {
				var err error
				if dict {
					_, pos, err = str(pos)
					if err != nil {
						return 0, err
					}
				}
				pos, err = value(pos, depth+1)
				if err != nil {
					return 0, err
				}
			}
			if pos >= len(b) {
				return 0, bad
			}
			return pos + 1, nil
		default:
			_, end, err := str(pos)
			return end, err
		}
	}
	pos := 1
	var info []byte
	for pos < len(b) && b[pos] != 'e' {
		start, end, err := str(pos)
		if err != nil {
			return nil, err
		}
		key := b[start:end]
		pos = end
		end, err = value(pos, 1)
		if err != nil {
			return nil, err
		}
		if bytes.Equal(key, []byte("info")) {
			if info != nil || b[pos] != 'd' {
				return nil, bad
			}
			info = b[pos:end]
		}
		pos = end
	}
	if pos != len(b)-1 || b[pos] != 'e' || len(info) == 0 {
		return nil, bad
	}
	return info, nil
}

// torrentPrivate reports a torrent whose info dictionary says private=1.
func torrentPrivate(b []byte) bool {
	v, end, err := bdecode(b, 0, 0)
	if err != nil || v.kind != 'd' || end != len(b) {
		return false
	}
	for _, kv := range v.d {
		if string(kv.key) != "info" || kv.val.kind != 'd' {
			continue
		}
		for _, x := range kv.val.d {
			if string(x.key) == "private" {
				return x.val.kind == 'i' && x.val.i == 1
			}
		}
	}
	return false
}
