package logs

import (
	"fmt"
	"log"
	"strings"
	"sync/atomic"
)

// Write levels of the "Log level" setting, from least to most written.
// Error writes only error lines, Warn adds warnings, Info (the default)
// writes every ordinary line, and Verbose adds the extra lines from
// Verbosef (each file a job handles, each job pass).
const (
	LevelError   = "error"
	LevelWarn    = "warn"
	LevelInfo    = "info"
	LevelVerbose = "verbose"
)

// verbosePrefix starts every line written by Verbosef.
const verbosePrefix = "verbose: "

// writeLevel is the level in force: 0 error, 1 warn, 2 info, 3 verbose.
var writeLevel atomic.Int32

func init() { writeLevel.Store(2) }

// ParseLevel gives the canonical level name for a setting value, and whether
// it is one of the four.
func ParseLevel(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case LevelError:
		return LevelError, true
	case LevelWarn, "warning":
		return LevelWarn, true
	case LevelInfo, "":
		return LevelInfo, true
	case LevelVerbose:
		return LevelVerbose, true
	}
	return LevelInfo, false
}

// SetLevel puts a level in force; a value that is not one of the four means
// Info.
func SetLevel(s string) {
	n := map[string]int32{LevelError: 0, LevelWarn: 1, LevelInfo: 2, LevelVerbose: 3}
	l, _ := ParseLevel(s)
	writeLevel.Store(n[l])
}

// CurrentLevel is the level in force.
func CurrentLevel() string {
	return [...]string{LevelError, LevelWarn, LevelInfo, LevelVerbose}[writeLevel.Load()]
}

// always counts Alwaysf calls in progress; while one runs, every line is
// written (another goroutine's line may slip through too, never one fewer).
var always atomic.Int32

// Alwaysf logs a line that is written at every level, for the few lines an
// owner needs even at Error: the startup line with the address, and a change
// of the level itself.
func Alwaysf(format string, args ...any) {
	always.Add(1)
	defer always.Add(-1)
	_ = log.Output(2, fmt.Sprintf(format, args...))
}

// Verbosef logs a detail line (such as a file a job handles) when the level
// is Verbose, and does nothing otherwise.
func Verbosef(format string, args ...any) {
	if writeLevel.Load() >= 3 {
		log.Printf(verbosePrefix+format, args...)
	}
}

// allowed says whether a line (with or without the standard logger's time
// prefix) is written at the level in force. Levels are guessed from the
// words, as the viewer does.
func allowed(raw string) bool {
	// An owner reset code is how a locked-out owner gets back in: it is
	// always written, whatever the level.
	if always.Load() > 0 || strings.Contains(raw, "OWNER RESET CODE") {
		return true
	}
	switch writeLevel.Load() {
	case 0:
		return rank(parse(raw).Level) >= 2
	case 1:
		return rank(parse(raw).Level) >= 1
	}
	return true
}
