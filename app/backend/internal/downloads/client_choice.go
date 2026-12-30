package downloads

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"log"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// clientTimeout bounds one call to a client. A busy NAS client (for example
// during a recheck) can take longer than 15 s to answer.
const clientTimeout = 30 * time.Second

// tlsWait bounds a TLS hello. A plain http port (qBittorrent's) never answers
// one, so a short wait makes an https:// mistake show quickly.
var tlsWait = 5 * time.Second

// Back-off after a Downloader fails: 1 minute, doubling, at most 30.
const (
	backoffFirst = time.Minute
	backoffMost  = 30 * time.Minute
)

// Setting keys for the Downloader settings group.
const (
	SettingStallAfter      = "stalled_after_hours"
	SettingActAfter        = "stalled_act_hours"
	SettingSpacing         = "grab_spacing_seconds"
	SettingRemoveFailed    = "remove_failed"
	SettingFailDangerous   = "fail_dangerous"
	SettingReplaceVanished = "replace_vanished"
	SettingRemoveStalled   = "remove_stalled"
)

// KeepTag on a torrent (a qBittorrent tag, a Transmission label) stops the stall
// and dead torrent rules from giving up on it.
const KeepTag = "holyarrs-keep"

func keptByTag(j Job) bool {
	return slices.ContainsFunc(j.Tags, func(t string) bool { return strings.EqualFold(t, KeepTag) })
}

// settings holds the Downloader settings (group links), read once per sync.
type settings struct {
	stallAfter, actAfter time.Duration
	spacing              time.Duration
	removeFailed         bool
	failDangerous        bool
	replaceVanished      bool
	earlyEpisodes        bool
	// removeStalled off leaves stalled and dead torrents in the Downloader to seed.
	removeStalled bool
	// deadRule marks a failure from the dead or crawling torrent rule (set by failDead).
	deadRule bool
	// unpacked marks a failure from what a finished download's archives held (set by FailUnpacked).
	unpacked bool
	// downloaderStuck is set per Downloader for one sync (see downloaderStuck).
	downloaderStuck bool
	// The dead or crawling torrent rule; zero is off.
	deadMetadata time.Duration
	crawlKBps    float64
	crawlHours   time.Duration
}

// Client returns the HTTP client for one Downloader. It never follows a redirect
// to another host or scheme. Without allowLocal it refuses this machine and the
// local network, checking every address after DNS. Cloud metadata addresses
// (outbound.NotMetadata) and metadata names are refused even with allowLocal.
func Client(base string, allowLocal bool) *http.Client {
	allow := outbound.NotMetadata
	if !allowLocal {
		allow = outbound.PublicOnly
	}
	host, scheme := "", ""
	if u, err := url.Parse(base); err == nil {
		host, scheme = u.Host, u.Scheme
	}
	dial := policyDial(allow)
	return &http.Client{
		Timeout:   clientTimeout,
		Transport: &http.Transport{Proxy: nil, DialContext: dial, TLSHandshakeTimeout: tlsWait, MaxIdleConnsPerHost: 2},
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if r.URL.Host != host || r.URL.Scheme != scheme || len(via) > 3 {
				return errors.New("the Downloader sent us to another address")
			}
			return nil
		},
	}
}

// Check asks one Downloader for its version and records the answer.
func (m *Manager) Check(ctx context.Context, d domain.Downloader) (Health, error) {
	e, err := m.engine(ctx, d)
	if err != nil {
		return Health{}, err
	}
	h, err := e.Health(ctx)
	if err == nil {
		// Only SABnzbd: qBittorrent makes a missing category on the first add.
		// One the import set is made here, as the old apps' client had it.
		if s, ok := rawEngine(e).(*Sabnzbd); ok {
			for _, c := range d.OwnCategories() {
				if c == "" || c == "*" {
					continue
				}
				if has, cerr := s.HasCategory(ctx, c); cerr == nil && !has && !madeImported(ctx, s, d, c) {
					err = fmt.Errorf("%w (%s)", ErrNoCategory, c)
					break
				}
			}
		}
	}
	if errors.Is(err, ErrNoCategory) {
		// The client answers; only one category is missing. Health names it,
		// but the Downloader keeps taking grabs for its other categories.
		if firstLine(err.Error()) != d.LastError { // the same line again needs no write
			m.noteCategory(ctx, d.ID, err)
		}
		return h, err
	}
	if err != nil {
		m.downloaderFailed(ctx, d, err)
		return h, err
	}
	m.categoryFound(ctx, d)
	if m.Sync != nil && !m.Sync.View(d.ID).Fresh {
		m.Kick(d.ID) // The client answers again, so let the reader catch up now.
	}
	m.noteChecked(d.ID)
	return h, nil
}

// noteChecked keeps when a Downloader last answered, in memory: a write each
// minute would make Home and the Movies counts build again.
func (m *Manager) noteChecked(id int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.checked == nil {
		m.checked = map[int64]time.Time{}
	}
	m.checked[id] = m.now().UTC()
}

// lastChecked is the later of the saved check, which a change of state
// writes, and the last good answer since the start.
func (m *Manager) lastChecked(d domain.Downloader) *time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	if at, ok := m.checked[d.ID]; ok && (d.CheckedAt == nil || at.After(*d.CheckedAt)) {
		return &at
	}
	return d.CheckedAt
}

// CheckNow is a person's own test of a Downloader. It goes through even while
// the breaker holds calls back after failures, so a Downloader that is back
// (a restarted NZBGet) answers at once, and a good answer ends its rest.
func (m *Manager) CheckNow(ctx context.Context, d domain.Downloader) (Health, error) {
	if e, err := m.engine(ctx, d); err == nil {
		if g, ok := e.(*guardedEngine); ok {
			outbound.Clear(g.target)
		}
	}
	return m.Check(ctx, d)
}

// CheckAll asks every Downloader that is not paused or removed, once.
func (m *Manager) CheckAll(ctx context.Context) {
	dls, err := database.Select[domain.Downloader](ctx, m.Store.Read(), "downloaders", "removed = 0 AND state != 'disabled' ORDER BY id")
	if err != nil {
		return
	}
	for _, d := range dls {
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		_, _ = m.Check(cctx, d)
		cancel()
	}
}

// metadataName reports whether h names a cloud metadata service.
func metadataName(h string) bool {
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	switch h {
	case "metadata", "metadata.google.internal", "metadata.goog", "instance-data", "instance-data.ec2.internal", "metadata.azure.com", "metadata.platformequinix.com":
		return true
	}
	return false
}

// order lists the Downloaders a Release may go to now: by priority, with equal
// priorities taking turns, leaving out paused and resting ones. It also gives
// the reason for each one skipped.
func (m *Manager) order(all []domain.Downloader, now time.Time) ([]domain.Downloader, []string) {
	var ok []domain.Downloader
	var skipped []string
	for _, d := range all {
		switch {
		case d.State == "disabled":
			skipped = append(skipped, d.Name+" is paused")
		case d.BackoffUntil != nil && d.BackoffUntil.After(now):
			skipped = append(skipped, fmt.Sprintf("%s is resting until %s after failing", d.Name, d.BackoffUntil.UTC().Format("15:04 UTC")))
		default:
			ok = append(ok, d)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rr == nil {
		m.rr = map[string]int{}
	}
	var out []domain.Downloader
	for i := 0; i < len(ok); {
		j := i
		for j < len(ok) && ok[j].Priority == ok[i].Priority {
			j++
		}
		group := ok[i:j]
		key := ok[i].Protocol + ":" + strconv.Itoa(ok[i].Priority)
		turn := m.rr[key] % len(group)
		out = append(out, group[turn:]...)
		out = append(out, group[:turn]...)
		if len(group) > 1 {
			m.rr[key]++
		}
		i = j
	}
	return out, skipped
}

// space waits until the last send to the same host is at least the grab spacing
// old, then holds that host until the returned func is called.
func (m *Manager) space(ctx context.Context, base string) (func(), error) {
	host := base
	if u, err := url.Parse(base); err == nil && u.Host != "" {
		host = u.Hostname()
	}
	gap := m.settings(ctx).spacing
	m.mu.Lock()
	if m.hosts == nil {
		m.hosts = map[string]chan struct{}{}
		m.lastSend = map[string]time.Time{}
	}
	hm := m.hosts[host]
	if hm == nil {
		hm = make(chan struct{}, 1)
		m.hosts[host] = hm
	}
	m.mu.Unlock()
	select {
	case hm <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	m.mu.Lock()
	last, seen := m.lastSend[host]
	m.mu.Unlock()
	if wait := last.Add(gap).Sub(m.now()); seen && wait > 0 {
		if err := m.sleep(ctx, wait); err != nil {
			<-hm
			return nil, err
		}
	}
	return func() {
		m.mu.Lock()
		m.lastSend[host] = m.now()
		m.mu.Unlock()
		<-hm
	}, nil
}

func (m *Manager) sleep(ctx context.Context, d time.Duration) error {
	if m.Sleep != nil {
		return m.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// downloaderFailed records a failed call: the state in plain words, the error
// (never a key, since adapters strip addresses) and a back-off. A call the
// breaker held back never reached the Downloader, so it adds nothing: a short
// restart must not grow into a long rest.
func (m *Manager) downloaderFailed(ctx context.Context, d domain.Downloader, cause error) {
	m.markDown(d.ID)
	if errors.Is(cause, outbound.ErrSuppressed) {
		return
	}
	state := "unreachable"
	if errors.Is(cause, ErrAuth) {
		state = "auth_failed"
	}
	last := firstLine(cause.Error())
	// A bare timeout or hang-up gets the Test's second look, so health keeps
	// naming http or https after the next check.
	if c := doctor.Of(cause); (c == doctor.Unknown || c == doctor.Timeout) && !errors.Is(cause, context.Canceled) {
		if found := secondLook(cause, d.URL, d.AllowLocal); found != c && found != doctor.Unknown {
			last = doctor.Line(found)
		}
	}
	// One line when it goes down or the error changes, not one per check.
	if d.FailCount == 0 || d.State != state || d.LastError != last {
		log.Printf("downloaders: %s (%d): %s", d.Name, d.ID, last)
	}
	now := m.now()
	_ = m.Store.Write(ctx, func(tx *sql.Tx) error {
		var fails int
		var cur string
		if err := tx.QueryRow("SELECT fail_count, state FROM downloaders WHERE id = ?", d.ID).Scan(&fails, &cur); err != nil {
			return err
		}
		if cur == "disabled" {
			state = cur // A pause set by a person stays.
		}
		wait := backoffFirst << min(fails, 5)
		if wait > backoffMost {
			wait = backoffMost
		}
		_, err := tx.Exec("UPDATE downloaders SET state = ?, fail_count = fail_count + 1, backoff_until = ?, last_error = ?, checked_at = ?, updated_at = ? WHERE id = ?",
			state, database.FormatTime(now.Add(wait)), last, database.FormatTime(now), database.FormatTime(now), d.ID)
		return err
	})
	m.publish("downloader", map[string]any{"id": d.ID, "state": state})
}

// downloaderOK ends a back-off. It writes only when something changes. A
// missing-category line stays: only Check, which asks for the category, clears it.
func (m *Manager) downloaderOK(ctx context.Context, d domain.Downloader) {
	keep := doctor.OfText(d.LastError) == doctor.Category
	if (d.State == "ok" || d.State == "disabled") && d.FailCount == 0 && d.BackoffUntil == nil && (d.LastError == "" || keep) {
		return
	}
	if d.FailCount > 0 {
		log.Printf("downloaders: %s (%d): answering again", d.Name, d.ID)
	}
	now := m.now()
	_ = m.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE downloaders SET state = CASE WHEN state = 'disabled' THEN state ELSE 'ok' END, fail_count = 0, backoff_until = NULL,
			last_error = CASE WHEN ? THEN last_error ELSE '' END, checked_at = ?, updated_at = ? WHERE id = ?`, keep, database.FormatTime(now), database.FormatTime(now), d.ID)
		return err
	})
	m.publish("downloader", map[string]any{"id": d.ID, "state": "ok"})
	m.wantResend(d.ID)
	if d.FailCount > 0 && m.OnAnswering != nil {
		m.OnAnswering(ctx)
	}
}

func (m *Manager) settings(ctx context.Context) settings {
	st := settings{stallAfter: 6 * time.Hour, actAfter: 24 * time.Hour, spacing: 2 * time.Second, removeFailed: true, failDangerous: true, replaceVanished: true, removeStalled: true}
	rows, err := m.Store.Read().QueryContext(ctx, "SELECT key, value FROM settings WHERE grp = 'links'")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var k, v string
			if rows.Scan(&k, &v) != nil {
				continue
			}
			n, nerr := strconv.ParseFloat(v, 64)
			switch k {
			case SettingStallAfter:
				if nerr == nil && n > 0 {
					st.stallAfter = time.Duration(n * float64(time.Hour))
				}
			case SettingActAfter:
				if nerr == nil && n > 0 {
					st.actAfter = time.Duration(n * float64(time.Hour))
				}
			case SettingSpacing:
				if nerr == nil && n >= 0 {
					st.spacing = time.Duration(n * float64(time.Second))
				}
			case SettingRemoveFailed:
				st.removeFailed = v != "false"
			case SettingReplaceVanished:
				st.replaceVanished = v != "false"
			case SettingRemoveStalled:
				st.removeStalled = v != "false"
			case SettingEarlyEpisodes:
				st.earlyEpisodes = v == "true"
			case SettingDeadMetadata:
				if nerr == nil && n > 0 {
					st.deadMetadata = time.Duration(n * float64(time.Minute))
				}
			case SettingCrawlKBps:
				if nerr == nil && n > 0 {
					st.crawlKBps = n
				}
			case SettingCrawlHours:
				if nerr == nil && n > 0 {
					st.crawlHours = time.Duration(n * float64(time.Hour))
				}
			}
		}
	}
	if m.StallAfter > 0 {
		st.stallAfter = m.StallAfter
	}
	if m.ActAfter > 0 {
		st.actAfter = m.ActAfter
	}
	return st
}

// policyDial connects only where allow says yes, after DNS, and never to a
// metadata name.
func policyDial(allow func(net.IP) bool) func(ctx context.Context, network, addr string) (net.Conn, error) {
	d := outbound.PolicyDialer(allow)
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if h, _, err := net.SplitHostPort(addr); err == nil && metadataName(h) {
			return nil, &net.OpError{Op: "dial", Net: network, Err: outbound.ErrMetadataRefused}
		}
		return d.DialContext(ctx, network, addr)
	}
}

// sourceDownloader is the one Downloader the Release's Source sends to, or nil
// for any. A chosen Downloader that was removed, or is for the other protocol,
// counts as any.
func sourceDownloader(ctx context.Context, db database.Querier, rel domain.Release, all []domain.Downloader) *domain.Downloader {
	var src domain.Source
	if database.Get(ctx, db, "sources", rel.SourceID, &src) != nil || src.DownloaderID == nil {
		return nil
	}
	for i := range all {
		if all[i].ID == *src.DownloaderID {
			return &all[i]
		}
	}
	return nil
}

// versionDownloader returns a Version's chosen Downloader when it is among
// all, the active Downloaders of this Release's protocol. One that was
// removed or takes another protocol leaves the automatic selection in place.
func versionDownloader(v mediafiles.Version, all []domain.Downloader) *domain.Downloader {
	if v.DownloaderID == nil {
		return nil
	}
	for i := range all {
		if all[i].ID == *v.DownloaderID {
			return &all[i]
		}
	}
	return nil
}
