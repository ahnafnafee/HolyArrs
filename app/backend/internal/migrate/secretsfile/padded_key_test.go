package secretsfile

import (
	"context"
	"testing"
)

// A key padded in the file is stored without the padding, so applying the
// same file again changes nothing and does not pause the downloader.
func TestPaddedKeyApplyIsIdempotent(t *testing.T) {
	ctx := context.Background()
	d := deps(t)
	f := parse(t, "version: 1\nsabnzbd:\n  address: http://sabnzbd:8080\n  api_key: \"  padded-key  \"\n  allow_local_network: true\n")
	if ls := Apply(ctx, d, f, false); !AllOK(ls) {
		t.Fatalf("import: %v", ls)
	}
	again := Apply(ctx, d, f, true)
	if !AllOK(again) || results(again)["sabnzbd"] != Unchanged {
		t.Fatalf("repeat: %v", again)
	}
}

// A blank-only signing secret is no secret: re-applying it after a real one
// settles once, as an empty one does, and a padded one is stored trimmed.
func TestWebhookSecretBlankOrPaddedSettles(t *testing.T) {
	ctx := context.Background()
	d := deps(t)
	hook := func(sec string) *File {
		return parse(t, "version: 1\nwebhook:\n  url: https://hooks.example.com/x\n  signing_secret: \""+sec+"\"\n")
	}
	for _, sec := range []string{" k ", "k", "   "} {
		if ls := Apply(ctx, d, hook(sec), false); !AllOK(ls) {
			t.Fatalf("apply %q: %v", sec, ls)
		}
		if again := Apply(ctx, d, hook(sec), true); results(again)["webhook"] != Unchanged {
			t.Fatalf("repeat %q: %v", sec, again)
		}
	}
}
