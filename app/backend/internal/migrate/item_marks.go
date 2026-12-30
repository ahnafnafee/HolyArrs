package migrate

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// originOf is scheme://host:port in lower case (A-Z only, see outbound.Origin),
// with the default port filled.
func originOf(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" {
		return ""
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[strings.ToLower(u.Scheme)]
	}
	return outbound.LowerASCII(u.Scheme + "://" + u.Hostname() + ":" + port)
}

// personName is an old-app person's name made fit to store here; a name with
// hidden characters (such as the mark a deleted person's name carries)
// becomes imported-user.
func personName(s string) string {
	return accounts.NewPersonName(s, "imported-user", 64)
}

// carriedKeyMark names one stored secret: its id plus a short hash of its sealed
// value, which differs for every new secret (fresh nonce) even at a reused id.
func carriedKeyMark(id int64, sealed string) string {
	h := sha256.Sum256([]byte(sealed))
	return strconv.FormatInt(id, 10) + ":" + hex.EncodeToString(h[:8])
}

// partOf is the part an item belongs to ("" for the core).
func partOf(it Item) string {
	kind := ""
	switch {
	case it.Folder != nil:
		kind = it.Folder.Kind
	case it.Title != nil:
		kind = it.Title.Kind
	case it.NeverAdd != nil:
		kind = it.NeverAdd.Kind
	case it.Collection != nil:
		kind = "movie"
	case it.OutsideList != nil:
		kind = it.OutsideList.titleKind()
	case it.FileRules != nil:
		kind = it.FileRules.Kind
	case it.TurnDown != nil:
		kind = it.TurnDown.Kind
	case it.Protocol != nil:
		return it.Protocol.Part
	case it.Subtitles != nil:
		return "subtitles"
	case it.Ask != nil:
		return "wishlist"
	}
	return map[string]string{"movie": "movies", "show": "shows", "music": "music", "artist": "music"}[kind]
}
