package requests

import (
	"context"
	"net/http"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// PersonOf is the signed-in person as Requests sees them. Without sign-in
// (tests) it is user 1 with every right, named by ownerName (nil: no name).
func PersonOf(r *http.Request, kidMax func(*http.Request) metadata.View, ownerName func(context.Context) string) Person {
	who, ok := webserver.From(r.Context())
	if !ok {
		var name string
		if ownerName != nil {
			name = ownerName(r.Context())
		}
		return Person{UserID: 1, Name: name, AutoApprove: true, AutoApproveShows: true, AutoApproveFourK: true, NoLimit: true, Owner: true}
	}
	p := Person{UserID: who.UserID, Name: who.Name, AutoApprove: who.Has(webserver.PermAutoApprove), AutoApproveShows: who.Has(webserver.PermAutoApproveShows), AutoApproveFourK: who.Has(webserver.PermAutoApproveFourK), NoFourK: !who.Has(webserver.PermAskFourK), NoLimit: who.Has(webserver.PermApprove), Owner: who.Role == webserver.RoleOwner}
	if kidMax != nil {
		v := kidMax(r)
		p.MaxRating, p.Hidden = v.Max, v.Hidden
	}
	return p
}
