package downloads

import (
	"slices"
	"testing"
)

// An episode whose own name has the word "sample" is fetched and imported
// early like the others; a clip of it is not.
func TestPackEarlyTakesAnEpisodeNamedSample(t *testing.T) {
	w, m, id, queued := earlyWorld(t)
	w.exec(t, "UPDATE items SET name = 'The Free Sample' WHERE kind = 'episode' AND json_extract(numbers, '$.episode') = 1")
	w.fake.files[hash][0]["name"] = "Lab.Show.S01.1080p/Lab.Show.S01E01.The.Free.Sample.1080p.WEB.H264-GRP.mkv"
	look(t, w, m, id)
	if want := []string{"prio 0=7", "prio 1=6"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
	setFile(w, 0, 1, 7)
	look(t, w, m, id)
	if !slices.Equal(*queued, []int64{id}) {
		t.Fatalf("import asked for %v", *queued)
	}
}

func TestPackEarlySkipsAClipOfAnEpisodeNamedSample(t *testing.T) {
	w, m, id, queued := earlyWorld(t)
	w.exec(t, "UPDATE items SET name = 'The Free Sample' WHERE kind = 'episode' AND json_extract(numbers, '$.episode') = 1")
	w.fake.files[hash][0]["name"] = "Lab.Show.S01.1080p/Lab.Show.S01E01.The.Free.Sample.1080p.WEB.H264-GRP-sample.mkv"
	setFile(w, 0, 1, 1)
	look(t, w, m, id)
	if len(*queued) != 0 {
		t.Fatalf("a clip asked for an import: %v", *queued)
	}
}
