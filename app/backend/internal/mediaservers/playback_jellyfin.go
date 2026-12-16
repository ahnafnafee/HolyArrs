package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

const ticksPerMS = 10_000

// A queue of full items travels with each session and can be large.
const maxSessionsAnswer = 16 << 20

type jellyPlayback struct {
	ID         string `json:"Id"`
	UserID     string `json:"UserId"`
	UserName   string
	DeviceName string
	Item       *jellyPlaybackItem `json:"NowPlayingItem"`
	PlayState  struct {
		PositionTicks    int64
		IsPaused         bool
		PlayMethod       string
		AudioStreamIndex *int
		MediaSourceID    string `json:"MediaSourceId"`
	}
	Transcoding *struct {
		IsVideoDirect            bool
		IsAudioDirect            bool
		VideoCodec               string
		AudioCodec               string
		Height                   int
		Bitrate                  int
		HardwareAccelerationType string
		VideoEncoderIsHardware   bool // Emby
	} `json:"TranscodingInfo"`
	RemoteEndPoint string
}

type jellyStream struct {
	Type   string
	Index  int
	Codec  string
	Height int
}

// jellyCopy is one file of an item that has several.
type jellyCopy struct {
	ID           string `json:"Id"`
	Path         string
	MediaStreams []jellyStream
}

type jellyPlaybackItem struct {
	ID                    string `json:"Id"`
	Type                  string
	Name                  string
	SeriesName            string
	SeriesID              string `json:"SeriesId"`
	SeriesPrimaryImageTag string
	ImageTags             struct{ Primary string }
	RunTimeTicks          int64
	ProviderIDs           map[string]string `json:"ProviderIds"`
	Path                  string
	MediaStreams          []jellyStream
}

// Both Jellyfin's ids (32 hex digits, sometimes dashed) and Emby's numbers.
var jellyThumbPath = regexp.MustCompile(`^/Items/[0-9a-fA-F-]{1,36}/Images/Primary$`)

// parseJellyPlayback reads a sessions list. copyOf finds the file that plays
// when it is not the item's first one, whose path and tracks the session sends.
func parseJellyPlayback(body []byte, copyOf func(item, source string) (jellyCopy, bool)) (map[playbackKey]playbackSample, error) {
	var sessions []jellyPlayback
	if err := json.Unmarshal(body, &sessions); err != nil || sessions == nil {
		return nil, errors.New("the server's answer was not a sessions list")
	}
	plays := make(map[playbackKey]playbackSample)
	for _, s := range sessions {
		item := s.Item
		if item == nil || (item.Type != "Movie" && item.Type != "Episode") {
			continue
		}
		if source := s.PlayState.MediaSourceID; source != "" && strings.TrimPrefix(source, "mediasource_") != item.ID {
			var playing jellyCopy
			if copyOf != nil {
				playing, _ = copyOf(item.ID, source)
			}
			item.Path, item.MediaStreams = playing.Path, playing.MediaStreams
		}
		key := playbackKey{Session: s.ID, Account: s.UserID, Item: item.ID}
		if key.Session == "" || key.Account == "" || key.Item == "" || len(key.Session) > 160 || len(key.Account) > 160 || len(key.Item) > 160 {
			continue // one odd session does not hide the others
		}
		sample := playbackSample{key: key, title: item.Name, person: s.UserName, device: s.DeviceName, method: s.method(), details: s.details(),
			state: "playing", position: max(0, s.PlayState.PositionTicks/ticksPerMS), duration: max(0, item.RunTimeTicks/ticksPerMS),
			kind: "movie", guids: providerGUIDs(item.ProviderIDs)}
		if s.PlayState.IsPaused {
			sample.state = "paused"
		}
		if len(item.Path) <= 4096 {
			sample.file = item.Path
		}
		poster, tag := item.ID, item.ImageTags.Primary
		if item.Type == "Episode" {
			sample.kind, sample.guids, sample.showKey = "show", nil, item.SeriesID
			if item.SeriesName != "" {
				sample.title = item.SeriesName + " · " + item.Name
			}
			if item.SeriesPrimaryImageTag != "" {
				poster, tag = item.SeriesID, item.SeriesPrimaryImageTag
			}
		}
		if path := "/Items/" + poster + "/Images/Primary"; tag != "" && jellyThumbPath.MatchString(path) {
			sample.thumb = path
		}
		plays[key] = sample
	}
	return plays, nil
}

func (s jellyPlayback) method() string {
	switch s.PlayState.PlayMethod {
	case "DirectPlay":
		return "direct_play"
	case "DirectStream":
		return "direct_stream"
	case "Transcode":
		// Repackaging with both tracks copied is reported as a transcode.
		if t := s.Transcoding; t != nil && t.IsVideoDirect && t.IsAudioDirect {
			return "direct_stream"
		}
		return "transcode"
	}
	return "unknown"
}

func (s jellyPlayback) details() streamDetails {
	field := func(v string) string { return playbackText(v, 40) }
	d := streamDetails{Connection: viewerConnection(s.RemoteEndPoint), NoBuffering: true}
	var audio []jellyStream
	for _, stream := range s.Item.MediaStreams {
		switch {
		case stream.Type == "Video" && d.SourceVideo == "":
			d.SourceVideo = field(stream.Codec)
			if stream.Height > 0 {
				d.SourceResolution = strconv.Itoa(min(stream.Height, 16384)) + "p"
			}
		case stream.Type == "Audio":
			audio = append(audio, stream)
		}
	}
	for _, stream := range audio {
		// Without a picked track only a single one is certain.
		if picked := s.PlayState.AudioStreamIndex; len(audio) == 1 || picked != nil && stream.Index == *picked {
			d.SourceAudio = field(stream.Codec)
		}
	}
	t := s.Transcoding
	if t == nil || s.PlayState.PlayMethod != "Transcode" {
		return d
	}
	decision := func(direct bool) string {
		if direct {
			return "copy"
		}
		return "transcode"
	}
	d.VideoDecision, d.AudioDecision = decision(t.IsVideoDirect), decision(t.IsAudioDirect)
	d.OutputVideo, d.OutputAudio = field(t.VideoCodec), field(t.AudioCodec)
	d.OutputHeight = min(max(t.Height, 0), 16384)
	d.BandwidthKbps = max(t.Bitrate/1000, 0)
	if !strings.EqualFold(t.HardwareAccelerationType, "none") {
		d.Hardware = field(t.HardwareAccelerationType)
	}
	if d.Hardware == "" && t.VideoEncoderIsHardware {
		d.Hardware = "1"
	}
	return d
}

// viewerConnection tells a viewer at home from one outside, as Plex does itself.
func viewerConnection(address string) string {
	ip, err := netip.ParseAddr(address)
	if err != nil {
		withPort, err := netip.ParseAddrPort(address)
		if err != nil {
			return ""
		}
		ip = withPort.Addr()
	}
	if ip = ip.Unmap(); ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return "lan"
	}
	return "wan"
}

// providerGUIDs writes a server's ids the way Plex does, for matching.
func providerGUIDs(ids map[string]string) []string {
	var out []string
	for scheme, id := range ids {
		out = append(out, strings.ToLower(scheme)+"://"+id)
	}
	return out
}

// sessions reads what is streaming on a server.
func (l *Linker) sessions(ctx context.Context, m domain.MediaServer) ([]byte, error) {
	var b []byte
	err := l.doStream(ctx, m, http.MethodGet, "/Sessions", nil, maxSessionsAnswer, func(r io.Reader) error { // External API path
		var err error
		b, err = io.ReadAll(r)
		return err
	})
	return b, err
}

type jellyLookup struct {
	ProviderIDs  map[string]string `json:"ProviderIds"`
	MediaSources []jellyCopy
}

// jellyLookup reads one item with the named extra fields.
func (l *Linker) jellyLookup(ctx context.Context, m domain.MediaServer, id, fields string) (jellyLookup, bool) {
	ctx, cancel := context.WithTimeout(ctx, playbackTimeout)
	defer cancel()
	b, err := l.do(ctx, m, http.MethodGet, "/Items?EnableImages=false&Fields="+fields+"&Ids="+url.QueryEscape(id), nil) // External API path
	if err != nil {
		return jellyLookup{}, false
	}
	var list struct{ Items []jellyLookup }
	if json.Unmarshal(b, &list) != nil || len(list.Items) != 1 {
		return jellyLookup{}, false
	}
	return list.Items[0], true
}

// jellyItemGUIDs reads an item's ids once: a session need not carry them,
// and never carries the series ids an episode is matched by.
func (l *Linker) jellyItemGUIDs(ctx context.Context, m domain.MediaServer, id string) []string {
	cacheKey := strconv.FormatInt(m.ID, 10) + "|" + m.URL + "|" + id
	if ids, ok := l.playbackShows.Load(cacheKey); ok {
		return ids.([]string)
	}
	item, ok := l.jellyLookup(ctx, m, id, "ProviderIds")
	if !ok {
		return nil // tried again on the next pass
	}
	ids := providerGUIDs(item.ProviderIDs)
	if len(ids) > 0 { // a match added later on the server is still picked up
		l.playbackShows.Store(cacheKey, ids)
	}
	return ids
}

// jellyCopyOf reads the file behind a source id once.
func (l *Linker) jellyCopyOf(ctx context.Context, m domain.MediaServer, item, source string) (jellyCopy, bool) {
	cacheKey := strconv.FormatInt(m.ID, 10) + "|" + m.URL + "|" + item + "|" + source
	if c, ok := l.playbackShows.Load(cacheKey); ok {
		return c.(jellyCopy), true
	}
	found, _ := l.jellyLookup(ctx, m, item, "MediaSources")
	for _, c := range found.MediaSources {
		if c.ID == source {
			l.playbackShows.Store(cacheKey, c)
			return c, true
		}
	}
	return jellyCopy{}, false
}

// jellyLibrary names the library an item is in, once per item: the sessions
// list does not say it, the item's ancestors do (Jellyfin and Emby alike).
func (l *Linker) jellyLibrary(ctx context.Context, m domain.MediaServer, id string) string {
	cacheKey := strconv.FormatInt(m.ID, 10) + "|" + m.URL + "|library|" + id
	if name, ok := l.playbackShows.Load(cacheKey); ok {
		return name.(string)
	}
	if ctx.Err() != nil {
		return ""
	}
	// Short: a server that hangs here must not use up the pass the other lookups share.
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	b, err := l.do(ctx, m, http.MethodGet, "/Items/"+url.PathEscape(id)+"/Ancestors", nil) // External API path
	if err != nil {
		return "" // tried again on the next pass
	}
	var ancestors []struct{ Name, Type string }
	if json.Unmarshal(b, &ancestors) != nil {
		return ""
	}
	for _, a := range ancestors {
		if a.Type == "CollectionFolder" {
			name := playbackText(a.Name, 160)
			l.playbackShows.Store(cacheKey, name)
			return name
		}
	}
	l.playbackShows.Store(cacheKey, "") // the server answered: the item has no library to name
	return ""
}
