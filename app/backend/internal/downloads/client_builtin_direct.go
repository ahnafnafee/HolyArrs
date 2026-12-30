package downloads

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// BuiltInDirect drives HTTP/HTTPS downloads through one holyarrs-engine
// aria2-compatible JSON-RPC face. Its identifiers are the engine GIDs, not
// torrent info hashes.
type BuiltInDirect struct {
	*Aria2
}

func NewBuiltInDirect(base, token string, h *http.Client) *BuiltInDirect {
	return &BuiltInDirect{Aria2: NewAria2(base, token, h)}
}

func (b *BuiltInDirect) Health(ctx context.Context) (Health, error) {
	return b.Aria2.Health(ctx)
}

func (b *BuiltInDirect) Add(ctx context.Context, r AddRequest) (string, error) {
	raw := strings.TrimSpace(r.URL)
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", errors.New("a Built-in Direct transfer needs an HTTP or HTTPS address")
	}
	folder, err := b.Aria2.folder(ctx, r.SavePath, r.Category)
	if err != nil {
		return "", err
	}
	opts := map[string]string{"dir": folder}
	var gid string
	if err := b.Aria2.call(ctx, "aria2.addUri", &gid, []string{raw}, opts); err != nil {
		return "", err
	}
	if strings.TrimSpace(gid) == "" {
		return "", errors.New("aria2 did not return a GID for the Direct transfer")
	}
	return gid, nil
}

func (b *BuiltInDirect) directJob(s a2Status) Job {
	total, done := max(0, a2Num(s.TotalLength)), max(0, a2Num(s.CompletedLength))
	down, up := max(0, a2Num(s.DownloadSpeed)), max(0, a2Num(s.UploadLength))
	state, detail := a2State(s)
	contentPath := content(s)
	name := ""
	if len(s.Files) > 0 {
		name = path.Base(strings.ReplaceAll(s.Files[0].Path, `\`, "/"))
	}
	if (name == "" || name == "." || name == "/") && contentPath != "" {
		name = filepath.Base(contentPath)
	}
	if name == "" || name == "." || name == "/" {
		name = s.GID
	}
	progress := float64(0)
	if total > 0 {
		progress = max(0, min(1, float64(done)/float64(total)))
	}
	if s.Status == "complete" {
		progress = 1
	}
	eta := int64(0)
	if down > 0 && total > done {
		eta = (total - done) / down
	}
	category := a2Folder(s.Dir)
	if category == "" {
		category = b.Category
	}
	files := []File{}
	for _, f := range s.Files {
		if f.Selected == "false" {
			continue
		}
		base := path.Base(strings.ReplaceAll(f.Path, `\`, "/"))
		if base == "" || base == "." || base == "/" {
			continue
		}
		fileProgress := float64(0)
		if n := a2Num(f.Length); n > 0 {
			fileProgress = max(0, min(1, float64(a2Num(f.CompletedLength))/float64(n)))
		}
		files = append(files, File{Name: base, Size: max(0, a2Num(f.Length)), Progress: fileProgress})
	}
	return Job{ID: strings.ToLower(s.GID), Name: name, Category: category, SavePath: s.Dir,
		ContentPath: contentPath, Size: total, Progress: progress, Speed: down, UpSpeed: up,
		ETA: eta, State: state, Detail: detail, Files: files, Uploaded: up}
}

func (b *BuiltInDirect) List(ctx context.Context, category string) ([]Job, error) {
	rows, err := b.Aria2.all(ctx)
	if err != nil {
		return nil, err
	}
	out := []Job{}
	for _, row := range rows {
		if !directRow(row) {
			continue
		}
		job := b.directJob(row)
		if category != "" && !sameCategory(job.Category, category) {
			continue
		}
		out = append(out, job)
	}
	return out, nil
}

func (b *BuiltInDirect) Get(ctx context.Context, id string) (Job, error) {
	rows, err := b.Aria2.all(ctx)
	if err != nil {
		return Job{}, err
	}
	for _, row := range rows {
		if directRow(row) && strings.EqualFold(row.GID, id) {
			return b.directJob(row), nil
		}
	}
	return Job{}, ErrNotFound
}

func (b *BuiltInDirect) Remove(ctx context.Context, id string, deleteFiles bool) error {
	rows, err := b.Aria2.all(ctx)
	if err != nil {
		return err
	}
	var target *a2Status
	for i := range rows {
		if directRow(rows[i]) && strings.EqualFold(rows[i].GID, id) {
			target = &rows[i]
			break
		}
	}
	if target == nil {
		return ErrNotFound
	}
	ours := oursFor(ctx, b.SentWith, target.GID, b.Category, b.Others)
	if b.Category != "" {
		job := b.directJob(*target)
		if !hasCategory(ours, job.Category) {
			return errors.New("refusing to remove a Direct transfer outside the configured category")
		}
	}
	if !deleteFiles {
		return b.Aria2.forget(ctx, *target)
	}
	// Validate the entire request before forgetting its only ownership record.
	// Never give a remote client authority to choose an arbitrary local path.
	if b.Keep == nil || target.Status != "complete" || len(target.Files) != 1 || target.ErrorCode == "13" {
		return errors.New("cannot confirm ownership of this Direct file")
	}
	keep, err := b.Keep(ctx)
	if err != nil {
		return fmt.Errorf("cannot check library folders: %w", err)
	}
	location := content(*target)
	var others []string
	for _, row := range rows {
		if !strings.EqualFold(row.GID, id) {
			others = append(others, content(row))
		}
	}
	item, why := safeDeleteTarget(deleteAsk{client: "Built-in Direct", content: location,
		name: theirBase(location), others: others, saveRoot: b.SaveRoot, pathMap: b.PathMap,
		cats: ours}, keep)
	if why != "" {
		return errors.New("refusing Direct file removal: " + why)
	}
	root, err := os.OpenRoot(item.root)
	if err != nil {
		return err
	}
	defer root.Close()
	for dir := filepath.Dir(item.rel); dir != "."; dir = filepath.Dir(dir) {
		fi, err := root.Lstat(dir)
		if err != nil || !fi.IsDir() {
			return errors.New("unsafe Direct download folder")
		}
	}
	before, err := root.Lstat(item.rel)
	if err != nil || !before.Mode().IsRegular() || before.Size() != a2Num(target.CompletedLength) {
		return errors.New("Direct file is missing or changed")
	}
	if err := b.Aria2.forget(ctx, *target); err != nil {
		return err
	}
	after, err := root.Lstat(item.rel)
	if err != nil || !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return errors.New("Direct file changed during removal")
	}
	return root.Remove(item.rel)
}

func directRow(row a2Status) bool {
	return strings.TrimSpace(row.GID) != "" && row.InfoHash == "" && row.Bittorrent.Mode == "" && row.Bittorrent.Info.Name == ""
}

var _ Engine = (*BuiltInDirect)(nil)

func (b *BuiltInDirect) String() string {
	return fmt.Sprintf("HolyArrs Built-in Direct at %s", b.endpoint)
}
