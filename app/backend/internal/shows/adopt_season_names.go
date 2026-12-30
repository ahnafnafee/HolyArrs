package shows

import (
	"context"
	"path"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// nameRef is the show as the file name reader takes it: its names and the
// real names of its seasons.
func nameRef(sh metadata.Show) mediafiles.TitleRef {
	ref := mediafiles.TitleRef{Name: sh.Name, Aliases: sh.OtherNames, Year: sh.Year, Kind: "show", SeasonNames: map[int]string{}}
	names := append([]string{sh.Name}, sh.OtherNames...)
	for _, se := range sh.Seasons {
		if se.Number <= 0 || !mediafiles.RealSeasonName(se.Name) {
			continue
		}
		name := mediafiles.OwnSeasonName(se.Name, names)
		if se.First == 0 {
			ref.SeasonNames[se.Number] = name
			continue
		}
		if ref.SeasonWords == nil {
			ref.SeasonWords = map[int][]mediafiles.SeasonWord{}
		}
		ref.SeasonWords[se.Number] = append(ref.SeasonWords[se.Number], mediafiles.SeasonWord{Name: name, First: se.First})
	}
	return ref
}

// showFileNames are the names a show's files may carry: its own and its episodes'.
func showFileNames(sh metadata.Show) []string {
	names := append([]string{sh.Name}, sh.OtherNames...)
	for _, e := range sh.Episodes {
		names = append(names, e.Name)
	}
	return names
}

// storedSeasons are the seasons of a show in the Library that have a name of
// their own, once more for each other name a person gave them.
func storedSeasons(ctx context.Context, db library.Reader, titleID int64) []metadata.Season {
	parts, err := mediafiles.PartsOfTitle(ctx, db, titleID)
	if err != nil {
		return nil
	}
	var out []metadata.Season
	for _, p := range parts {
		if p.Kind != "season" || p.Number == nil {
			continue
		}
		out = append(out, metadata.Season{Number: *p.Number, Name: p.Name})
		for _, w := range p.OtherNames {
			out = append(out, metadata.Season{Number: *p.Number, Name: w.Name, First: max(w.First, 1)})
		}
	}
	return out
}

// folderNumbering is how the videos of a show folder count episodes after a
// season's name.
func folderNumbering(vids []library.AdoptVideo, show mediafiles.TitleRef, order string, eps []mediafiles.EpisodeRef) mediafiles.Numbering {
	if !show.HasSeasonNames() {
		return mediafiles.NumberingUnsure
	}
	names := make([]string, len(vids))
	for i, v := range vids {
		names[i] = path.Base(v.Path)
	}
	return mediafiles.NumberingOf(names, show, nil, order, eps, nil)
}
