package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

type musicServer http.HandlerFunc

func (f musicServer) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	f(w, r)
	return w.Result(), nil
}

// gatedMusic is the metadata server behind the app's real Gate. Run it in a
// synctest bubble, so the Gate's waits take no real time.
func gatedMusic(t *testing.T, h http.HandlerFunc) *Service {
	t.Helper()
	outbound.Reset()
	t.Cleanup(outbound.Reset)
	s, err := NewService(ServiceOptions{URL: "https://metadata.example", HTTP: &http.Client{Transport: &Gate{Next: musicServer(h)}},
		Access: func(context.Context) (string, error) { return "fixture-installation", nil }})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// albumOf answers an album of n one-track editions; odd, when set, answers
// for edition number i itself and returns true.
func albumOf(n int, odd func(w http.ResponseWriter, i int, id string) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := musicRequestID(r)
		if id == serviceAlbumID {
			serviceReply(w, "musicbrainz", id, musicItem(id, "release-group", "Album", map[string]any{"id": id, "releases": oversizedReleases(n)}))
			return
		}
		var i int
		_, _ = fmt.Sscanf(id[24:], "%d", &i)
		if odd == nil || !odd(w, i, id) {
			oneTrackRelease(w, id)
		}
	}
}

// #2211: the Gate lets five requests a second through once its burst is
// spent and an album takes one request an edition, so big albums one after
// another need longer than a page's 18 seconds.
func TestServicePressingsBigAlbumsInARow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := gatedMusic(t, albumOf(155, nil)).Artists(&serviceDirectMusic{pressErr: ErrSourceOff})
		for album := range 3 {
			start := time.Now()
			got, err := a.Pressings(context.Background(), serviceAlbumID)
			if len(got) != 155 || !errors.Is(err, ErrListCut) {
				t.Fatalf("album %d: %d editions, %v, after %s", album, len(got), err, time.Since(start))
			}
		}
	})
}

// A page still gives up after 18 seconds.
func TestServicePressingsPageKeepsShortLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := gatedMusic(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/metadata/v1/music/album/"+serviceAlbumID {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			albumOf(300, nil)(w, r)
		})
		start := time.Now()
		_, err := s.Artists(nil).Pressings(MemberLookup(context.Background()), serviceAlbumID)
		if took := time.Since(start); !errors.Is(err, context.DeadlineExceeded) || took > 19*time.Second {
			t.Fatalf("%v after %s", err, took)
		}
	})
}

// #2211: a release can have one medium numbered 2 (one cassette of a set, In
// Rainbows); it is read, not refused.
func TestServicePressingsLoneSecondDisc(t *testing.T) {
	s := testService(t, albumOf(1, func(w http.ResponseWriter, _ int, id string) bool {
		serviceReply(w, "musicbrainz", id, musicItem(id, "release", "Pressing", map[string]any{
			"id": id, "title": "Pressing", "release-group": map[string]any{"id": serviceAlbumID},
			"media": []any{map[string]any{"position": 2, "format": "Cassette", "track-count": 1, "tracks": []any{map[string]any{
				"id": serviceTrackID, "position": 1, "title": "T", "length": 1000, "recording": map[string]any{"id": serviceRecordingID}}}}},
		}))
		return true
	}))
	got, _ := s.Artists(nil).Pressings(context.Background(), serviceAlbumID)
	if len(got) != 1 || len(got[0].Tracks) != 1 || got[0].Tracks[0].Disc != 2 {
		t.Fatalf("%+v", got)
	}
}

// One edition that is gone or odd is left out; the others still load.
func TestServicePressingsOneBadEditionIsLeftOut(t *testing.T) {
	for name, bad := range map[string]func(w http.ResponseWriter, id string){
		"gone":        func(w http.ResponseWriter, _ string) { w.WriteHeader(http.StatusNotFound) },
		"odd answer":  func(w http.ResponseWriter, _ string) { _, _ = io.WriteString(w, "{}") },
		"other album": func(w http.ResponseWriter, id string) { badRelease(w, id, servicePressingID, []any{}) },
		"no tracklist": func(w http.ResponseWriter, id string) {
			badRelease(w, id, serviceAlbumID, []any{map[string]any{"position": 1}})
		},
	} {
		for _, at := range []int{0, 5, 19} {
			t.Run(fmt.Sprint(name, " ", at), func(t *testing.T) {
				s := testService(t, albumOf(20, func(w http.ResponseWriter, i int, id string) bool {
					if i == at {
						bad(w, id)
					}
					return i == at
				}))
				got, err := s.Artists(&serviceDirectMusic{pressErr: ErrSourceOff}).Pressings(context.Background(), serviceAlbumID)
				if len(got) != 19 || !errors.Is(err, ErrEditionsLeftOut) || !errors.Is(err, ErrListCut) {
					t.Fatalf("%d editions, %v", len(got), err)
				}
			})
		}
	}
}

func badRelease(w http.ResponseWriter, id, album string, media []any) {
	serviceReply(w, "musicbrainz", id, musicItem(id, "release", "Pressing", map[string]any{
		"id": id, "title": "Pressing", "release-group": map[string]any{"id": album}, "media": media}))
}

// A server that turns requests down, or is still fetching an edition, fails
// the album with its own reason, so the Library asks again; what was read is
// not stored as if it were the list.
func TestServicePressingsServerNotReadyFailsTheAlbum(t *testing.T) {
	for code, want := range map[int]error{http.StatusTooManyRequests: ErrServiceBusy, http.StatusAccepted: ErrServicePending, http.StatusBadGateway: ErrServiceUnavailable} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var asked atomic.Int32
				s := gatedMusic(t, albumOf(60, func(w http.ResponseWriter, i int, _ string) bool {
					if i < 10 {
						return false
					}
					asked.Add(1)
					w.Header().Set("Retry-After", "1")
					w.WriteHeader(code)
					_ = json.NewEncoder(w).Encode(map[string]any{})
					return true
				}))
				_, err := s.Artists(&serviceDirectMusic{pressErr: ErrSourceOff}).Pressings(context.Background(), serviceAlbumID)
				if !errors.Is(err, want) || errors.Is(err, ErrListCut) {
					t.Fatalf("got %v, want %v", err, want)
				}
				// Each of the fetches under way may ask up to three times.
				if n := asked.Load(); n > 3*servicePressingFetches {
					t.Fatalf("went on asking after the refusal: %d requests", n)
				}
			})
		})
	}
}

// An edition the server is slow to answer once is asked again; the album loads.
func TestServicePressingsSlowEditionAskedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var slowed atomic.Bool
		s := gatedMusic(t, albumOf(3, func(_ http.ResponseWriter, i int, _ string) bool {
			if i == 1 && !slowed.Swap(true) {
				time.Sleep(serviceCallTimeout + time.Second)
			}
			return false
		}))
		got, err := s.Artists(nil).Pressings(context.Background(), serviceAlbumID)
		if len(got) != 3 || !errors.Is(err, ErrListCut) {
			t.Fatalf("%d editions, %v", len(got), err)
		}
	})
}

// One edition is one request, whatever the album has; the others are never
// asked for, not even when the server has no answer yet.
func TestServicePressingsOneEdition(t *testing.T) {
	const album = `{"mbid":"` + serviceAlbumID + `","edition_count":30,"edition":{"id":"` + serviceAlbumID + `","title":"Album","status":"Official"},"tracks":[{"title":"Song","number":"1","disc":1,"recording":"` + serviceAlbumID + `"}]}`
	for name, tc := range map[string]struct {
		code  int
		body  string
		songs int
		want  error
	}{
		"kept":         {200, album, 1, ErrListCut},
		"no songs yet": {200, `{"mbid":"` + serviceAlbumID + `"}`, 0, nil},
		"unknown":      {404, `{}`, 0, ErrArtistNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			var asked atomic.Int32
			s := testService(t, func(w http.ResponseWriter, r *http.Request) {
				asked.Add(1)
				if r.URL.Path != "/metadata/v1/music/album/"+serviceAlbumID {
					t.Errorf("asked %s", r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.code)
				_, _ = io.WriteString(w, tc.body)
			})
			ps, err := s.Artists(&serviceDirectMusic{pressErr: ErrSourceOff}).Pressings(OneEdition(context.Background()), serviceAlbumID)
			if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) || asked.Load() != 1 {
				t.Fatalf("%v after %d requests", err, asked.Load())
			}
			if got := len(ps); got != min(tc.songs, 1) || got == 1 && len(ps[0].Tracks) != tc.songs {
				t.Fatalf("pressings %+v", ps)
			}
		})
	}
}

// ownKeysMusic is MusicBrainz asked directly; it notes how it was asked.
type ownKeysMusic struct {
	serviceDirectMusic
	member bool
	limit  time.Duration
}

func (d *ownKeysMusic) Pressings(ctx context.Context, id string) ([]Pressing, error) {
	d.member = IsMemberLookup(ctx)
	if end, ok := ctx.Deadline(); ok {
		d.limit = time.Until(end)
	}
	return []Pressing{{MBID: serviceAlbumID, Status: "official", Tracks: []Track{{Disc: 1, Number: 1, Name: "Song"}}}}, ErrListCut
}

// With the owner's own keys the server is off: MusicBrainz is asked in the
// ordinary line, with time to wait behind a refresh.
func TestServicePressingsOneEditionOwnKeys(t *testing.T) {
	outbound.Reset()
	t.Cleanup(outbound.Reset)
	off := refusalRT(func(*http.Request) (*http.Response, error) { return nil, ErrSourceOff })
	s, err := NewService(ServiceOptions{URL: "https://metadata.example", HTTP: &http.Client{Transport: off},
		Access: func(context.Context) (string, error) { return "fixture-installation", nil }})
	if err != nil {
		t.Fatal(err)
	}
	d := &ownKeysMusic{}
	ps, err := s.Artists(d).Pressings(OneEdition(context.Background()), serviceAlbumID)
	if len(ps) != 1 || !errors.Is(err, ErrListCut) {
		t.Fatalf("%+v, %v", ps, err)
	}
	if d.member || d.limit < time.Minute {
		t.Fatalf("asked as a member %v, with %s to wait", d.member, d.limit)
	}
}
