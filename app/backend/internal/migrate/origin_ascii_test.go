package migrate

import "testing"

// İ lower-cases to i, but the HTTP client dials xn--qbit-swc: the two must not
// count as one server, and an imported address may not carry such a name.
func TestOriginNonASCIIHost(t *testing.T) {
	if originOf("http://qbİt:8080") == originOf("http://qbit:8080") {
		t.Fatal("a non-ASCII host matched the saved ASCII host")
	}
	if hostURL("qbİt", 8080, false, "") != "" || webURL("http://qbİt:8080") != "" {
		t.Fatal("an imported address kept a non-ASCII host")
	}
	if originOf("HTTP://QBIT") != originOf("http://qbit:80") || hostURL("qbit", 8080, false, "") == "" {
		t.Fatal("plain addresses changed")
	}
}

func TestAddressKeysNonASCIIHost(t *testing.T) {
	if sameAddress("http://qbİt:8080") == sameAddress("http://qbit:8080") {
		t.Fatal("sameAddress matched a non-ASCII host")
	}
	if InstanceAddress("http://qbİt:8080") == InstanceAddress("http://qbit:8080") {
		t.Fatal("InstanceAddress matched a non-ASCII host")
	}
	a, _ := serverRoot("http://plİx:32400")
	b, _ := serverRoot("http://plix:32400")
	if a == b {
		t.Fatal("serverRoot matched a non-ASCII host")
	}
}
