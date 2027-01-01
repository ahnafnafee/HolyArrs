package subtext

import "testing"

func TestEnglishOCRCorrectsOnlyKnownTypos(t *testing.T) {
	input := []Cue{{StartMS: 1000, EndMS: 2500, Text: "Teh Winchesters definately ain't leaving."}}
	got, _ := CleanCues(input, Tidy{OCR: true, Language: "en-US"})
	if len(got) != 1 || got[0].Text != "The Winchesters definitely ain't leaving." || got[0].StartMS != 1000 || got[0].EndMS != 2500 {
		t.Fatalf("unexpected correction: %+v", got)
	}
}
