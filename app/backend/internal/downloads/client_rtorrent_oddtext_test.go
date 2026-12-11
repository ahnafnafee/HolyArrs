package downloads

import "testing"

func TestXMLRPCOddTextKeepsEveryRow(t *testing.T) {
	for _, odd := range []string{"\uFFFE", "\uFFFF", "\x01", "\xff", "&#65534;", "&#xFFFF;", "&#x110000;", "&#1;"} {
		v, err := xmlrpcResponse([]byte(`<methodResponse><params><param><value><array><data><value><string>a` + odd +
			`</string></value><value><string>good</string></value></data></array></value></param></params></methodResponse>`))
		rows, _ := v.([]any)
		if err != nil || len(rows) != 2 || rows[1] != "good" {
			t.Errorf("%q: %v %v", odd, v, err)
		}
	}
}
