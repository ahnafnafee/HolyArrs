package sources

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// A bridge key typed through the API loses the whitespace around it, and a
// key of only whitespace counts as no key.
func TestCleanBridgeTrimsKey(t *testing.T) {
	for _, kind := range []string{BridgeKindJackett, BridgeKindProwlarr} {
		in := bridgeBody{Kind: kind, URL: "http://bridge.example:9117", CallbackURL: "http://holyarrs.example:6262", Key: " \tk3y\n"}
		if !cleanBridge(httptest.NewRecorder(), &in) || in.Key != "k3y" {
			t.Errorf("%s: key %q", kind, in.Key)
		}
		blank := bridgeBody{Kind: kind, URL: "http://bridge.example:9117", CallbackURL: "http://holyarrs.example:6262", Key: " \t\n"}
		rec := httptest.NewRecorder()
		if cleanBridge(rec, &blank) || rec.Code != http.StatusBadRequest {
			t.Errorf("%s: blank key passed, code %d", kind, rec.Code)
		}
	}
}
