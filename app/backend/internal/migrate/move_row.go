package migrate

import "time"

// Move is one move's row.
type Move struct {
	ID         int64      `json:"id"`
	CreatedAt  time.Time  `json:"created_at"`
	OwnerID    int64      `json:"owner_id"`
	Snapshots  []int64    `json:"snapshots"`
	Choices    Choices    `json:"choices"`
	State      string     `json:"state"`
	JobID      int64      `json:"job_id,omitempty"`
	Report     *Report    `json:"report,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	UndoneAt   *time.Time `json:"undone_at,omitempty"`
	// UndoState follows an undo Job: queued, running or failed ("" when
	// there is none or it finished, which makes the move undone).
	UndoState string `json:"undo_state,omitempty"`
	UndoJobID int64  `json:"undo_job_id,omitempty"`
}
