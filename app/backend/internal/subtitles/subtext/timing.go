package subtext

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Limits on a timing fix.
const (
	MaxOffsetMS = 600000  // ten minutes either way, at 0 and for each jump at a break
	MaxShiftMS  = 3600000 // an hour either way in total, after any number of breaks
	MaxBreaks   = 50
	MinFPS      = 1.0
	MaxFPS      = 120.0
	maxTimeMS   = 100*3600*1000 - 1
)

// Break moves every cue that starts at or after FromMS by OffsetMS, until the
// next break. FromMS is read on the subtitle's own clock, before any change,
// and OffsetMS is the whole shift from there on, not added to the one before.
type Break struct {
	FromMS   int64 `json:"from_ms"`
	OffsetMS int64 `json:"offset_ms"`
}

// Fix is a timing change. Times are first scaled by FromFPS/ToFPS when both
// are set, then shifted by OffsetMS, or by the break each cue starts in.
// OffsetMS is the break at 0, so a Fix with no Breaks is one shift for all.
type Fix struct {
	OffsetMS int64   `json:"offset_ms"`
	Breaks   []Break `json:"breaks,omitempty"`
	FromFPS  float64 `json:"from_fps,omitempty"`
	ToFPS    float64 `json:"to_fps,omitempty"`
}

// ErrBadFix is a timing change outside its limits.
var ErrBadFix = errors.New("timing change out of range")

// Check refuses offsets beyond their limits, breaks out of order and frame
// rates outside 1 to 120.
func (f Fix) Check() error {
	_, err := f.Plan()
	return err
}

// Plan is the fix as a list of breaks: the first is always at 0, they rise in
// FromMS, and a break with the same shift as the one before is left out.
func (f Fix) Plan() ([]Break, error) {
	if f.OffsetMS < -MaxOffsetMS || f.OffsetMS > MaxOffsetMS {
		return nil, fmt.Errorf("%w: offset_ms must be within ±%d", ErrBadFix, MaxOffsetMS)
	}
	if len(f.Breaks) > MaxBreaks {
		return nil, fmt.Errorf("%w: give at most %d breaks, not %d", ErrBadFix, MaxBreaks, len(f.Breaks))
	}
	if (f.FromFPS == 0) != (f.ToFPS == 0) {
		return nil, fmt.Errorf("%w: give both from_fps and to_fps, or neither", ErrBadFix)
	}
	if f.FromFPS != 0 && (f.FromFPS < MinFPS || f.FromFPS > MaxFPS || f.ToFPS < MinFPS || f.ToFPS > MaxFPS) {
		return nil, fmt.Errorf("%w: frame rates must be %v to %v", ErrBadFix, MinFPS, MaxFPS)
	}
	plan := []Break{{0, f.OffsetMS}}
	for i, b := range f.Breaks {
		switch {
		case b.FromMS < 0 || b.FromMS > maxTimeMS:
			return nil, fmt.Errorf("%w: break %d: from_ms must be 0 to %d", ErrBadFix, i+1, maxTimeMS)
		case i > 0 && b.FromMS <= f.Breaks[i-1].FromMS:
			return nil, fmt.Errorf("%w: break %d: from_ms must be later than break %d", ErrBadFix, i+1, i)
		case b.FromMS == 0 && f.OffsetMS != 0:
			return nil, fmt.Errorf("%w: break 1 is at 0, so leave out offset_ms or move the break", ErrBadFix)
		case b.OffsetMS < -MaxShiftMS || b.OffsetMS > MaxShiftMS:
			return nil, fmt.Errorf("%w: break %d: offset_ms must be within ±%d", ErrBadFix, i+1, MaxShiftMS)
		}
		last := plan[len(plan)-1]
		if b.FromMS == 0 {
			if b.OffsetMS < -MaxOffsetMS || b.OffsetMS > MaxOffsetMS {
				return nil, fmt.Errorf("%w: break 1: offset_ms at 0 must be within ±%d", ErrBadFix, MaxOffsetMS)
			}
			plan[0].OffsetMS = b.OffsetMS
			continue
		}
		if d := b.OffsetMS - last.OffsetMS; d < -MaxOffsetMS || d > MaxOffsetMS {
			return nil, fmt.Errorf("%w: break %d: the jump from %d to %d is more than ±%d", ErrBadFix, i+1, last.OffsetMS, b.OffsetMS, MaxOffsetMS)
		}
		if b.OffsetMS != last.OffsetMS {
			plan = append(plan, b)
		}
	}
	if len(plan) == 1 && plan[0].OffsetMS == 0 && f.FromFPS == 0 {
		return nil, fmt.Errorf("%w: nothing to change", ErrBadFix)
	}
	return plan, nil
}

func (f Fix) scale(ms int64) int64 {
	if f.FromFPS != 0 && f.ToFPS != 0 {
		ms = int64(float64(ms)*f.FromFPS/f.ToFPS + 0.5)
	}
	return ms
}

func clampTime(ms int64) int64 { return min(max(ms, 0), maxTimeMS) }

// BreakResult is one break of a timing change as it was done: the cues it
// dropped and the cues whose end it cut, both at a break where the shift
// shrinks.
type BreakResult struct {
	FromMS   int64 `json:"from_ms"`
	OffsetMS int64 `json:"offset_ms"`
	Dropped  int   `json:"dropped"`
	Trimmed  int   `json:"trimmed"`
}

// RetimeReport says what a timing change did at each break.
type RetimeReport struct {
	Breaks []BreakResult
}

// Dropped is the number of cues left out at all breaks.
func (r RetimeReport) Dropped() int {
	n := 0
	for _, b := range r.Breaks {
		n += b.Dropped
	}
	return n
}

// timed is one cue found in the text: its line, its times as read, and how to
// write the line back with new times.
type timed struct {
	line       int
	start, end int64
	seg        int
	ns, ne     int64
	drop       bool
	render     func(a, b int64) string
}

// Retime applies fix to every cue of text in SRT, VTT, ASS or SSA and returns
// the new text. Everything except the times stays as it was, apart from cues
// dropped where the shift shrinks.
func Retime(text, format string, fix Fix) (string, error) {
	out, _, err := RetimeWith(text, format, fix)
	return out, err
}

// RetimeWith is Retime that also reports what happened at each break.
func RetimeWith(text, format string, fix Fix) (string, RetimeReport, error) {
	plan, err := fix.Plan()
	if err != nil {
		return "", RetimeReport{}, err
	}
	if len(text) > MaxText {
		return "", RetimeReport{}, ErrTooBig
	}
	var lines []string
	for line := range strings.Lines(text) {
		lines = append(lines, line)
	}
	var cues []timed
	switch format {
	case SRT, VTT:
		cues = findCues(lines, format == VTT)
	case ASS, SSA:
		cues = findASS(lines)
	default:
		return "", RetimeReport{}, fmt.Errorf("timing fixes work on srt, vtt, ass and ssa, not %s", format)
	}
	if len(cues) == 0 {
		return "", RetimeReport{}, ErrNotSubtitle
	}
	rep := place(cues, plan, fix)
	return write(lines, cues, format, rep.Dropped() > 0), rep, nil
}

// place works out the new times. A cue moves with the break its start falls
// in, read before any change, and is never split. Where the shift shrinks, a
// cue before the break that would start at or after the first cue after it,
// less MinGapMS, is dropped, as it belongs to a part the video does not have;
// one that would only run into it has its end cut to keep MinGapMS between
// them. Overlaps the text already had elsewhere are left alone.
func place(cues []timed, plan []Break, fix Fix) RetimeReport {
	rep := RetimeReport{Breaks: make([]BreakResult, len(plan))}
	for i, b := range plan {
		rep.Breaks[i] = BreakResult{FromMS: b.FromMS, OffsetMS: b.OffsetMS}
	}
	for i := range cues {
		c := &cues[i]
		c.seg = sort.Search(len(plan), func(k int) bool { return plan[k].FromMS > c.start }) - 1
		off := plan[c.seg].OffsetMS
		c.ns, c.ne = clampTime(fix.scale(c.start)+off), clampTime(fix.scale(c.end)+off)
	}
	if len(plan) == 1 {
		return rep
	}
	// first[k] is the earliest new start of a cue in break k or later.
	first := make([]int64, len(plan)+1)
	first[len(plan)] = math.MaxInt64
	for k := range plan {
		first[k] = math.MaxInt64
	}
	for _, c := range cues {
		first[c.seg] = min(first[c.seg], c.ns)
	}
	for k := len(plan) - 1; k >= 0; k-- {
		first[k] = min(first[k], first[k+1])
	}
	for k := 1; k < len(plan); k++ {
		if plan[k].OffsetMS >= plan[k-1].OffsetMS || first[k] == math.MaxInt64 {
			continue
		}
		lim := first[k] - MinGapMS
		for i := range cues {
			c := &cues[i]
			if c.drop || c.seg >= k {
				continue
			}
			// lim never falls as k grows, so a cue is changed, and counted,
			// at most once: at the first shrinking break after it.
			switch {
			case c.ns >= lim:
				c.drop = true
				rep.Breaks[k].Dropped++
			case c.ne > lim:
				c.ne = lim
				rep.Breaks[k].Trimmed++
			}
		}
	}
	return rep
}

// write puts the text back together. A dropped SRT or VTT cue goes with its
// number or name and its text; SRT numbers are then counted again.
func write(lines []string, cues []timed, format string, dropped bool) string {
	gone := make([]bool, len(lines))
	numLine := make(map[int]bool)
	isTime := make(map[int]bool, len(cues))
	for _, c := range cues {
		isTime[c.line] = true
	}
	block := format == SRT || format == VTT
	for _, c := range cues {
		lines[c.line] = c.render(c.ns, c.ne)
		if !block {
			gone[c.line] = c.drop
			continue
		}
		from, to := c.line, c.line
		if p := c.line - 1; p >= 0 && !isTime[p] && cueLabel(lines[p], format == VTT) {
			from = p
			numLine[p] = !c.drop
		}
		if !c.drop {
			continue
		}
		for to+1 < len(lines) && strings.TrimSpace(lines[to+1]) != "" && !isTime[to+1] && !(to+2 < len(lines) && isTime[to+2] && cueLabel(lines[to+1], format == VTT)) {
			to++
		}
		if to+1 < len(lines) && strings.TrimSpace(lines[to+1]) == "" {
			to++
		}
		for i := from; i <= to; i++ {
			gone[i] = true
		}
	}
	var sb strings.Builder
	n := 0
	for i, line := range lines {
		if gone[i] {
			continue
		}
		if dropped && format == SRT && numLine[i] {
			n++
			body := strings.TrimRight(line, "\r\n")
			line = strconv.Itoa(n) + line[len(body):]
		}
		sb.WriteString(line)
	}
	return sb.String()
}

// cueLabel is the line above a cue's times that belongs to it: a number in
// SRT, any name in VTT.
func cueLabel(line string, vtt bool) bool {
	t := strings.TrimSpace(line)
	if t == "" || strings.Contains(t, "-->") {
		return false
	}
	if vtt {
		return true
	}
	_, ok := digits(t)
	return ok
}

func findCues(lines []string, vtt bool) []timed {
	var cues []timed
	for i, line := range lines {
		a, b, ok := cueTimes(line)
		if !ok {
			continue
		}
		body := strings.TrimRight(line, "\r\n")
		end := line[len(body):]
		_, rest, _ := strings.Cut(body, "-->")
		rest = strings.TrimLeft(rest, " \t")
		// rest starts with the end time; cue settings after it are kept.
		tail := ""
		if j := strings.IndexAny(rest, " \t"); j >= 0 {
			tail = rest[j:]
		}
		cues = append(cues, timed{line: i, start: a, end: b, render: func(x, y int64) string {
			return fmtCue(x, vtt) + " --> " + fmtCue(y, vtt) + tail + end
		}})
	}
	return cues
}

// cueTimes reads "HH:MM:SS,mmm --> HH:MM:SS,mmm". It also accepts a dot for the
// comma and MM:SS.mmm without hours, as WebVTT allows.
func cueTimes(line string) (int64, int64, bool) {
	l, r, ok := strings.Cut(strings.TrimSpace(line), "-->")
	if !ok || len(l) > 20 {
		return 0, 0, false
	}
	r = strings.TrimSpace(r)
	if i := strings.IndexAny(r, " \t"); i >= 0 {
		r = r[:i]
	}
	a, ok1 := parseClock(strings.TrimSpace(l))
	b, ok2 := parseClock(r)
	return a, b, ok1 && ok2
}

// parseClock reads [H]H:MM:SS[,.]mmm or MM:SS.mmm into milliseconds.
func parseClock(s string) (int64, bool) {
	if len(s) < 8 || len(s) > 16 {
		return 0, false
	}
	sep := strings.LastIndexAny(s, ",.")
	if sep < 0 || len(s)-sep-1 < 1 || len(s)-sep-1 > 3 {
		return 0, false
	}
	frac, ok := digits(s[sep+1:])
	if !ok {
		return 0, false
	}
	for i := len(s) - sep - 1; i < 3; i++ {
		frac *= 10
	}
	parts := strings.Split(s[:sep], ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	var v int64
	for i, p := range parts {
		n, ok := digits(p)
		if !ok || len(p) == 0 || len(p) > 3 || (i > 0 && (len(p) != 2 || n > 59)) {
			return 0, false
		}
		v = v*60 + n
	}
	return v*1000 + frac, true
}

func digits(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	var v int64
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		v = v*10 + int64(s[i]-'0')
	}
	return v, true
}

func fmtCue(ms int64, vtt bool) string {
	sep := ","
	if vtt {
		sep = "."
	}
	return fmt.Sprintf("%02d:%02d:%02d%s%03d", ms/3600000, ms/60000%60, ms/1000%60, sep, ms%1000)
}

// findASS finds the Start and End fields of Dialogue lines, located by the
// [Events] Format line, or fields 2 and 3 when there is none.
func findASS(lines []string) []timed {
	start, end := 1, 2
	var cues []timed
	for li, line := range lines {
		trim := strings.TrimSpace(line)
		if f, ok := strings.CutPrefix(trim, "Format:"); ok {
			for i, name := range strings.Split(f, ",") {
				switch strings.ToLower(strings.TrimSpace(name)) {
				case "start":
					start = i
				case "end":
					end = i
				}
			}
		}
		rest, ok := strings.CutPrefix(strings.TrimLeft(line, " \t"), "Dialogue:")
		if !ok {
			continue
		}
		// The last field is the text and may contain commas, so split only as far as needed.
		fields := strings.SplitN(rest, ",", max(start, end)+2)
		if len(fields) <= max(start, end) {
			continue
		}
		a, ok1 := parseASSClock(strings.TrimSpace(fields[start]))
		b, ok2 := parseASSClock(strings.TrimSpace(fields[end]))
		if !ok1 || !ok2 {
			continue
		}
		lead := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		si, ei := start, end
		cues = append(cues, timed{line: li, start: a, end: b, render: func(x, y int64) string {
			out := append([]string(nil), fields...)
			for _, p := range [][2]int64{{int64(si), x}, {int64(ei), y}} {
				f := out[p[0]]
				out[p[0]] = f[:len(f)-len(strings.TrimLeft(f, " "))] + fmtASS(p[1])
			}
			return lead + "Dialogue:" + strings.Join(out, ",")
		}})
	}
	return cues
}

// parseASSClock reads H:MM:SS.cc.
func parseASSClock(s string) (int64, bool) {
	if len(s) < 7 || len(s) > 12 {
		return 0, false
	}
	return parseClock(s)
}

func fmtASS(ms int64) string {
	cs := (ms + 5) / 10
	return fmt.Sprintf("%d:%02d:%02d.%02d", cs/360000, cs/6000%60, cs/100%60, cs%100)
}
