package importer

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// NameImports reports whether the import would take a movie file named like
// release, which a Source's id put on ti. A search asks it before it fetches
// such a release on its own. It asks Plan itself, so the search and the
// import can not disagree. others gives the library's other movies.
func NameImports(release string, size int64, ti mediafiles.Title, others []mediafiles.TitleRef) bool {
	t := Target{TitleID: ti.ID, TitleName: ti.Name, Aliases: OtherNames(ti), ReleaseName: release, OriginalLanguage: ti.Original(), byID: true, Others: others, Naming: &mediafiles.NamingSettings{}}
	if ti.Year != nil {
		t.Year = *ti.Year
	}
	// A "Local / Original" name is not a path.
	return Plan([]Candidate{{Path: strings.ReplaceAll(release, "/", " ") + ".mkv", Size: size}}, t)[0].Method == "hardlink"
}

// vouched reports a grabbed file that is this movie's although its name does
// not say so: a person chose the release, or the Source's id put it here and
// its name is a local one with the movie's own year ("Dune Deuxieme Partie 2024
// FRENCH"). A name in no other language may be another work ("RiffTrax ...").
// The file has to be named like the release or name nothing, and neither it,
// its folder nor the release may name another movie of the library.
func (t Target) vouched(c Candidate, p releasename.Result, ref mediafiles.TitleRef, names []string) bool {
	if !t.byHand && !t.byID || p.IsShow() {
		return false
	}
	rp := releasename.Parse(t.ReleaseName, releasename.Hints{})
	local := t.Year != 0 && rp.Year.Value == t.Year && !longerName(rp.Title.Value, names) && t.localName(rp, names)
	if rp.Title.Value == "" || !t.byHand && !local {
		return false
	}
	if y := p.Year.Value; y != 0 && y != rp.Year.Value && y != t.Year {
		return false
	}
	folder := filepath.Base(filepath.Dir(c.Path))
	if releasename.CleanName(p.Title.Value) != releasename.CleanName(rp.Title.Value) &&
		(!namesNothing(p.Title.Value, t.ReleaseName) || namesOther(folder, releasename.Parse(folder, releasename.Hints{}), ref, t.Others)) {
		return false
	}
	if namesOther(c.Path, p, ref, t.Others) {
		return false
	}
	other := mediafiles.MatchTitle(rp, t.Others).Title
	return other == nil || mediafiles.SpelledCloser(rp, ref, *other)
}

// localName reports a release named in another language than the movie's own:
// it shows one, or is written in an alphabet none of the movie's names use. A
// French name for a French movie is no local name: the movie has it already, so
// one that does not match is another movie ("... Milady" for "... D'Artagnan").
func (t Target) localName(rp releasename.Result, names []string) bool {
	own := t.OriginalLanguage
	return otherScript(rp.Title.Value, names) || rp.MoreAudio() && (own == "" || own == "en") ||
		slices.ContainsFunc(rp.Languages, func(l string) bool { return l != "en" && !mediafiles.SameLanguage(l, own) })
}

// namesNothing reports a scrambled or short scene file name: the release's
// group, alone or with one more word ("grp-rtd2"), or one word that mixes
// letters and digits ("8f3a9c2b").
func namesNothing(title, release string) bool {
	w := mediafiles.FoldWords(title)
	group := mediafiles.FoldWords(releasename.Parse(release, releasename.Hints{}).Group.Value)
	if n := len(group); n > 0 && len(w) >= n && len(w) <= n+1 && slices.Equal(w[:n], group) {
		return true
	}
	return len(w) == 1 && strings.ContainsAny(w[0], "0123456789") && strings.IndexFunc(w[0], unicode.IsLetter) >= 0
}

// readGrab fills in the grabbed release: its name, whether the Source's id
// matched it, and whether a person chose it.
func (t *Target) readGrab(ctx context.Context, s *database.Store, id *int64) {
	if id == nil {
		return
	}
	var rel domain.Release
	if database.Get(ctx, s.Read(), "releases", *id, &rel) != nil {
		return
	}
	t.ReleaseName, t.byID = rel.Name, mediafiles.MatchedByID(rel)
	t.byHand, _ = s.HasEventFor(ctx, "release_chosen_by_hand", *id)
}

// OtherMovies are the library's movies besides id, as the import reads them.
func OtherMovies(ctx context.Context, db *sql.DB, id int64) ([]mediafiles.TitleRef, error) {
	return otherTitles(ctx, db, "movie", id)
}
