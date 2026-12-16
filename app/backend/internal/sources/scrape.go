package sources

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// ScrapeCounts is what one tracker says about one torrent.
type ScrapeCounts struct{ Seeders, Completed, Leechers int }

// ScrapeFunc asks trackers (host:port, UDP) how many seeders each info hash (40 hex) has. It gives one map per tracker that answered.
type ScrapeFunc func(ctx context.Context, trackers, hashes []string) []map[string]ScrapeCounts

// defaultScrape is what a Searcher without its own Scrape uses. Tests swap it so none reaches the network.
var defaultScrape ScrapeFunc = func(ctx context.Context, trackers, hashes []string) []map[string]ScrapeCounts {
	return scrapeAll(ctx, outbound.PolicyDialer(outbound.PublicOnly).DialContext, trackers, hashes)
}

const (
	scrapeProtocolID  = 0x41727101980
	scrapeTrackerWait = 4 * time.Second
	scrapeOverallWait = 6 * time.Second
	scrapeBatch       = 70
	maxScrapeTrackers = 8
)

var defaultTrackers = []string{
	"tracker.opentrackr.org:1337",
	"open.demonii.com:1337",
	"tracker.torrent.eu.org:451",
	"open.stealth.si:80",
}

type dialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// scrapeAll asks every tracker at once and gives up on all of them after scrapeOverallWait.
func scrapeAll(ctx context.Context, dial dialFunc, trackers, hashes []string) []map[string]ScrapeCounts {
	if len(trackers) > maxScrapeTrackers {
		trackers = trackers[:maxScrapeTrackers]
	}
	ctx, cancel := context.WithTimeout(ctx, scrapeOverallWait)
	defer cancel()
	var mu sync.Mutex
	var out []map[string]ScrapeCounts
	var wg sync.WaitGroup
	for _, t := range trackers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := scrapeTracker(ctx, dial, t, hashes)
			if err != nil || len(got) == 0 {
				return
			}
			mu.Lock()
			out = append(out, got)
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}

// scrapeTracker does the BEP 15 exchange with one tracker: connect, then scrape in packets of up to 70 hashes.
func scrapeTracker(ctx context.Context, dial dialFunc, tracker string, hashes []string) (map[string]ScrapeCounts, error) {
	ctx, cancel := context.WithTimeout(ctx, scrapeTrackerWait)
	defer cancel()
	conn, err := dial(ctx, "udp", tracker)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	// A cancelled context unblocks the read.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()

	tx := newTx()
	req := make([]byte, 16)
	binary.BigEndian.PutUint64(req[0:], scrapeProtocolID)
	binary.BigEndian.PutUint32(req[8:], 0)
	binary.BigEndian.PutUint32(req[12:], tx)
	resp, err := exchange(conn, req, tx, 0, 16)
	if err != nil {
		return nil, err
	}
	connID := binary.BigEndian.Uint64(resp[8:16])

	out := map[string]ScrapeCounts{}
	for start := 0; start < len(hashes); start += scrapeBatch {
		batch := hashes[start:min(start+scrapeBatch, len(hashes))]
		tx := newTx()
		req := make([]byte, 16, 16+20*len(batch))
		binary.BigEndian.PutUint64(req[0:], connID)
		binary.BigEndian.PutUint32(req[8:], 2)
		binary.BigEndian.PutUint32(req[12:], tx)
		for _, h := range batch {
			raw, err := hex.DecodeString(h)
			if err != nil || len(raw) != 20 {
				return nil, errors.New("bad info hash")
			}
			req = append(req, raw...)
		}
		resp, err := exchange(conn, req, tx, 2, 8+12*len(batch))
		if err != nil {
			return out, err
		}
		for i, h := range batch {
			o := 8 + 12*i
			out[h] = ScrapeCounts{
				Seeders:   int(binary.BigEndian.Uint32(resp[o:])),
				Completed: int(binary.BigEndian.Uint32(resp[o+4:])),
				Leechers:  int(binary.BigEndian.Uint32(resp[o+8:])),
			}
		}
	}
	return out, nil
}

func newTx() uint32 {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return binary.BigEndian.Uint32(b[:])
}

// exchange sends req and reads until a packet with this transaction id arrives; it must be the wanted action and at least minLen long.
func exchange(conn net.Conn, req []byte, tx, action uint32, minLen int) ([]byte, error) {
	if _, err := conn.Write(req); err != nil {
		return nil, err
	}
	buf := make([]byte, 2048)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			return nil, err
		}
		if n < 8 || binary.BigEndian.Uint32(buf[4:]) != tx {
			continue
		}
		switch a := binary.BigEndian.Uint32(buf); {
		case a == 3:
			return nil, errors.New("the tracker refused")
		case a != action || n < minLen:
			return nil, errors.New("the tracker's answer was malformed")
		}
		return buf[:n], nil
	}
}

// trackersFor is the default trackers plus the UDP trackers named in the magnet links, at most maxScrapeTrackers.
func trackersFor(links []string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(hp string) {
		hp = strings.ToLower(hp)
		if hp != "" && !seen[hp] && len(out) < maxScrapeTrackers {
			seen[hp] = true
			out = append(out, hp)
		}
	}
	for _, t := range defaultTrackers {
		add(t)
	}
	for _, l := range links {
		if !strings.HasPrefix(strings.ToLower(l), "magnet:") {
			continue
		}
		q, err := url.Parse(l)
		if err != nil {
			continue
		}
		for _, tr := range q.Query()["tr"] {
			u, err := url.Parse(tr)
			if err != nil || u.Scheme != "udp" || u.Port() == "" || u.Hostname() == "" {
				continue
			}
			add(u.Host)
		}
	}
	return out
}

// realSeeders replaces each torrent's seeder count with the most any tracker reports, when a tracker knows the torrent. Sites sometimes invent counts. A torrent no tracker knows (a private one) or no answer at all keeps the site's number. all is changed in place.
// Only listings that came with an info hash are checked: no .torrent link is read for this, since a private site counts every read as a download.
// judge, when given, says what the Pick rules make of the listings as they stand: only one they could take is asked about.
// It works in two passes. The first asks about the listings that claim seeders. Only when no tracker found a seeder for any of them (or none claimed any), the second asks about the listings that claim none, since old torrents can live on without a tracker knowing; one that really has seeders then competes with its real count.
func (s *Searcher) realSeeders(ctx context.Context, all []found, judge ...func([]found) []mediafiles.Verdict) {
	if !trackerCheckOn() {
		return
	}
	may := func(int) bool { return true }
	if len(judge) > 0 {
		vs := judge[0](all)
		may = func(i int) bool { return i < len(vs) && couldTake(vs[i]) }
	}
	first := make([]bool, len(all)) // the listings that claim seeders, noted before the first pass changes any count
	for i, f := range all {
		first[i] = f.item.Seeders != nil && *f.item.Seeders > 0
	}
	if s.scrapePass(ctx, all, func(i int) bool { return first[i] && may(i) }) {
		return
	}
	s.scrapePass(ctx, all, func(i int) bool { return !first[i] && may(i) })
}

// scrapePass scrapes the listings want accepts and says whether any torrent has a seeder according to the trackers.
func (s *Searcher) scrapePass(ctx context.Context, all []found, want func(int) bool) bool {
	var links, hashes []string
	byHash := map[string][]int{}
	for i, f := range all {
		if f.item.Protocol != "torrent" || !want(i) {
			continue
		}
		h := strings.ToLower(listingHash(f.item.InfoHash, f.item.Link))
		if len(h) != 40 {
			continue
		}
		if _, ok := byHash[h]; !ok {
			hashes = append(hashes, h)
		}
		byHash[h] = append(byHash[h], i)
		links = append(links, f.item.Link)
	}
	if len(hashes) == 0 {
		return false
	}
	scrape := s.Scrape
	if scrape == nil {
		scrape = scrapeFor()
	}
	return applyRealSeeders(all, byHash, scrape(ctx, trackersFor(links), hashes))
}

// pickRulesView is what the Pick rules of a movie or episode Slot make of listings, for the seeder check. A list that cannot be judged is not asked about.
func (s *Searcher) pickRulesView(ctx context.Context, c slotCtx, isShow bool, shows showSet, out, hand, skipGate bool) func([]found) []mediafiles.Verdict {
	return func(l []found) []mediafiles.Verdict {
		var v []mediafiles.Verdict
		var err error
		if isShow {
			_, v, err = s.judgeShow(ctx, shows, l, hand, skipGate, s.showRules(ctx))
		} else {
			_, v, err = s.judgeAll(ctx, c, l, out, hand, skipGate)
		}
		if err != nil {
			return nil
		}
		return v
	}
}

// couldTake says nothing but the seeder count stands against a Release.
func couldTake(v mediafiles.Verdict) bool {
	return !slices.ContainsFunc(v.Reasons, func(r mediafiles.Reason) bool { return r.Effect == "fail" && r.Rule != "seeders" })
}

func applyRealSeeders(all []found, byHash map[string][]int, answers []map[string]ScrapeCounts) (anySeeder bool) {
	for h, idx := range byHash {
		best, tracked := 0, false
		for _, a := range answers {
			c, ok := a[h]
			if !ok || c.Seeders+c.Leechers+c.Completed <= 0 {
				continue
			}
			tracked = true
			best = max(best, c.Seeders)
		}
		if !tracked {
			continue
		}
		anySeeder = anySeeder || best > 0
		for _, i := range idx {
			it := &all[i].item
			if it.Seeders != nil {
				c := *it.Seeders
				it.ClaimedSeeders = &c
			}
			n := best
			it.Seeders = &n
		}
	}
	return anySeeder
}
