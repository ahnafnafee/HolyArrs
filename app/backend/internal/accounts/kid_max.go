package accounts

import (
	"encoding/json"
	"net/http"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// KidMax is what the signed-in person may see: their age-rating limit
// (none for owners and admins) and the Library parts hidden from them
// (none for the owner, plugins and without sign-in).
func KidMax(r *http.Request) metadata.View {
	who, ok := webserver.From(r.Context())
	if !ok || who.Role == webserver.RoleOwner || who.IsPlugin() {
		return metadata.View{}
	}
	v := metadata.View{Hidden: who.HiddenParts}
	if who.Role == webserver.RoleMember {
		v.Max = who.MaxRating
	}
	return v
}

// hiddenParts scans a hidden_parts JSON list; a broken one hides nothing.
type hiddenParts struct{ to *[]string }

func (h hiddenParts) Scan(src any) error {
	var b []byte
	switch v := src.(type) {
	case string:
		b = []byte(v)
	case []byte:
		b = v
	}
	var got []string
	_ = json.Unmarshal(b, &got)
	*h.to = metadata.CleanHidden(got)
	return nil
}
