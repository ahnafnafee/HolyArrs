package subtitles

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func explainSubtitlePlan(t *testing.T, db *sql.DB, query string, args ...any) []string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatalf("EXPLAIN QUERY PLAN %q: %v", query, err)
	}
	defer rows.Close()
	var details []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		details = append(details, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return details
}

func TestTitleSubtitlesBatchQueryPlans(t *testing.T) {
	t.Parallel()
	f := newFix(t)
	db := f.st.Read()

	fileDetails := explainSubtitlePlan(t, db, titleSubtitleFilesSQL, "[1,2,3]")
	filePlan := strings.Join(fileDetails, " | ")
	if !strings.Contains(filePlan, "SEARCH f USING INTEGER PRIMARY KEY") {
		t.Errorf("titleSubtitleFilesSQL: expected PK search on files, got: %s", filePlan)
	}
	if strings.Contains(filePlan, "SCAN f") {
		t.Errorf("titleSubtitleFilesSQL: unexpected full scan on files: %s", filePlan)
	}

	subDetails := explainSubtitlePlan(t, db, "SELECT * FROM subtitles WHERE "+listForManyWhere, "[1,2,3]")
	subPlan := strings.Join(subDetails, " | ")
	if !strings.Contains(subPlan, "subtitles_file") {
		t.Errorf("listForManyWhere: expected subtitles_file index, got: %s", subPlan)
	}
	if strings.Contains(subPlan, "SCAN subtitles") {
		t.Errorf("listForManyWhere: unexpected full scan on subtitles: %s", subPlan)
	}
}

// checkFileView compares one File of the list with reads of only that File.
func checkFileView(t *testing.T, db *sql.DB, titleID int64, fv FileView) {
	t.Helper()
	ctx := context.Background()
	wish, err := WishFor(ctx, db, titleID, fv.VersionID, fv.ItemID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fv.Wish, wish) {
		t.Errorf("file %d: wish %+v want %+v", fv.FileID, fv.Wish, wish)
	}
	subs, err := database.Select[Subtitle](ctx, db, "subtitles", "file_id = ? ORDER BY place, language, id DESC", fv.FileID)
	if err != nil {
		t.Fatal(err)
	}
	if subs == nil {
		subs = []Subtitle{}
	}
	want, _ := json.Marshal(subs)
	got, _ := json.Marshal(fv.Subtitles)
	if string(got) != string(want) {
		t.Errorf("file %d: subtitles %s want %s", fv.FileID, got, want)
	}
}

func TestTitleSubtitlesBatchParity(t *testing.T) {
	t.Parallel()
	b := subPinSeed(t)
	ctx := context.Background()
	db := b.f.st.Read()

	// Layer title, version, and single-episode wishes to verify precedence.
	if err := SetWish(ctx, b.f.st, b.show, 0, 0, []Want{{Language: "fr"}}, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := SetWish(ctx, b.f.st, b.show, b.showVer, 0, []Want{{Language: "de"}}, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := SetWish(ctx, b.f.st, b.show, 0, b.epItem[0], []Want{{Language: "es", Forced: true}}, false, domain.System); err != nil {
		t.Fatal(err)
	}

	m := http.NewServeMux()
	NewHandlers(b.f.st, nil, &Service{Store: b.f.st}).Routes(m)

	getResp := func(query string) struct {
		Wishes []Wish     `json:"wishes"`
		Files  []FileView `json:"files"`
	} {
		t.Helper()
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, httptest.NewRequest("GET", fmt.Sprintf("/api/v1/titles/%d/subtitles%s", b.show, query), nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET titles/%d/subtitles: %d %s", b.show, rec.Code, rec.Body.String())
		}
		var out struct {
			Wishes []Wish     `json:"wishes"`
			Files  []FileView `json:"files"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	got := getResp("")
	ids, err := FilesOf(ctx, db, b.show, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != len(ids) {
		t.Fatalf("file count: got %d want %d", len(got.Files), len(ids))
	}

	byFile := make(map[int64]FileView, len(got.Files))
	for i, fv := range got.Files {
		if i > 0 && fv.FileID <= got.Files[i-1].FileID {
			t.Fatalf("files not sorted by file_id: %d after %d", fv.FileID, got.Files[i-1].FileID)
		}
		if fv.Subtitles == nil {
			t.Fatalf("file %d has nil subtitles slice", fv.FileID)
		}
		byFile[fv.FileID] = fv
	}

	// Every File matches the one-File reads, which the batch replaced.
	for _, fid := range ids {
		fv, ok := byFile[fid]
		if !ok {
			t.Fatalf("missing file %d in response", fid)
		}
		checkFileView(t, db, b.show, fv)
	}

	// One episode gives only its own File, the same as in the whole list.
	for _, idx := range []int{0, 1, 2, 39, 49} { // 39 has no File, 49 is missing from disk
		one := getResp(fmt.Sprintf("?item_id=%d", b.epItem[idx]))
		if b.epState[idx] != "present" {
			if len(one.Files) != 0 {
				t.Errorf("episode %d has no present File, got %+v", idx+1, one.Files)
			}
			continue
		}
		if len(one.Files) != 1 || !reflect.DeepEqual(one.Files[0], byFile[b.epFile[idx]]) {
			t.Errorf("episode %d: got %+v want %+v", idx+1, one.Files, byFile[b.epFile[idx]])
		}
		if !reflect.DeepEqual(one.Wishes, got.Wishes) {
			t.Errorf("episode %d: wishes %+v want %+v", idx+1, one.Wishes, got.Wishes)
		}
	}
	var movieItem int64
	if err := db.QueryRow("SELECT id FROM items WHERE title_id = ?", b.movies[0]).Scan(&movieItem); err != nil {
		t.Fatal(err)
	}
	if other := getResp(fmt.Sprintf("?item_id=%d", movieItem)); len(other.Files) != 0 {
		t.Errorf("an Item of another title gave %d Files", len(other.Files))
	}

	// Verify SearchShows=false yields FromOff for every file.
	st := ReadSettings(ctx, db)
	st.SearchShows = false
	if err := SaveSettings(ctx, b.f.st, st, domain.System); err != nil {
		t.Fatal(err)
	}
	off := getResp("")
	for _, fv := range off.Files {
		if fv.Wish.From != FromOff || len(fv.Wish.Wants) != 0 {
			t.Fatalf("expected FromOff for file %d, got %+v", fv.FileID, fv.Wish)
		}
	}
}

// countingReader counts the queries run through it.
type countingReader struct {
	*sql.DB
	n int
}

func (c *countingReader) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	c.n++
	return c.DB.QueryContext(ctx, q, args...)
}

func (c *countingReader) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	c.n++
	return c.DB.QueryRowContext(ctx, q, args...)
}

func TestTitleSubtitlesQueryCountIsConstant(t *testing.T) {
	t.Parallel()
	b := subPinSeed(t)
	ids, err := FilesOf(context.Background(), b.f.st.Read(), b.show, 0)
	if err != nil {
		t.Fatal(err)
	}
	count := func(ids []int64) int {
		c := &countingReader{DB: b.f.st.Read()}
		files, err := fileViews(context.Background(), c, b.show, ids)
		if err != nil || len(files) != len(ids) {
			t.Fatalf("%d files, want %d: %v", len(files), len(ids), err)
		}
		return c.n
	}
	if one, all := count(ids[:1]), count(ids); one != all {
		t.Fatalf("the query count grew with the Files: 1 File=%d, %d Files=%d", one, len(ids), all)
	}
}

// Two Versions of an episode, a File that holds two episodes, built-in picture
// and text tracks, and a File whose slot is gone.
func TestTitleSubtitlesOddFiles(t *testing.T) {
	t.Parallel()
	b := subPinSeed(t)
	ctx := context.Background()
	db := b.f.st.Read()
	double, gone := b.epFile[0], b.epFile[3]
	var second int64
	if err := b.f.st.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []struct {
			sql  string
			args []any
		}{
			// Episode 2 is in episode 1's File.
			{"UPDATE slots SET file_id = ? WHERE item_id = ?", []any{double, b.epItem[1]}},
			{"UPDATE files SET slot_ids = json_array(json_extract(slot_ids, '$[0]'), (SELECT id FROM slots WHERE item_id = ?)) WHERE id = ?", []any{b.epItem[1], double}},
			{"UPDATE files SET slot_ids = '[]' WHERE id = ?", []any{gone}},
			{`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main)
				SELECT created_at, created_by, updated_at, updated_by, title_id, 'UHD', pick_rules_id, library_folder_id, 'Big Show UHD', 0 FROM versions WHERE id = ?`, []any{b.showVer}},
		} {
			if _, err := tx.Exec(q.sql, q.args...); err != nil {
				return err
			}
		}
		var uhd, slot int64
		if err := tx.QueryRow("SELECT max(id) FROM versions").Scan(&uhd); err != nil {
			return err
		}
		res, err := tx.Exec(`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state)
			SELECT created_at, created_by, updated_at, updated_by, item_id, ?, state FROM slots WHERE item_id = ?`, uhd, b.epItem[2])
		if err != nil {
			return err
		}
		slot, _ = res.LastInsertId()
		if res, err = tx.Exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, added_at, origin, placed_by, state)
			SELECT created_at, created_by, updated_at, updated_by, json_array(?), ?, 'uhd.mkv', added_at, origin, placed_by, state FROM files WHERE id = ?`, slot, uhd, b.epFile[2]); err != nil {
			return err
		}
		second, _ = res.LastInsertId()
		if _, err := tx.Exec("UPDATE slots SET file_id = ? WHERE id = ?", second, slot); err != nil {
			return err
		}
		for i, codec := range []string{"S_HDMV/PGS", "S_TEXT/UTF8"} {
			if _, err := tx.Exec(`INSERT INTO subtitles (created_at, created_by, updated_at, updated_by, file_id, language, place, track_index, codec, origin, state)
				SELECT created_at, created_by, updated_at, updated_by, id, 'en', 'built_in', ?, ?, 'found', 'present' FROM files WHERE id = ?`, i, codec, second); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	m := http.NewServeMux()
	NewHandlers(b.f.st, nil, &Service{Store: b.f.st}).Routes(m)
	get := func(query string) (int, []FileView) {
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, httptest.NewRequest("GET", fmt.Sprintf("/api/v1/titles/%d/subtitles%s", b.show, query), nil))
		var out struct {
			Files []FileView `json:"files"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out.Files
	}
	ids := func(fs []FileView) (out []int64) {
		for _, f := range fs {
			out = append(out, f.FileID)
		}
		return out
	}
	for _, c := range []struct {
		name string
		item int64
		want []int64
	}{
		{"first half of a double episode", b.epItem[0], []int64{double}},
		{"second half of a double episode", b.epItem[1], []int64{double}},
		{"an episode with two Versions", b.epItem[2], []int64{b.epFile[2], second}},
		{"a File whose slot is gone", b.epItem[3], nil},
	} {
		if _, fs := get(fmt.Sprintf("?item_id=%d", c.item)); !reflect.DeepEqual(ids(fs), c.want) {
			t.Errorf("%s: files %v want %v", c.name, ids(fs), c.want)
		}
	}
	_, all := get("")
	for _, fv := range all {
		if fv.FileID == gone {
			t.Error("a File without a slot is listed")
		}
		if fv.FileID != second {
			checkFileView(t, db, b.show, fv)
			continue
		}
		if fv.VersionLabel != "UHD" || len(fv.Subtitles) != 2 || !fv.Subtitles[1].Picture || fv.Subtitles[0].Picture {
			t.Errorf("second Version: %+v", fv)
		}
	}
	for _, bad := range []string{"abc", "-1", "0", "99999999999999999999"} {
		if code, _ := get("?item_id=" + bad); code != http.StatusBadRequest {
			t.Errorf("item_id=%s: %d", bad, code)
		}
	}
}
