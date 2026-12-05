package arrapi

import "testing"

func TestCheckHookURLNonASCIIHost(t *testing.T) {
	if checkHookURL("http://hooks.examplİ.com/x") {
		t.Fatal("a non-ASCII host was accepted")
	}
	if !checkHookURL("http://hooks.example.com/x") {
		t.Fatal("plain address refused")
	}
}
