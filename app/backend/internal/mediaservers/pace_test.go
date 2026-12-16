package mediaservers

import "time"

// Tests run unpaced and never wait to retry; pace tests set their own.
func init() { paceEvery, retryWaits = 0, []time.Duration(nil) }
