package releasename

import "testing"

func TestAudioDescriptionTags(t *testing.T) {
	for _, c := range []struct {
		name string
		want bool
	}{
		{"Dune.Part.Two.2024.1080p.WEB-DL.Audio.Description-GROUP", true},
		{"Dune.Part.Two.2024.1080p.WEB-DL.Audio-Description-GROUP", true},
		{"Dune.Part.Two.2024.1080p.WEB-DL.Audiodescription-GROUP", true},
		{"Dune.Part.Two.2024.1080p.WEB-DL.AUDIODESC-GROUP", true},
		{"Dune.Part.Two.2024.1080p.WEB-DL.AD-GROUP", true},
		{"Dune.Part.Two.2024.1080p.WEB-DL [AD]", true},
		{"Dune.Part.Two.2024.1080p.WEB-DL [AUDIODESC]", true},
		{"Copper.Valley.S01.1080p.WEB-DL [AD-FR]", true},
		{"Copper.Valley.S01E01.1080p.WEB-DL.AD-FR-GROUP", true},
		{"Copper.Valley.S01.1080p.WEB-DL.AD-EN-GROUP", true},
		{"Ad.Astra.2019.1080p.BluRay-GROUP", false},
		{"The.Ad.2020.1080p.WEB-DL-GROUP", false},
		{"Audio.Description.2020.1080p.WEB-DL-GROUP", false},
		{"Dune.Part.Two.2024.1080p.WEB-DL-AD", false},
		{"Dune.Part.Two.2024.1080p.WEB-DL.AAC-GROUP", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := Parse(c.name, Hints{})
			if got := p.Has("audio_description"); got != c.want {
				t.Errorf("audio description = %v, want %v; %+v", got, c.want, p)
			}
		})
	}
}
