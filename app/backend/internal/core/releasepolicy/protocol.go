// Package releasepolicy is the neutral wire protocol between HolyArrs and a
// release-policy provider plugin (hook "release-policy", op "evaluate"). It
// only holds the JSON shapes; HolyArrs checks them where it receives them.
package releasepolicy

// Gates a provider can put on a candidate.
const (
	// GateReject refuses the candidate and records the reason.
	GateReject = "reject"
	// GateHoldAuto keeps the candidate out of automatic grabs.
	GateHoldAuto = "hold_auto"
)

// Request is one batch of candidates HolyArrs asks a provider about. IDs are
// local to the request.
type Request struct {
	Candidates []Candidate `json:"candidates"`
	Slots      []Slot      `json:"slots,omitempty"`
}

// Candidate is a release the picker could take, with the slots it matches.
type Candidate struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Slots []int  `json:"slots,omitempty"`
}

// Slot is something a candidate could fill, with the release name of the
// copy there now, where one is known.
type Slot struct {
	ID          int    `json:"id"`
	CurrentName string `json:"current_name,omitempty"`
}

// Answer is a provider's advice on a Request.
type Answer struct {
	Candidates []Advice  `json:"candidates,omitempty"`
	Upgrades   []Upgrade `json:"upgrades,omitempty"`
}

// Advice is what a provider says about one candidate.
type Advice struct {
	ID     int    `json:"id"`
	Prefer bool   `json:"prefer,omitempty"`
	Gate   string `json:"gate,omitempty"`
	Reason string `json:"reason,omitempty"`
	Badge  string `json:"badge,omitempty"`
}

// Upgrade says a candidate improves on the current copy in a slot.
type Upgrade struct {
	Candidate int    `json:"candidate"`
	Slot      int    `json:"slot"`
	Reason    string `json:"reason,omitempty"`
}
