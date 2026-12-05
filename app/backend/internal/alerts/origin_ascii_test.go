package alerts

import (
	"errors"
	"strings"
	"testing"
)

func TestOriginNonASCIIHost(t *testing.T) {
	if originOf("https://ntfy.examplİ.com") == originOf("https://ntfy.examplI.com") {
		t.Fatal("a non-ASCII host matched the saved ASCII host")
	}
	if CheckWebhookURL("https://hooks.examplİ.com/x", true) == nil || CheckWebhookURL("https://hooks.examplİ.com/x", false) == nil {
		t.Fatal("a non-ASCII host was accepted")
	}
	if CheckWebhookURL("https://hooks.example.com/x", false) != nil {
		t.Fatal("plain address refused")
	}
}

func TestDiscordURLNonASCIIHost(t *testing.T) {
	for _, local := range []bool{false, true} {
		err := CheckDiscordURL("https://dİscord.com/api/webhooks/1/x", local)
		if !errors.Is(err, ErrURL) || !strings.Contains(err.Error(), "xn--") {
			t.Fatalf("allowLocal=%v: got %v", local, err)
		}
	}
	if CheckDiscordURL("https://discord.com/api/webhooks/1/x", false) != nil {
		t.Fatal("plain address refused")
	}
	if err := CheckWebhookURL("https://hooks.examplİ.com/x", true); !errors.Is(err, ErrHook) || !strings.Contains(err.Error(), "xn--") {
		t.Fatalf("got %v", err)
	}
}
