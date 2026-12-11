package mediaservers

import (
	"context"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestPlexLabelsUnreadableNotWrittenBack(t *testing.T) {
	// A nil Linker would fail on any request, so returning nil means nothing was sent.
	var l *Linker
	if err := l.putPlexLabels(context.Background(), domain.MediaServer{}, plexItem{ratingKey: "1"}, []string{"a\uFFFD"}, []string{"b"}); err != nil {
		t.Fatal(err)
	}
	if err := l.dropPlexLabel(context.Background(), domain.MediaServer{}, plexItem{ratingKey: "1"}, []string{"a\uFFFD"}); err != nil {
		t.Fatal(err)
	}
}
