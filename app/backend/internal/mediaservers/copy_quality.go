package mediaservers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The quality of the copies in the owned libraries, as the server's media
// info gives it, for Plex, Jellyfin and Emby. Each movie and episode is
// kept under every id of its movie or show.

// copiesEvery spaces the quality reads out: they list every episode, far
// more than the titles read, and qualities change rarely.
const copiesEvery = 6 * time.Hour

// copiesRead is one quality read: when, of which libraries and of the server
// as it was saved then.
type copiesRead struct {
	at, server time.Time
	keys       string
}

// copiesDue says the server's qualities should be read again.
func (l *Linker) copiesDue(ctx context.Context, m domain.MediaServer, keys []string) bool {
	last, ok := l.owned.copies[m.ID]
	return !ok || time.Since(last.at) >= copiesEvery || last.keys != strings.Join(keys, "\n") ||
		!last.server.Equal(m.UpdatedAt) || !mediafiles.HasServerCopies(ctx, l.Store.Read(), m.ID)
}

// copyVideo is what a server says about one file of an item.
type copyVideo struct {
	file          string // path or name on the server
	width, height int
	res           string // Plex's own word: 4k, 1080, 720, 576, 480, sd
	video, audio  string // codec names as the server spells them
	hdr           string
}

// saveCopies reads the server's copy qualities and keeps them, unless its
// owned libraries were all switched off meanwhile.
func (l *Linker) saveCopies(ctx context.Context, m domain.MediaServer, keys []string) error {
	var rows []mediafiles.ServerCopyRow
	var err error
	switch m.Kind {
	case "plex":
		rows, err = l.plexCopyRows(ctx, m, keys)
	case "jellyfin", "emby":
		rows, err = l.jellyCopyRows(ctx, m, keys)
	default:
		return nil
	}
	if err != nil {
		return err
	}
	if l.owned.copies == nil {
		l.owned.copies = map[int64]copiesRead{}
	}
	l.owned.copies[m.ID] = copiesRead{at: time.Now(), server: m.UpdatedAt, keys: strings.Join(keys, "\n")}
	return l.Store.Write(ctx, func(tx *sql.Tx) error {
		if len(ownedLibraries(ctx, tx, m.ID)) == 0 {
			return nil
		}
		return mediafiles.ReplaceServerCopies(tx, m.ID, rows)
	})
}

func (l *Linker) plexCopyRows(ctx context.Context, m domain.MediaServer, keys []string) ([]mediafiles.ServerCopyRow, error) {
	secs, err := l.plexSections(ctx, m)
	if err != nil {
		return nil, err
	}
	var out []mediafiles.ServerCopyRow
	asked := 0
	for _, s := range secs {
		if !slices.Contains(keys, s.Key) {
			continue
		}
		switch s.Type {
		case "movie":
			err = l.plexVideos(ctx, m, s.Key, "1", func(v plexVideo) {
				out = appendCopy(out, "movie", v.ids(), 0, 0, l.plexWithHDR(ctx, m, v, &asked))
			})
		case "show":
			shows := map[string][]string{}
			err = l.plexVideos(ctx, m, s.Key, "2", func(v plexVideo) { shows[v.RatingKey] = v.ids() })
			if err == nil {
				err = l.plexVideos(ctx, m, s.Key, "4", func(v plexVideo) {
					out = appendCopy(out, "show", shows[v.Show], v.Season, v.Episode, l.plexWithHDR(ctx, m, v, &asked))
				})
			}
		}
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// plexHDRAsks caps the item reads one quality read makes for HDR.
const plexHDRAsks = 3000

// plexWithHDR is v's files with the HDR kind of the 4K ones. Plex's library
// list leaves HDR out; only the item itself names its video stream's
// colour, so only 4K items are read, where HDR is common and it decides
// the step.
func (l *Linker) plexWithHDR(ctx context.Context, m domain.MediaServer, v plexVideo, asked *int) []copyVideo {
	vs := v.videos()
	if !slices.ContainsFunc(vs, func(c copyVideo) bool { return c.lines() >= 2160 }) || *asked >= plexHDRAsks || v.RatingKey == "" {
		return vs
	}
	*asked++
	b, err := l.do(ctx, m, http.MethodGet, "/library/metadata/"+url.PathEscape(v.RatingKey), nil)
	if err != nil {
		return vs
	}
	type stream struct {
		Type     int    `xml:"streamType,attr"`
		DoVi     string `xml:"DOVIPresent,attr"`
		Transfer string `xml:"colorTrc,attr"`
	}
	var mc struct {
		Videos []struct {
			Media []struct {
				Part []struct {
					Streams []stream `xml:"Stream"`
				} `xml:"Part"`
			} `xml:"Media"`
		} `xml:"Video"`
	}
	if outbound.UnmarshalXML(b, &mc) != nil || len(mc.Videos) == 0 {
		return vs
	}
	for i, md := range mc.Videos[0].Media {
		if i >= len(vs) {
			break
		}
		for _, p := range md.Part {
			for _, st := range p.Streams {
				if st.Type != 1 {
					continue
				}
				hdr := map[string]string{"smpte2084": "HDR10", "arib-std-b67": "HLG"}[strings.ToLower(st.Transfer)]
				switch {
				case st.DoVi == "1" && hdr != "":
					hdr = "DOVIWithHDR10" // a base layer other players read
				case st.DoVi == "1":
					hdr = "DOVI"
				}
				vs[i].hdr = hdr
			}
		}
	}
	return vs
}

// plexVideo is one entry of a Plex library list.
type plexVideo struct {
	RatingKey string `xml:"ratingKey,attr"`
	GUID      string `xml:"guid,attr"`
	Guids     []struct {
		ID string `xml:"id,attr"`
	} `xml:"Guid"`
	Show    string `xml:"grandparentRatingKey,attr"`
	Season  int    `xml:"parentIndex,attr"`
	Episode int    `xml:"index,attr"`
	Media   []struct {
		Res   string `xml:"videoResolution,attr"`
		Video string `xml:"videoCodec,attr"`
		Audio string `xml:"audioCodec,attr"`
		Width int    `xml:"width,attr"`
		Lines int    `xml:"height,attr"`
		Part  []struct {
			File string `xml:"file,attr"`
		} `xml:"Part"`
	} `xml:"Media"`
}

func (v plexVideo) ids() []string {
	var out []string
	for _, g := range append([]string{v.GUID}, guidIDs(v.Guids)...) {
		if id := plexGUID(g); id != "" {
			out = append(out, id)
		}
	}
	return out
}

func (v plexVideo) videos() []copyVideo {
	var out []copyVideo
	for _, m := range v.Media {
		c := copyVideo{width: m.Width, height: m.Lines, res: m.Res, video: m.Video, audio: m.Audio}
		if len(m.Part) > 0 {
			c.file = m.Part[0].File
		}
		out = append(out, c)
	}
	return out
}

// plexVideos reads a section's items of one Plex type, a page at a time.
func (l *Linker) plexVideos(ctx context.Context, m domain.MediaServer, section, typ string, each func(plexVideo)) error {
	for start := 0; ; start += watchPage {
		b, err := l.do(ctx, m, http.MethodGet, "/library/sections/"+url.PathEscape(section)+"/all?type="+typ+"&includeGuids=1"+plexRange(start), nil)
		if err != nil {
			return err
		}
		var mc struct {
			Videos      []plexVideo `xml:"Video"`
			Directories []plexVideo `xml:"Directory"`
		}
		if err := outbound.UnmarshalXML(b, &mc); err != nil {
			return errors.New("the server's answer was not a Plex library list")
		}
		list := append(mc.Videos, mc.Directories...)
		for _, v := range list {
			each(v)
		}
		if len(list) < watchPage {
			return nil
		}
	}
}

// jellyCopyItem is one movie, series or episode of a Jellyfin or Emby list.
type jellyCopyItem struct {
	ID           string            `json:"Id"`
	ProviderIDs  map[string]string `json:"ProviderIds"`
	Show         string            `json:"SeriesId"`
	Season       int               `json:"ParentIndexNumber"`
	Episode      int               `json:"IndexNumber"`
	LastEpisode  int               `json:"IndexNumberEnd"` // a file of two episodes or more
	MediaSources []struct {
		Path         string `json:"Path"`
		MediaStreams []struct {
			Type           string
			Codec          string
			Profile        string
			Width, Height  int
			VideoRange     string
			VideoRangeType string
		}
	}
}

func (it jellyCopyItem) ids() []string { return jellyIDs(it.ProviderIDs) }

// jellyIDs are an item's ids as the Library names them (tvdb:1).
func jellyIDs(provider map[string]string) []string {
	var out []string
	for k, v := range provider {
		if k = strings.ToLower(k); v != "" && (k == "tvdb" || k == "tmdb" || k == "imdb") {
			out = append(out, k+":"+v)
		}
	}
	return out
}

func (it jellyCopyItem) videos() []copyVideo {
	var out []copyVideo
	for _, s := range it.MediaSources {
		c := copyVideo{file: s.Path}
		for _, st := range s.MediaStreams {
			switch {
			case st.Type == "Video" && c.video == "":
				c.video, c.width, c.height = st.Codec, st.Width, st.Height
				c.hdr = st.VideoRangeType
				if c.hdr == "" {
					c.hdr = st.VideoRange
				}
			case st.Type == "Audio" && c.audio == "":
				c.audio = st.Codec
				if strings.Contains(st.Profile, "DTS-HD MA") {
					c.audio = "dts_hd_ma"
				}
			}
		}
		out = append(out, c)
	}
	return out
}

func (l *Linker) jellyCopyRows(ctx context.Context, m domain.MediaServer, keys []string) ([]mediafiles.ServerCopyRow, error) {
	libs, err := l.Libraries(ctx, m)
	if err != nil {
		return nil, err
	}
	var out []mediafiles.ServerCopyRow
	for _, lib := range libs {
		if !slices.Contains(keys, lib.Key) {
			continue
		}
		switch lib.Kind {
		case "movie":
			err = l.jellyCopyList(ctx, m, lib.Key, "Movie", "ProviderIds,MediaSources", func(it jellyCopyItem) {
				out = appendCopy(out, "movie", it.ids(), 0, 0, it.videos())
			})
		case "show":
			shows := map[string][]string{}
			err = l.jellyCopyList(ctx, m, lib.Key, "Series", "ProviderIds", func(it jellyCopyItem) { shows[it.ID] = it.ids() })
			if err == nil {
				err = l.jellyCopyList(ctx, m, lib.Key, "Episode", "MediaSources", func(it jellyCopyItem) {
					for e := it.Episode; e <= max(it.Episode, it.LastEpisode) && e < it.Episode+10; e++ {
						out = appendCopy(out, "show", shows[it.Show], it.Season, e, it.videos())
					}
				})
			}
		}
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (l *Linker) jellyCopyList(ctx context.Context, m domain.MediaServer, parent, itemType, fields string, each func(jellyCopyItem)) error {
	for start := 0; ; start += watchPage {
		b, err := l.do(ctx, m, http.MethodGet, "/Items?Recursive=true&IncludeItemTypes="+itemType+"&ParentId="+url.QueryEscape(parent)+
			"&CollapseBoxSetItems=false&Fields="+fields+"&EnableImages=false&EnableUserData=false&StartIndex="+strconv.Itoa(start)+"&Limit="+strconv.Itoa(watchPage), nil)
		if err != nil {
			return err
		}
		var r struct{ Items []jellyCopyItem }
		if err := json.Unmarshal(b, &r); err != nil {
			return errors.New("the server's answer was not an item list")
		}
		for _, it := range r.Items {
			each(it)
		}
		if len(r.Items) < watchPage {
			return nil
		}
	}
}

// appendCopy adds the item's best file under each id. A file the server
// gives no picture size for is left out.
func appendCopy(out []mediafiles.ServerCopyRow, kind string, ids []string, season, episode int, videos []copyVideo) []mediafiles.ServerCopyRow {
	best, lines := copyVideo{}, 0
	for _, v := range videos {
		if n := v.lines(); n > lines {
			best, lines = v, n
		}
	}
	if lines == 0 {
		return out
	}
	name := best.file[strings.LastIndexAny(best.file, `/\`)+1:]
	if i := strings.LastIndexByte(name, '.'); i > 0 && len(name)-i <= 5 {
		name = name[:i]
	}
	c := mediafiles.ServerCopy{Season: season, Episode: episode, Name: name, MediaInfo: best.mediaInfo(lines)}
	for _, id := range ids {
		out = append(out, mediafiles.ServerCopyRow{Kind: kind, Ref: id, Copy: c})
	}
	return out
}

// lines is the resolution step of the picture. Width counts too: a wide
// film cropped to 800 lines is still 1080p.
func (v copyVideo) lines() int {
	switch r := strings.ToLower(v.res); {
	case r == "4k":
		return 2160
	case r == "sd":
		return 480
	case r != "":
		if n, err := strconv.Atoi(strings.TrimRight(r, "p")); err == nil {
			return n
		}
	}
	switch {
	case v.width >= 3000 || v.height > 1100:
		return 2160
	case v.width >= 1700 || v.height > 800:
		return 1080
	case v.width >= 1200 || v.height > 576:
		return 720
	case v.width > 0 || v.height > 0:
		return 480
	}
	return 0
}

// mediaInfo is the copy in the words the file inspection writes.
func (v copyVideo) mediaInfo(lines int) map[string]any {
	info := map[string]any{"resolution": strconv.Itoa(lines) + "p"}
	codec := strings.ToLower(v.video)
	if codec == "mpeg2video" {
		codec = "mpeg2"
	}
	if codec != "" {
		info["video_codec"] = codec
	}
	audio := strings.ToLower(v.audio)
	if audio == "dca" {
		audio = "dts"
	}
	if audio != "" {
		info["audio_codec"] = audio
	}
	switch h := strings.ToUpper(v.hdr); {
	case strings.Contains(h, "DOVIWITHHDR"):
		info["hdr"] = "DV+HDR10"
	case strings.Contains(h, "DOVI"):
		info["hdr"] = "DV"
	case strings.Contains(h, "HLG"):
		info["hdr"] = "HLG"
	case strings.Contains(h, "HDR"):
		info["hdr"] = "HDR10"
	}
	return info
}
