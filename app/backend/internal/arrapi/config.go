package arrapi

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"maps"
	"math"
	"net/http"
	"reflect"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The settings objects of the old apps that Profilarr pushes: delay rules,
// the size table, media switches and naming. Each is kept as sent, so an
// app reads back what it wrote. Where HolyArrs has the same setting, it is
// applied too:
//
//   - the default delay rule (id 1) sets the protocol preference, both
//     waits and the skip-wait switch of the Pick rules sent to this side
//     (only one protocol on becomes a preference for it);
//   - the size table sets per-minute size limits per quality step on those
//     Pick rules (several old qualities on one step take the widest pair);
//   - the repack choice of the media switches sets their fixed re-release
//     rule;
//   - naming sets HolyArrs's rename switch and its colon, illegal-character
//     and multi-episode choices, for both sides.
//
// Extra delay rules, rename patterns (written in the old apps' words) and
// every other media switch are kept and answered back but change nothing.

type obj = map[string]any

// readJSONBody reads a JSON body (object or list) into v. It returns false
// after sending a 400.
func readJSONBody(w http.ResponseWriter, r *http.Request, v any) bool {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, bodyMax))
	if err == nil {
		err = json.Unmarshal(b, v)
	}
	if o, ok := v.(*obj); err == nil && ok && *o == nil {
		err = io.ErrUnexpectedEOF // null: there is no object to keep
	}
	if err != nil {
		message(w, http.StatusBadRequest, "the body is not valid JSON for this route")
		return false
	}
	return true
}

// num reads a JSON number, or a number written as text; 0 otherwise.
func num(v any) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	return fieldNum(v)
}

func flag(v any, def bool) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return def
}

// sameID reports whether a stored object has this id.
func sameID(o obj, id int64) bool { return int64(num(o["id"])) == id }

// sideConfig is what this side was sent that changes Pick rules; nil when
// never sent.
type sideConfig struct {
	delay obj
	sizes []obj
	media obj
}

func (h *handler) loadConfig(ctx context.Context) (sideConfig, error) {
	var c sideConfig
	var rules []obj
	if _, err := readConfig(ctx, h.Store, h.side, "delay", &rules); err != nil {
		return c, err
	}
	for _, o := range rules {
		if sameID(o, 1) {
			c.delay = o
		}
	}
	if _, err := readConfig(ctx, h.Store, h.side, "sizes", &c.sizes); err != nil {
		return c, err
	}
	_, err := readConfig(ctx, h.Store, h.side, "media", &c.media)
	return c, err
}

// fold puts what c maps onto into a Pick rules body.
func (c sideConfig) fold(b *mediafiles.PickRulesBody) {
	if d := c.delay; d != nil {
		usenet, torrent := flag(d["enableUsenet"], true), flag(d["enableTorrent"], true)
		prefer, _ := d["preferredProtocol"].(string)
		switch {
		case usenet && !torrent:
			prefer = "usenet"
		case torrent && !usenet:
			prefer = "torrent"
		case prefer != "usenet" && prefer != "torrent":
			prefer = "either"
		}
		b.Protocol = mediafiles.ProtocolRule{Prefer: prefer, WaitMinutesTorrent: waitOf(d["torrentDelay"]),
			WaitMinutesUsenet: waitOf(d["usenetDelay"]), SkipWaitAtGoodEnough: flag(d["bypassIfHighestQuality"], false)}
	}
	if c.sizes != nil {
		limits := map[string]mediafiles.SizeLimit{}
		for k, v := range b.SizeLimits {
			limits[k] = v
		}
		for step, l := range stepLimits(c.sizes) {
			limits[step] = l
		}
		b.SizeLimits = limits
	}
	if c.media != nil {
		if mode, ok := properModes[strOf(c.media["downloadPropersAndRepacks"])]; ok {
			b.ProperPolicy = mediafiles.ProperPolicy{Mode: mode}
		}
	}
}

// properModes maps the repack choice to the fixed re-release rule.
var properModes = map[string]string{"preferAndUpgrade": "take_any", "doNotUpgrade": "prefer_only", "doNotPrefer": "ignore"}

func strOf(v any) string { s, _ := v.(string); return s }

// waitOf reads a wait in minutes, held to what Pick rules allow (a week).
func waitOf(v any) int { return int(math.Max(0, math.Min(10080, num(v)))) }

const mib = int64(1) << 20

// noMax stands for "no largest size" on a step that has a smallest one:
// Pick rules want largest >= smallest, and 1 TiB a minute is never reached.
const noMax = int64(1) << 40

// stepLimits turns size-table rows (MB a minute, null or 0 largest for no
// limit) into per-minute limits per quality step.
func stepLimits(rows []obj) map[string]mediafiles.SizeLimit {
	type pair struct{ lo, hi int64 } // hi -1: no limit
	steps := map[string]*pair{}
	ladder := map[string]bool{}
	for _, s := range mediafiles.Ladder {
		ladder[s] = true
	}
	for _, row := range rows {
		q, _ := row["quality"].(obj)
		step := library.SizeStep(cmpOr(strOf(q["name"]), strOf(row["title"])))
		if !ladder[step] {
			continue
		}
		lo, hi := int64(math.Max(0, num(row["minSize"]))*float64(mib)), int64(math.Max(0, num(row["maxSize"]))*float64(mib))
		if hi == 0 {
			hi = -1
		}
		p, ok := steps[step]
		if !ok {
			steps[step] = &pair{lo, hi}
			continue
		}
		p.lo = min(p.lo, lo)
		if p.hi != -1 && (hi == -1 || hi > p.hi) {
			p.hi = hi
		}
	}
	out := map[string]mediafiles.SizeLimit{}
	for step, p := range steps {
		l := mediafiles.SizeLimit{Min: p.lo, Max: p.hi, PerMinute: true}
		switch {
		case p.hi == -1 && p.lo == 0:
			l.Max = 0
		case p.hi == -1 || p.hi < p.lo:
			l.Max = max(noMax, p.lo)
		}
		out[step] = l
	}
	return out
}

// listedConfig is loadConfig with the values the side lists for what it was
// never sent, so sending those back counts as no change.
func (h *handler) listedConfig(ctx context.Context) (sideConfig, error) {
	c, err := h.loadConfig(ctx)
	if err != nil {
		return c, err
	}
	if c.delay == nil {
		c.delay = defaultDelay()
	}
	if c.media == nil {
		c.media = defaultMedia()
	}
	c.sizes, err = h.currentSizes(ctx)
	return c, err
}

// foldImported puts on an imported body only what differs between was and c:
// what an app sends back as it read it, or a switch that means nothing here,
// leaves the sizes, waits and re-release rule the import or the owner set.
func (c sideConfig) foldImported(b *mediafiles.PickRulesBody, was sideConfig) {
	var before, after mediafiles.PickRulesBody
	was.fold(&before)
	c.fold(&after)
	if a, o := after.Protocol, before.Protocol; a != o {
		if a.Prefer != o.Prefer {
			b.Protocol.Prefer = a.Prefer
		}
		if a.WaitMinutesTorrent != o.WaitMinutesTorrent {
			b.Protocol.WaitMinutesTorrent = a.WaitMinutesTorrent
		}
		if a.WaitMinutesUsenet != o.WaitMinutesUsenet {
			b.Protocol.WaitMinutesUsenet = a.WaitMinutesUsenet
		}
		if a.SkipWaitAtGoodEnough != o.SkipWaitAtGoodEnough {
			b.Protocol.SkipWaitAtGoodEnough = a.SkipWaitAtGoodEnough
		}
	}
	if after.ProperPolicy != before.ProperPolicy {
		b.ProperPolicy = after.ProperPolicy
	}
	limits, old := maps.Clone(b.SizeLimits), importedLimits(was.sizes)
	if limits == nil {
		limits = map[string]mediafiles.SizeLimit{}
	}
	for step, l := range importedLimits(c.sizes) {
		if l != old[step] {
			limits[step] = l
		}
	}
	if len(limits) > 0 {
		b.SizeLimits = limits
	}
}

// importedLimits reads a size table as an import does, preferred sizes too.
func importedLimits(rows []obj) map[string]mediafiles.SizeLimit {
	l := make([]library.OldQualitySize, 0, len(rows))
	for _, row := range rows {
		q, _ := row["quality"].(obj)
		l = append(l, library.OldQualitySize{Quality: cmpOr(strOf(q["name"]), strOf(row["title"])),
			Min: num(row["minSize"]), Max: num(row["maxSize"]), Preferred: num(row["preferredSize"])})
	}
	return library.OldSizeLimits(l)
}

// refold applies this side's settings to every Pick rules body it was sent,
// and to imported ones what changed since was. A body the checks refuse is
// logged and left as it was.
func (h *handler) refold(ctx context.Context, r *http.Request, was sideConfig) error {
	c, err := h.loadConfig(ctx)
	if err != nil {
		return err
	}
	now, err := h.listedConfig(ctx)
	if err != nil {
		return err
	}
	ps, pushed, err := h.listedProfiles(ctx)
	if err != nil {
		return err
	}
	for _, p := range ps {
		if pp, ok := pushed[p.ID]; !ok || pp.Side != h.side {
			continue
		}
		body := p.Body
		if importedApp(p) != "" {
			now.foldImported(&body, was)
		} else {
			c.fold(&body)
		}
		if reflect.DeepEqual(body, p.Body) {
			continue
		}
		if _, err := library.UpdatePickRules(ctx, h.Store, p.ID, library.PickRulesInput{Name: p.Name, Kinds: p.Kinds, Body: body}, actor(r)); err != nil {
			log.Printf("arrapi: settings left Pick rules %d as they were: %v", p.ID, err)
		}
	}
	return nil
}

// saveAndFold stores one settings object and applies the side's settings.
func (h *handler) saveAndFold(w http.ResponseWriter, r *http.Request, kind string, v any) bool {
	was, err := h.listedConfig(r.Context())
	if err == nil {
		err = saveConfig(r.Context(), h.Store, h.side, kind, v, actor(r))
	}
	if err == nil {
		err = h.refold(r.Context(), r, was)
	}
	if err != nil {
		internalError(w, err)
		return false
	}
	return true
}
