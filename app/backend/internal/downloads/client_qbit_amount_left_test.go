package downloads

import "testing"

func TestQbitMissingBytesOverrideRoundedCompletion(t *testing.T) {
	left := int64(80310)
	for _, state := range []string{"stalledDL", "stalledUP", "forcedUP"} {
		row := qbitTorrent{Progress: 1, Size: 1 << 30, AmountLeft: &left, State: state, DoneOn: 100}
		job := row.job()
		if job.DoneAt != 0 || !lastPiecesStalled(job) {
			t.Errorf("%s: got %+v", state, job)
		}
	}
	left = 0
	if job := (qbitTorrent{Progress: 1, AmountLeft: &left, State: "stoppedUP", DoneOn: 100}).job(); job.State != StateFinished || job.DoneAt != 100 {
		t.Errorf("completed job: %+v", job)
	}
}
