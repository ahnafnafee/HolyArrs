package sources

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// A UNIT3D Source is any tracker that runs UNIT3D: the person gives its
// address and API token, and one reader serves them all.
const siteUnit3D = "unit3d"

type unit3dAnswer struct {
	Data []struct {
		Attributes unit3dAttrs `json:"attributes"`
	} `json:"data"`
}

type unit3dAttrs struct {
	Name         string     `json:"name"`
	MediaInfo    string     `json:"media_info"`
	BDInfo       string     `json:"bd_info"`
	Size         looseValue `json:"size"`
	NumFile      looseValue `json:"num_file"`
	Freeleech    looseValue `json:"freeleech"`
	DoubleUpload looseValue `json:"double_upload"`
	Seeders      looseValue `json:"seeders"`
	Leechers     looseValue `json:"leechers"`
	TMDb         looseValue `json:"tmdb_id"`
	IMDb         looseValue `json:"imdb_id"`
	TVDB         looseValue `json:"tvdb_id"`
	CreatedAt    string     `json:"created_at"`
	DownloadLink string     `json:"download_link"`
	MagnetLink   looseValue `json:"magnet_link"`
	DetailsLink  string     `json:"details_link"`
}

// looseValue is one field as any UNIT3D version writes it: a number, a
// numeric string ("12", "tt0123", "100%"), a bool or null. Older versions
// send ids as strings and freeleech as true or false; a strict type would
// lose the whole answer over one field.
type looseValue struct{ raw string }

func (v *looseValue) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		v.raw = strings.TrimSpace(s)
	} else if string(b) != "null" {
		v.raw = strings.TrimSpace(string(b))
	}
	return nil
}

// num reads the digits it holds, after a tt prefix or before a % sign; 0 for none.
func (v looseValue) num() int64 {
	s := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(v.raw), "tt"), "%")
	if f, err := strconv.ParseFloat(s, 64); err == nil && f > 0 {
		return int64(f)
	}
	return 0
}

// full says the whole download is free: "100%", 100, or true and 1 from
// versions that only had on and off.
func (v looseValue) full() bool {
	if strings.HasSuffix(v.raw, "%") || v.num() > 1 {
		return v.num() >= 100
	}
	return v.yes()
}

func (v looseValue) yes() bool { return v.raw == "true" || v.num() > 0 }

func (v looseValue) count() *int {
	if _, err := strconv.ParseFloat(v.raw, 64); err != nil {
		return nil
	}
	return intPtr(int(v.num()))
}

// unit3dSearch asks by one id first, since the site's filters all have to
// match and a release may lack any of them, then by name when that finds
// nothing.
func (c *Client) unit3dSearch(ctx context.Context, base string, q Query) ([]Item, error) {
	if c.cfg.APIKey == "" {
		return nil, &Error{Kind: KindLoginRefused, Msg: "UNIT3D needs your API token"}
	}
	if q.feed {
		return c.unit3dFilter(ctx, base, url.Values{"sortField": {"created_at"}, "sortDirection": {"desc"}})
	}
	if v := unit3dByID(q); v != nil {
		items, err := c.unit3dFilter(ctx, base, v)
		if err != nil || len(items) > 0 {
			return items, err
		}
		if err := c.wait(ctx); err != nil {
			return nil, err
		}
	}
	name := siteText(q)
	if name == "" {
		return nil, ErrNothingToSearch
	}
	return c.unit3dFilter(ctx, base, url.Values{"name": {name}})
}

// unit3dByID is the id search for q, or nil when q has no id the site takes or
// asks for an episode by words or by date.
func unit3dByID(q Query) url.Values {
	if q.Music || q.Words != "" || strings.Contains(q.Episode, "/") {
		return nil
	}
	v := url.Values{}
	imdb := strings.TrimLeft(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(q.IMDb)), "tt"), "0")
	switch {
	case q.TMDb > 0:
		v.Set("tmdbId", strconv.Itoa(q.TMDb))
	case q.TV && q.TVDB > 0:
		v.Set("tvdbId", strconv.Itoa(q.TVDB))
	case imdb != "":
		v.Set("imdbId", imdb)
	default:
		return nil
	}
	if q.TV && (q.Season > 0 || q.Episode != "") {
		v.Set("seasonNumber", strconv.Itoa(q.Season))
		if n, err := strconv.Atoi(q.Episode); err == nil {
			v.Set("episodeNumber", strconv.Itoa(n))
		}
	}
	return v
}

func (c *Client) unit3dFilter(ctx context.Context, base string, v url.Values) ([]Item, error) {
	v.Set("perPage", "100")
	// The token goes in a header so no address ever holds it.
	head := http.Header{"Authorization": {"Bearer " + c.cfg.APIKey}, "Accept": {"application/json"}}
	body, err := c.send(ctx, http.MethodGet, base+"/api/torrents/filter?"+v.Encode(), nil, head)
	if err != nil {
		return nil, err
	}
	return parseUnit3D(body)
}

func parseUnit3D(body []byte) ([]Item, error) {
	var a unit3dAnswer
	if err := json.Unmarshal(body, &a); err != nil || a.Data == nil {
		return nil, &Error{Kind: KindBroken, Msg: "the answer is not a UNIT3D torrent list"}
	}
	out := make([]Item, 0, len(a.Data))
	for _, d := range a.Data {
		x := d.Attributes
		it := Item{
			Title: strings.TrimSpace(x.Name), Link: unit3dKeyless(x.DownloadLink), InfoURL: webLink(x.DetailsLink), GUID: x.DetailsLink,
			Protocol: "torrent", Size: x.Size.num(), Files: int(x.NumFile.num()), Seeders: x.Seeders.count(),
			TMDb: int(x.TMDb.num()), TVDB: int(x.TVDB.num()),
			// "100%" on current versions, true on older ones; a part discount still counts against the ratio.
			Freeleech: x.Freeleech.full(), DoubleUpload: x.DoubleUpload.yes(),
			Languages: mediaInfoLanguages(x.MediaInfo),
		}
		if len(it.Languages) == 0 {
			it.Languages = bdInfoLanguages(x.BDInfo)
		}
		it.AudioListed = len(it.Languages) > 0
		if n := x.IMDb.num(); n > 0 {
			it.IMDb = strconv.FormatInt(n, 10)
		}
		if l := x.Leechers.count(); it.Seeders != nil && l != nil {
			it.Peers = intPtr(*it.Seeders + *l)
		}
		if t, err := time.Parse(time.RFC3339Nano, x.CreatedAt); err == nil {
			it.Published = t.UTC()
		}
		// Sites with magnet links on give the hash there; the .torrent link is still the one to fetch.
		it.InfoHash = MagnetHash(x.MagnetLink.raw)
		if it.Title == "" || it.Link == "" {
			continue
		}
		out = append(out, it)
	}
	return out, nil
}

// mediaInfoLanguages reads the audio tracks' languages from a MediaInfo text
// report. A commentary track says nothing about the film's languages.
func mediaInfoLanguages(report string) []string {
	var langs []string
	audio, commentary, language := false, false, ""
	end := func() {
		if audio && !commentary {
			langs = addLanguages(langs, language)
		}
		audio, commentary, language = false, false, ""
	}
	for _, line := range strings.Split(report, "\n") {
		line = strings.TrimSpace(line)
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			// A section name ("Audio", "Audio #2", "Text #1") or a blank line.
			if line != "" {
				end()
				audio = line == "Audio" || strings.HasPrefix(line, "Audio #")
			}
			continue
		}
		switch strings.TrimSpace(key) {
		case "Language":
			language = strings.TrimSpace(value)
		case "Title":
			commentary = strings.Contains(strings.ToLower(value), "commentary")
		}
	}
	end()
	return langs
}

// bdInfoLanguages reads the audio languages of a disc's BDInfo report: the
// quick summary's "Audio: English / DTS-HD Master Audio / ..." lines, or the
// full report's AUDIO table, whose second column is the language.
func bdInfoLanguages(report string) []string {
	var langs []string
	table := false
	for _, line := range strings.Split(report, "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "Audio:"); ok {
			if lang, _, _ := strings.Cut(rest, "/"); !strings.Contains(strings.ToLower(rest), "commentary") {
				langs = addLanguages(langs, strings.TrimSpace(lang))
			}
			continue
		}
		if strings.HasSuffix(line, ":") && line == strings.ToUpper(line) {
			// A section heading: AUDIO:, SUBTITLES:, FILES: ...
			table = line == "AUDIO:"
			continue
		}
		if cols := bdColumns.Split(line, -1); table && len(cols) >= 2 && !strings.Contains(strings.ToLower(line), "commentary") && cols[0] != "Codec" && !strings.HasPrefix(cols[0], "---") {
			langs = addLanguages(langs, cols[1])
		}
	}
	return langs
}

var bdColumns = regexp.MustCompile(`\s{2,}`)

// unit3dDownload is a download link: /torrent/download/<id>.<rsskey>.
var unit3dDownload = regexp.MustCompile(`^(.*/torrent/download/)(\d+)\.[^/?#]+$`)

// unit3dKeyless takes the person's rsskey out of a download link, so a stored
// Release never holds it; unit3dGrabLink asks the tracker for it again at
// grab time, which also keeps working after the person resets it. A link of
// another shape is kept as it is.
func unit3dKeyless(link string) string {
	if m := unit3dDownload.FindStringSubmatch(link); m != nil {
		return m[1] + m[2]
	}
	return link
}

var unit3dKeylessLink = regexp.MustCompile(`/torrent/download/(\d+)$`)

// unit3dGrabLink turns a stored keyless link back into the tracker's own
// download link, read from its API with the person's token.
func (c *Client) unit3dGrabLink(ctx context.Context, link string) (string, error) {
	m := unit3dKeylessLink.FindStringSubmatch(link)
	if m == nil {
		return link, nil
	}
	if c.cfg.APIKey == "" {
		return "", &Error{Kind: KindLoginRefused, Msg: "UNIT3D needs your API token"}
	}
	head := http.Header{"Authorization": {"Bearer " + c.cfg.APIKey}, "Accept": {"application/json"}}
	body, err := c.send(ctx, http.MethodGet, strings.TrimRight(c.cfg.URL, "/")+"/api/torrents/"+m[1], nil, head)
	if err != nil {
		return "", err
	}
	// The single-torrent answer is not wrapped in "data" on current versions; older ones wrap it.
	var one struct {
		Attributes unit3dAttrs `json:"attributes"`
		Data       struct {
			Attributes unit3dAttrs `json:"attributes"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &one) != nil {
		return "", &Error{Kind: KindBroken, Msg: "the tracker's answer for the torrent could not be read"}
	}
	got := cmp.Or(one.Attributes.DownloadLink, one.Data.Attributes.DownloadLink)
	if got == "" {
		return "", &Error{Kind: KindBroken, Msg: "the tracker gave no download link for the torrent; it may have been removed"}
	}
	return got, nil
}
