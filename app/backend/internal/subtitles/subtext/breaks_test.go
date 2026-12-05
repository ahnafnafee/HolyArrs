package subtext

import (
	"errors"
	"strings"
	"testing"
)

// cueSRT builds an SRT file from start/end pairs in seconds.
func cueSRT(times ...[2]float64) string {
	var sb strings.Builder
	for i, t := range times {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(itoaTest(i+1) + "\n" + fmtCue(int64(t[0]*1000), false) + " --> " + fmtCue(int64(t[1]*1000), false) + "\nline " + itoaTest(i+1) + "\n")
	}
	return sb.String()
}

func itoaTest(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoaTest(n/10) + string(rune('0'+n%10))
}

func TestBreaksSingleOffsetIsUnchanged(t *testing.T) {
	// A fix with no breaks, or with one break at 0, gives the same text as
	// the single offset always did.
	for _, f := range []Fix{{OffsetMS: 1500}, {Breaks: []Break{{0, 1500}}}, {OffsetMS: 1500, Breaks: []Break{{60000, 1500}}}} {
		got, err := Retime(srt, SRT, f)
		if err != nil {
			t.Fatal(err)
		}
		want := "1\r\n00:00:02,500 --> 00:00:04,000\r\nHello\r\n\r\n2\r\n00:01:01,750 --> 00:01:03,500 X1:10\r\nAgain, 00:00:09,000 --> no\r\n"
		if got != want {
			t.Fatalf("%+v: got %q", f, got)
		}
	}
}

func TestBreaksGrowingShift(t *testing.T) {
	// An ad gap of 30 s in the video from 0:10 on: cues after it move later,
	// cues before it stay.
	in := cueSRT([2]float64{2, 4}, [2]float64{9, 11}, [2]float64{12, 14})
	got, rep, err := RetimeWith(in, SRT, Fix{Breaks: []Break{{10000, 30000}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"00:00:02,000 --> 00:00:04,000", "00:00:09,000 --> 00:00:11,000", "00:00:42,000 --> 00:00:44,000"} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %s in %q", w, got)
		}
	}
	// The cue that straddles the break moves with its start, and keeps its length.
	if rep.Dropped() != 0 || len(rep.Breaks) != 2 || rep.Breaks[1].Trimmed != 0 {
		t.Errorf("report %+v", rep)
	}
}

func TestBreaksShrinkingShiftDropsAndTrims(t *testing.T) {
	// The subtitle has a 5 s recap at 0:20 to 0:25 that the video cut, so the
	// shift drops by 5 s from 0:25 on.
	in := cueSRT([2]float64{10, 12}, [2]float64{18, 21}, [2]float64{21.5, 23}, [2]float64{23.5, 24.9}, [2]float64{25, 27}, [2]float64{30, 31})
	got, rep, err := RetimeWith(in, SRT, Fix{OffsetMS: 1000, Breaks: []Break{{25000, -4000}}})
	if err != nil {
		t.Fatal(err)
	}
	// After the break: 0:25 becomes 0:21, 0:30 becomes 0:26.
	// Before it, shifted by +1 s: 0:21.5 and 0:23.5 would start at or after
	// 0:21 - 84 ms, so they go; 0:18 to 0:21 becomes 0:19 to 0:22, cut to end
	// at 0:20.916.
	want := "1\n00:00:11,000 --> 00:00:13,000\nline 1\n\n" +
		"2\n00:00:19,000 --> 00:00:20,916\nline 2\n\n" +
		"3\n00:00:21,000 --> 00:00:23,000\nline 5\n\n" +
		"4\n00:00:26,000 --> 00:00:27,000\nline 6\n"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if b := rep.Breaks[1]; b.Dropped != 2 || b.Trimmed != 1 || b.FromMS != 25000 || b.OffsetMS != -4000 {
		t.Errorf("report %+v", rep.Breaks)
	}
	if b := rep.Breaks[0]; b.Dropped != 0 || b.Trimmed != 0 || b.OffsetMS != 1000 {
		t.Errorf("first break %+v", b)
	}
}

func TestBreaksCountEachCueOnce(t *testing.T) {
	// A long cue is cut at the first shrinking break after it; a later one
	// that shrinks further does not cut or count it again.
	in := cueSRT([2]float64{1, 30}, [2]float64{10, 11}, [2]float64{20, 21})
	got, rep, err := RetimeWith(in, SRT, Fix{Breaks: []Break{{10000, -1000}, {20000, -15000}}})
	if err != nil {
		t.Fatal(err)
	}
	b := rep.Breaks
	if b[1].Trimmed != 1 || b[2].Trimmed != 0 || b[1].Dropped != 0 || b[2].Dropped != 1 {
		t.Fatalf("%+v", b)
	}
	if !strings.Contains(got, "00:00:01,000 --> 00:00:04,916") {
		t.Fatalf("%q", got)
	}
}

func TestBreaksKeepOverlapsElsewhere(t *testing.T) {
	// Two cues that overlap on purpose, far from any shrinking break, stay.
	in := cueSRT([2]float64{1, 5}, [2]float64{2, 4}, [2]float64{60, 61})
	got, err := Retime(in, SRT, Fix{Breaks: []Break{{50000, -1000}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "00:00:01,000 --> 00:00:05,000") || !strings.Contains(got, "00:00:02,000 --> 00:00:04,000") || !strings.Contains(got, "00:00:59,000 --> 00:01:00,000") {
		t.Fatalf("%q", got)
	}
}

func TestBreaksWithFrameRate(t *testing.T) {
	// from_ms is read before the frame-rate change. 0:50 on the subtitle's
	// clock is past the break at 0:48 even though 0:48 scaled is later.
	in := cueSRT([2]float64{47, 47.5}, [2]float64{50, 51})
	got, err := Retime(in, SRT, Fix{FromFPS: 25, ToFPS: 23.976, Breaks: []Break{{48000, 2000}}})
	if err != nil {
		t.Fatal(err)
	}
	// 47 s * 25/23.976 = 49.007 s; 50 s scaled = 52.135 s, + 2 s.
	if !strings.Contains(got, "00:00:49,007 --> 00:00:49,529") || !strings.Contains(got, "00:00:54,135 --> 00:00:55,178") {
		t.Fatalf("%q", got)
	}
}

func TestBreaksVTTAndASS(t *testing.T) {
	vtt := "WEBVTT\n\nintro\n00:01.000 --> 00:02.000 align:start\nhi\n\nrecap\n00:05.000 --> 00:06.000\ngone\n\n00:10.000 --> 00:11.000\nstays\n"
	got, rep, err := RetimeWith(vtt, VTT, Fix{Breaks: []Break{{10000, -5000}}})
	if err != nil {
		t.Fatal(err)
	}
	want := "WEBVTT\n\nintro\n00:00:01.000 --> 00:00:02.000 align:start\nhi\n\n00:00:05.000 --> 00:00:06.000\nstays\n"
	if got != want || rep.Dropped() != 1 {
		t.Fatalf("vtt %q %+v", got, rep)
	}
	ass := "[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		"Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,one, two\n" +
		"Comment: 0,0:00:05.00,0:00:06.00,Default,,0,0,0,,note\n" +
		"Dialogue: 0,0:00:05.00,0:00:06.00,Default,,0,0,0,,cut\n" +
		"Dialogue: 0,0:00:10.00,0:00:11.00,Default,,0,0,0,,three\n"
	got, rep, err = RetimeWith(ass, ASS, Fix{OffsetMS: 500, Breaks: []Break{{10000, -4500}}})
	if err != nil {
		t.Fatal(err)
	}
	wantASS := "[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		"Dialogue: 0,0:00:01.50,0:00:02.50,Default,,0,0,0,,one, two\n" +
		"Comment: 0,0:00:05.00,0:00:06.00,Default,,0,0,0,,note\n" +
		"Dialogue: 0,0:00:05.50,0:00:06.50,Default,,0,0,0,,three\n"
	if got != wantASS || rep.Dropped() != 1 {
		t.Fatalf("ass %q %+v", got, rep)
	}
}

func TestBreaksPlan(t *testing.T) {
	// A repeated shift is merged; a break at 0 sets the first shift.
	plan, err := Fix{Breaks: []Break{{0, 1000}, {5000, 1000}, {9000, 3000}, {12000, 3000}}}.Plan()
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 2 || plan[0] != (Break{0, 1000}) || plan[1] != (Break{9000, 3000}) {
		t.Fatalf("%+v", plan)
	}
	// Small jumps add up past ten minutes, up to an hour.
	var long []Break
	for i := 1; i <= 6; i++ {
		long = append(long, Break{int64(i) * 600000, int64(i) * 600000})
	}
	if _, err := (Fix{Breaks: long}).Plan(); err != nil {
		t.Fatalf("an hour in six steps: %v", err)
	}
}

func TestBreaksRefusals(t *testing.T) {
	many := make([]Break, MaxBreaks+1)
	for i := range many {
		many[i] = Break{int64(i+1) * 1000, int64(i+1) * 10}
	}
	for name, f := range map[string]Fix{
		"too many":        {Breaks: many},
		"negative from":   {Breaks: []Break{{-1, 100}}},
		"from too late":   {Breaks: []Break{{maxTimeMS + 1, 100}}},
		"not rising":      {Breaks: []Break{{5000, 100}, {5000, 200}}},
		"falling":         {Breaks: []Break{{5000, 100}, {4000, 200}}},
		"zero and offset": {OffsetMS: 100, Breaks: []Break{{0, 200}}},
		"zero too far":    {Breaks: []Break{{0, MaxOffsetMS + 1}}},
		"jump too far":    {Breaks: []Break{{5000, MaxOffsetMS + 1}}},
		"total too far":   {OffsetMS: MaxOffsetMS, Breaks: []Break{{1000, 2 * MaxOffsetMS}, {2000, 3 * MaxOffsetMS}, {3000, 4 * MaxOffsetMS}, {4000, 5 * MaxOffsetMS}, {5000, 6 * MaxOffsetMS}, {6000, 6*MaxOffsetMS + 1}}},
		"all zero":        {Breaks: []Break{{0, 0}, {5000, 0}}},
	} {
		if _, err := Retime(srt, SRT, f); !errors.Is(err, ErrBadFix) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A shrinking break drops only cues before it, so the cues after it
	// always stay and a file never loses every line.
	in := cueSRT([2]float64{1, 2}, [2]float64{3, 4})
	got, rep, err := RetimeWith(in, SRT, Fix{OffsetMS: 5000, Breaks: []Break{{3000, -1000}}})
	if err != nil || rep.Dropped() != 1 || !strings.Contains(got, "1\n00:00:02,000 --> 00:00:03,000\nline 2\n") {
		t.Fatalf("%q %+v %v", got, rep, err)
	}
}
