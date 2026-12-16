package jobs

import "time"

// laterError is a failure that another try in a few minutes may fix.
type laterError struct {
	error
	at time.Time
}

// Unwrap keeps the cause readable to errors.Is and errors.As.
func (e *laterError) Unwrap() error { return e.error }

// RetryAt is when the queue runs the Job again.
func (e *laterError) RetryAt() time.Time { return e.at }

// Later is err for work that could not reach what it needs, such as a
// schedule that came due while the computer was off and runs before its
// network or VPN is up. The Job waits 1, 2, 4 and then 8 minutes between
// tries, 15 in all, not the few seconds of the usual backoff.
func (r *Run) Later(err error) error {
	return &laterError{err, time.Now().Add(time.Minute << min(max(r.Job.Attempt-1, 0), 3))}
}
