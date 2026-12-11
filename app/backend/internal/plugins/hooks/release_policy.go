package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasepolicy"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// ReleasePolicy is the hook a plugin advises the picker on (sources.release-policy).
const ReleasePolicy = "release-policy"

const (
	policyWithin    = 5 * time.Second // the whole lookup, all chunks together
	policyChunk     = 100             // candidates in one job
	policyMaxCands  = 2000            // candidates in one lookup
	policyMaxSlots  = 2000            // slots in one lookup
	policyMaxName   = 1024            // bytes of a release name
	policyMaxReply  = 1 << 20         // bytes of one answer
	policyMaxReason = 200             // characters
	policyMaxBadge  = 24              // characters
)

// EvaluateReleasePolicy asks plugin about request in one bounded lookup of
// at most five seconds, however many jobs it takes. The request and the
// answer are both checked; any fault (unknown or repeated ID, a slot the
// candidate was not sent with, unknown gate, markup or invalid text, a lost
// grant, a timeout, a cancel) returns an error and no advice at all.
func EvaluateReleasePolicy(ctx context.Context, b *Broker, plugin string, request releasepolicy.Request) (releasepolicy.Answer, error) {
	return EvaluateReleasePolicyActive(ctx, b, plugin, request, nil)
}

// ErrPolicyInactive says the owner no longer has this provider selected, so
// no more release names are sent.
var ErrPolicyInactive = errors.New("the release policy is no longer selected")

// EvaluateReleasePolicyActive is EvaluateReleasePolicy with a guard asked
// right before each job goes out; when it says false nothing more is sent
// and the lookup fails with ErrPolicyInactive. A nil guard is always true.
func EvaluateReleasePolicyActive(ctx context.Context, b *Broker, plugin string, request releasepolicy.Request, active func() bool) (releasepolicy.Answer, error) {
	slots, err := checkPolicyRequest(request)
	if err != nil {
		return releasepolicy.Answer{}, err
	}
	var out releasepolicy.Answer
	if len(request.Candidates) == 0 {
		return out, nil
	}
	dctx, cancel := context.WithTimeout(ctx, policyWithin)
	defer cancel()
	deadline, _ := dctx.Deadline()
	for from := 0; from < len(request.Candidates); from += policyChunk {
		part := request.Candidates[from:min(from+policyChunk, len(request.Candidates))]
		job := releasepolicy.Request{Candidates: part}
		seen := map[int]bool{}
		for _, c := range part {
			for _, s := range c.Slots {
				if !seen[s] {
					seen[s] = true
					job.Slots = append(job.Slots, slots[s])
				}
			}
		}
		if active != nil && !active() {
			return releasepolicy.Answer{}, ErrPolicyInactive
		}
		left := time.Until(deadline)
		if left <= 0 {
			return releasepolicy.Answer{}, ErrTimeout
		}
		raw, err := b.Call(dctx, plugin, ReleasePolicy, "evaluate", job, left)
		if err != nil {
			if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
				err = ErrTimeout
			}
			return releasepolicy.Answer{}, err
		}
		got, err := checkPolicyAnswer(job, raw)
		if err != nil {
			return releasepolicy.Answer{}, err
		}
		out.Candidates = append(out.Candidates, got.Candidates...)
		out.Upgrades = append(out.Upgrades, got.Upgrades...)
	}
	return out, nil
}

var errPolicyAnswer = errors.New("the plugin's answer could not be used")

// policyText says s is bounded plain text: valid, no markup characters and
// no control characters.
func policyText(s string, maxRunes int, need bool) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxRunes {
		return false
	}
	empty := true
	for _, r := range s {
		if unicode.IsControl(r) || r == '<' || r == '>' {
			return false
		}
		empty = empty && unicode.IsSpace(r)
	}
	return !need || !empty
}

// checkPolicyRequest checks what HolyArrs is about to send and returns the
// slots by ID.
func checkPolicyRequest(r releasepolicy.Request) (map[int]releasepolicy.Slot, error) {
	if len(r.Candidates) > policyMaxCands || len(r.Slots) > policyMaxSlots {
		return nil, errors.New("too many releases for one policy lookup")
	}
	slots := make(map[int]releasepolicy.Slot, len(r.Slots))
	for _, s := range r.Slots {
		if _, dup := slots[s.ID]; dup || s.ID < 1 || !policyText(s.CurrentName, policyMaxName, false) {
			return nil, fmt.Errorf("invalid policy slot %d", s.ID)
		}
		slots[s.ID] = s
	}
	ids := make(map[int]bool, len(r.Candidates))
	for _, c := range r.Candidates {
		if ids[c.ID] || c.ID < 1 || len(c.Name) > policyMaxName || !policyText(c.Name, policyMaxName, true) {
			return nil, fmt.Errorf("invalid policy candidate %d", c.ID)
		}
		ids[c.ID] = true
		have := map[int]bool{}
		for _, s := range c.Slots {
			if _, ok := slots[s]; !ok || have[s] {
				return nil, fmt.Errorf("invalid slot %d on policy candidate %d", s, c.ID)
			}
			have[s] = true
		}
	}
	return slots, nil
}

// checkPolicyAnswer decodes a plugin's answer to job strictly and checks it
// only speaks of what job asked.
func checkPolicyAnswer(job releasepolicy.Request, raw json.RawMessage) (releasepolicy.Answer, error) {
	var a releasepolicy.Answer
	if len(raw) > policyMaxReply || !utf8.Valid(raw) {
		return a, errPolicyAnswer
	}
	if err := rejectRepeatedMembers(raw); err != nil {
		return a, errPolicyAnswer
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil || dec.More() {
		return releasepolicy.Answer{}, errPolicyAnswer
	}
	sent := make(map[int]map[int]bool, len(job.Candidates))
	for _, c := range job.Candidates {
		m := make(map[int]bool, len(c.Slots))
		for _, s := range c.Slots {
			m[s] = true
		}
		sent[c.ID] = m
	}
	advised := map[int]bool{}
	for _, v := range a.Candidates {
		_, ok := sent[v.ID]
		if !ok || advised[v.ID] || (v.Gate != "" && v.Gate != releasepolicy.GateReject && v.Gate != releasepolicy.GateHoldAuto) ||
			!policyText(v.Reason, policyMaxReason, false) || !policyText(v.Badge, policyMaxBadge, false) {
			return releasepolicy.Answer{}, errPolicyAnswer
		}
		advised[v.ID] = true
	}
	type pair struct{ c, s int }
	pairs := map[pair]bool{}
	for _, u := range a.Upgrades {
		p := pair{u.Candidate, u.Slot}
		if !sent[u.Candidate][u.Slot] || pairs[p] || !policyText(u.Reason, policyMaxReason, false) {
			return releasepolicy.Answer{}, errPolicyAnswer
		}
		pairs[p] = true
	}
	return a, nil
}

// rejectRepeatedMembers refuses JSON in which one object names a member
// twice. Members are compared the way encoding/json matches them to fields,
// ignoring case, so "id" and "ID" count as the same one; non-ASCII names are refused.
func rejectRepeatedMembers(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var open []map[string]bool // one set per object being read; nil for an array
	var wantKey []bool
	for {
		t, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		isKey := len(open) > 0 && open[len(open)-1] != nil && wantKey[len(wantKey)-1]
		switch v := t.(type) {
		case json.Delim:
			switch v {
			case '{':
				open = append(open, map[string]bool{})
				wantKey = append(wantKey, true)
				continue
			case '[':
				open = append(open, nil)
				wantKey = append(wantKey, false)
				continue
			}
			open, wantKey = open[:len(open)-1], wantKey[:len(wantKey)-1]
			if n := len(open); n > 0 && open[n-1] != nil {
				wantKey[n-1] = true
			}
			continue
		case string:
			if isKey {
				// Every protocol member is ASCII. Refusing the rest also closes
				// the Unicode folds encoding/json applies ("ſ" is "s", "K" is "k").
				for i := 0; i < len(v); i++ {
					if v[i] >= 0x80 {
						return errors.New("non-ASCII member name")
					}
				}
				k := strings.ToLower(v)
				if open[len(open)-1][k] {
					return errors.New("repeated member")
				}
				open[len(open)-1][k] = true
				wantKey[len(wantKey)-1] = false
				continue
			}
		}
		// A scalar value ends a member of the object around it.
		if n := len(open); n > 0 && open[n-1] != nil {
			wantKey[n-1] = true
		}
	}
}

// policyEnvelopeMax bounds a whole POST body: the answer plus its envelope.
const policyEnvelopeMax = policyMaxReply + 4<<10

// answerPolicy takes a release-policy answer. Unlike the generic answer
// route it needs the body to be exactly one complete envelope: no repeated
// member, no unknown member, nothing after it, and not over the bound.
func (h *Handlers) answerPolicy(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pluginWith(w, r, Scopes[ReleasePolicy])
	if !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, policyEnvelopeMax+1))
	if err != nil {
		webserver.Fail(w, http.StatusBadRequest, "could not read the body")
		return
	}
	if len(body) > policyEnvelopeMax {
		webserver.Fail(w, http.StatusRequestEntityTooLarge, "the answer is too large")
		return
	}
	var in struct {
		Job   string          `json:"job"`
		Error string          `json:"error"`
		Data  json.RawMessage `json:"data"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if !utf8.Valid(body) || rejectRepeatedMembers(body) != nil || dec.Decode(&in) != nil || dec.More() || in.Job == "" {
		webserver.Fail(w, http.StatusBadRequest, `send exactly one {"job": "...", "data": ...} or {"job": "...", "error": "..."}`)
		return
	}
	if _, err := dec.Token(); err != io.EOF {
		webserver.Fail(w, http.StatusBadRequest, `send exactly one {"job": "...", "data": ...} or {"job": "...", "error": "..."}`)
		return
	}
	if err := h.Reg.Broker.Answer(id, ReleasePolicy, in.Job, Answer{Error: in.Error, Data: in.Data}); err != nil {
		webserver.Fail(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
