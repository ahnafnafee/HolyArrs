package downloads

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// The HolyArrs Built-in adapters connect the app directly to one
// holyarrs-engine. Each protocol has its own adapter kind so a Downloader row
// keeps its protocol, category and validation rules like every other client.
const (
	AdapterBuiltInTorrent  = "holyarrs-torrent"
	AdapterBuiltInUsenet   = "holyarrs-usenet"
	AdapterBuiltInSoulseek = "holyarrs-soulseek"
	AdapterBuiltInDirect   = "holyarrs-direct"
)

// builtInProtocol maps a Built-in adapter kind to its protocol.
func builtInProtocol(adapter string) (string, bool) {
	switch adapter {
	case "holyarrs-torrent":
		return "torrent", true
	case "holyarrs-usenet":
		return "usenet", true
	case "holyarrs-soulseek":
		return "soulseek", true
	case "holyarrs-direct":
		return "direct", true
	}
	return "", false
}

func isBuiltInAdapter(adapter string) bool {
	_, ok := builtInProtocol(adapter)
	return ok
}

// NewBuiltInTorrent returns the Built-in torrent adapter for a
// holyarrs-engine qBittorrent-compatible face. The engine token authenticates
// the built-in admin session.
func NewBuiltInTorrent(base, token string, h *http.Client) *Qbittorrent {
	return NewQbittorrentLogin(base, "admin", token, h)
}

// NewBuiltInUsenet returns the Built-in Usenet adapter for a
// holyarrs-engine SABnzbd-compatible face.
func NewBuiltInUsenet(base, token string, h *http.Client) *Sabnzbd {
	return NewSabnzbd(base, token, h)
}

// NewBuiltInSoulseek returns the Built-in Soulseek adapter for a
// holyarrs-engine slskd-compatible face.
func NewBuiltInSoulseek(base, token string, h *http.Client) *BuiltInSoulseek {
	if h == nil {
		h = &http.Client{Timeout: clientTimeout}
	}
	return &BuiltInSoulseek{base: strings.TrimRight(base, "/"), token: token, http: h}
}

// BuiltInSoulseek reads and controls Soulseek transfers through the engine's
// slskd-compatible face. Soulseek downloads start from a search result, so a
// direct Release Add is reported as unsupported instead of pretending to
// accept it.
type BuiltInSoulseek struct {
	Category string
	Others   []string
	base     string
	token    string
	http     *http.Client
}

// Capabilities reports the operations this Built-in adapter really offers.
// It intentionally omits direct Release adds.
func (b *BuiltInSoulseek) Capabilities() []string {
	return []string{"health", "transfers.list", "transfers.get", "transfers.remove", "search", "transfers.addFile"}
}

func (b *BuiltInSoulseek) request(ctx context.Context, method, route string, out any) error {
	return b.do(ctx, method, route, nil, out)
}

func (b *BuiltInSoulseek) do(ctx context.Context, method, route string, body, out any) error {
	var in io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		in = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, b.base+route, in)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if b.token != "" {
		req.Header.Set("X-Engine-Token", b.token)
	}
	resp, err := b.http.Do(req)
	if err != nil {
		return fmt.Errorf("holyarrs-engine Soulseek: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK, http.StatusNoContent, http.StatusCreated:
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrAuth
	case http.StatusNotFound:
		return ErrNotFound
	default:
		return fmt.Errorf("holyarrs-engine Soulseek returned %s", resp.Status)
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("holyarrs-engine Soulseek: %w", err)
	}
	return nil
}

// Health reports the engine's slskd-compatible version and connection state.
func (b *BuiltInSoulseek) Health(ctx context.Context) (Health, error) {
	var app struct {
		Version struct {
			Current string `json:"current"`
		} `json:"version"`
		Server struct {
			IsConnected bool `json:"isConnected"`
		} `json:"server"`
	}
	if err := b.request(ctx, http.MethodGet, "/api/v0/application", &app); err != nil {
		return Health{}, err
	}
	note := ""
	if !app.Server.IsConnected {
		note = "Soulseek is not connected yet"
	}
	return Health{Version: app.Version.Current, At: time.Now().UTC(), Note: note}, nil
}

type builtInSlskdFile struct {
	ID               string  `json:"id"`
	Username         string  `json:"username"`
	Filename         string  `json:"filename"`
	State            string  `json:"state"`
	Size             int64   `json:"size"`
	BytesTransferred int64   `json:"bytesTransferred"`
	PercentComplete  float64 `json:"percentComplete"`
	AverageSpeed     int64   `json:"averageSpeed"`
	RequestedAt      string  `json:"requestedAt"`
}

type builtInSlskdGroup struct {
	Username    string `json:"username"`
	Directories []struct {
		Directory string             `json:"directory"`
		Files     []builtInSlskdFile `json:"files"`
	} `json:"directories"`
}

func builtInSlskdState(state string) (mapped, detail string) {
	switch {
	case strings.HasPrefix(state, "Completed, Succeeded"):
		return StateFinished, state
	case strings.HasPrefix(state, "Completed, Errored"), strings.HasPrefix(state, "Completed, Cancelled"):
		return StateFailed, state
	case strings.HasPrefix(state, "InProgress"):
		return StateDownloading, state
	case strings.HasPrefix(state, "Queued"), strings.HasPrefix(state, "Requested"):
		return StateQueued, state
	default:
		return StateDownloading, state
	}
}

func (b *BuiltInSoulseek) list(ctx context.Context) ([]Job, error) {
	var groups []builtInSlskdGroup
	if err := b.request(ctx, http.MethodGet, "/api/v0/transfers/downloads", &groups); err != nil {
		return nil, err
	}
	var out []Job
	for _, group := range groups {
		for _, directory := range group.Directories {
			for _, file := range directory.Files {
				state, detail := builtInSlskdState(file.State)
				job := Job{
					ID:          file.ID,
					Name:        path.Base(strings.ReplaceAll(file.Filename, "\\", "/")),
					Category:    b.Category,
					SavePath:    directory.Directory,
					ContentPath: file.Filename,
					Size:        file.Size,
					Progress:    file.PercentComplete / 100,
					Speed:       file.AverageSpeed,
					State:       state,
					Detail:      detail,
				}
				if requested, err := time.Parse(time.RFC3339Nano, file.RequestedAt); err == nil {
					job.AddedAt = requested.Unix()
				}
				out = append(out, job)
			}
		}
	}
	return out, nil
}

// List returns Soulseek download transfers in the adapter's category.
func (b *BuiltInSoulseek) List(ctx context.Context, category string) ([]Job, error) {
	jobs, err := b.list(ctx)
	if err != nil {
		return nil, err
	}
	if category == "" || sameCategory(category, b.Category) {
		return jobs, nil
	}
	return nil, nil
}

// Get returns one Soulseek transfer by id.
func (b *BuiltInSoulseek) Get(ctx context.Context, id string) (Job, error) {
	jobs, err := b.list(ctx)
	if err != nil {
		return Job{}, err
	}
	for _, job := range jobs {
		if job.ID == id {
			return job, nil
		}
	}
	return Job{}, ErrNotFound
}

// BuiltInPeerFile is a concrete offer from a search, never a URL.
type BuiltInPeerFile struct {
	Username string
	Filename string
	Size     int64
}

func safePeerName(s string) bool {
	return strings.TrimSpace(s) != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\\\x00\r\n")
}

// SearchFiles owns its search ID. A cancellation cannot stop a concurrent query.
func (b *BuiltInSoulseek) SearchFiles(ctx context.Context, query string) ([]BuiltInPeerFile, error) {
	query = strings.TrimSpace(query)
	if len([]rune(query)) < 2 {
		return nil, errors.New("enter at least two characters")
	}
	var created struct{ ID string }
	if err := b.do(ctx, http.MethodPost, "/api/v0/searches", map[string]any{"searchText": query, "searchTimeout": 12000}, &created); err != nil {
		return nil, err
	}
	if !safePeerName(created.ID) {
		return nil, errors.New("missing search ID")
	}
	route := "/api/v0/searches/" + url.PathEscape(created.ID)
	defer func() {
		done, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = b.request(done, http.MethodDelete, route, nil)
	}()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for {
		var state struct {
			IsComplete bool
			Failure    string
			Responses  []struct {
				Username string
				Files    []struct {
					Filename string
					Size     int64
					IsLocked bool
				}
			}
		}
		if err := b.request(ctx, http.MethodGet, route+"?includeResponses=true", &state); err != nil {
			return nil, err
		}
		if state.Failure != "" {
			return nil, errors.New("Soulseek search failed")
		}
		var result []BuiltInPeerFile
		for _, peer := range state.Responses {
			for _, offer := range peer.Files {
				if !offer.IsLocked && offer.Size >= 0 && offer.Filename != "" && safePeerName(peer.Username) {
					result = append(result, BuiltInPeerFile{peer.Username, offer.Filename, offer.Size})
				}
			}
		}
		if state.IsComplete || len(result) > 0 {
			return result, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func (b *BuiltInSoulseek) AddFile(ctx context.Context, file BuiltInPeerFile) (string, error) {
	if !safePeerName(file.Username) || file.Size < 0 || file.Filename == "" || strings.ContainsAny(file.Filename, "\x00\r\n") {
		return "", errors.New("invalid peer selection")
	}
	var receipt struct {
		IDs      []string
		Enqueued []builtInSlskdFile
		Failed   []json.RawMessage
	}
	body := []map[string]any{{"filename": file.Filename, "size": file.Size}}
	if err := b.do(ctx, http.MethodPost, "/api/v0/transfers/downloads/"+url.PathEscape(file.Username), body, &receipt); err != nil {
		return "", err
	}
	if len(receipt.Failed) > 0 {
		return "", errors.New("peer file was not accepted")
	}
	if len(receipt.IDs) == 1 && receipt.IDs[0] != "" {
		return receipt.IDs[0], nil
	}
	if len(receipt.Enqueued) == 1 {
		row := receipt.Enqueued[0]
		if row.ID != "" && row.Filename == file.Filename && row.Username == file.Username && row.Size == file.Size {
			return row.ID, nil
		}
	}
	return "", errors.New("peer receipt does not identify the requested file")
}

// Add refuses direct Release adds explicitly: a Soulseek transfer begins from
// a search result on the engine's slskd-compatible face.
func (b *BuiltInSoulseek) Add(context.Context, AddRequest) (string, error) {
	return "", fmt.Errorf("%w: HolyArrs Built-in Soulseek downloads start from a Soulseek search result", ErrNotSupported)
}

// Remove deletes one Soulseek transfer through the engine's slskd face.
func (b *BuiltInSoulseek) Remove(ctx context.Context, id string, deleteFiles bool) error {
	var groups []builtInSlskdGroup
	if err := b.request(ctx, http.MethodGet, "/api/v0/transfers/downloads", &groups); err != nil {
		return err
	}
	username := ""
	for _, group := range groups {
		for _, directory := range group.Directories {
			for _, file := range directory.Files {
				if file.ID == id {
					username = file.Username
					if username == "" {
						username = group.Username
					}
				}
			}
		}
	}
	if username == "" {
		return ErrNotFound
	}
	if deleteFiles {
		return fmt.Errorf("%w: the peer API retains downloaded files", ErrNotSupported)
	}
	if !safePeerName(username) || !safePeerName(id) {
		return errors.New("invalid peer or transfer ID")
	}
	route := "/api/v0/transfers/downloads/" + url.PathEscape(username) + "/" + url.PathEscape(id) + "?remove=true"
	if err := b.request(ctx, http.MethodDelete, route, nil); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	return nil
}
