package sources

import (
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestViaOf(t *testing.T) {
	cases := map[string]map[string]string{
		"":         nil,
		"jackett":  {extraBridge: "3"},
		"prowlarr": {"old_app": "sonarr"},
	}
	for want, extra := range cases {
		if got := viaOf(domain.Source{Extra: extra}); got != want {
			t.Errorf("viaOf(%v) = %q, want %q", extra, got, want)
		}
	}
}
