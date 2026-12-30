package accounts

import "testing"

// Safe mode sends no custom CSS, so styles that hide the app can be switched off again; the text stays saved.
func TestSafeModeLeavesCustomCSSOff(t *testing.T) {
	f := gated(t, Options{SafeMode: true})
	own := ownerOf(t, f)
	if resp, out := own.do(t, f, "PUT", "/api/v1/settings/theme/css", `{"css":"body{display:none}"}`); resp.StatusCode != 200 {
		t.Fatalf("set: %d %s", resp.StatusCode, out)
	}
	if resp, css := call(t, client(t), "GET", f.srv.URL+"/api/v1/public/custom.css", "", nil); resp.StatusCode != 204 || css != "" {
		t.Fatalf("safe mode stylesheet: %d %q", resp.StatusCode, css)
	}
	if resp, out := own.do(t, f, "GET", "/api/v1/settings/theme/css", ""); resp.StatusCode != 200 || out == "" {
		t.Fatalf("saved text: %d %s", resp.StatusCode, out)
	}
}
