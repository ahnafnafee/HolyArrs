package ai

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/ai/mcpkeys"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

func TestNeedsDecisionTool(t *testing.T) {
	g := newRig(t)
	m, _, isErr := g.tool("needs_decision", nil)
	if isErr || m["count"] != 2.0 {
		t.Fatalf("needs_decision: %v %v", m, isErr)
	}
	items, _ := m["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("items: %v", m["items"])
	}
	// A key without the See box cannot read the list.
	g.who.MCPGroups = without(mcpkeys.See)
	if _, text, isErr := g.tool("needs_decision", nil); !isErr || !strings.Contains(text, "can't See") {
		t.Fatalf("without See: %v %q", isErr, text)
	}
}

// A person who may not manage the Library sees neither tool; the owner sees both.
func TestDecisionToolsHiddenWithoutPerm(t *testing.T) {
	g := newRig(t)
	g.who.Role = webserver.RoleMember
	g.who.Perms = []webserver.Perm{webserver.PermAsk}
	if names := g.toolNames(); has(names, "needs_decision") || has(names, "decide") {
		t.Fatalf("tools shown: %v", names)
	}
	g.who.Role = webserver.RoleOwner
	if names := g.toolNames(); !has(names, "needs_decision") || !has(names, "decide") {
		t.Fatalf("tools hidden: %v", names)
	}
}

func TestDecideSearchRunsStraightAway(t *testing.T) {
	g := newRig(t)
	m, _, isErr := g.tool("decide", map[string]any{"slot_id": 5.0, "action": "search"})
	if isErr || m["done"] != true {
		t.Fatalf("decide: %v %v", m, isErr)
	}
	res, _ := m["result"].(map[string]any)
	if res["job_id"] != 77.0 || res["action"] != "search" {
		t.Fatalf("result: %v", res)
	}
	if len(g.decided) != 1 || g.decided[0]["path"] != "/api/v1/needs-decision/5/decide" || g.decided[0]["action"] != "search" {
		t.Fatalf("route calls: %v", g.decided)
	}
	// The flags go on to the route as they were sent.
	m, _, isErr = g.tool("decide", map[string]any{"slot_id": 6.0, "action": "turn_down", "pack": true})
	if isErr || m["done"] != true {
		t.Fatalf("turn_down: %v %v", m, isErr)
	}
	if len(g.decided) != 2 || g.decided[1]["action"] != "turn_down" || g.decided[1]["pack"] != true {
		t.Fatalf("route calls: %v", g.decided)
	}
	// History names the title, not "a title".
	es, _, err := g.st.Events(context.Background(), database.EventFilter{Kinds: []string{"ai_decide_made"}})
	if err != nil || len(es) != 2 {
		t.Fatalf("events: %v %v", es, err)
	}
	// Newest event first.
	if !strings.Contains(es[0].Summary, "Other Show") || !strings.Contains(es[1].Summary, "Some Movie") {
		t.Fatalf("summaries: %q %q", es[0].Summary, es[1].Summary)
	}
}

func TestDecideStopWaitsForThePerson(t *testing.T) {
	g := newRig(t)
	m, _, isErr := g.tool("decide", map[string]any{"slot_id": 5.0, "action": "stop"})
	if isErr || m["done"] != nil {
		t.Fatalf("first call: %v %v", m, isErr)
	}
	tok, _ := m["confirm_token"].(string)
	if tok == "" || !strings.HasSuffix(m["approve_at"].(string), "/ai/approve") {
		t.Fatalf("first call: %v", m)
	}
	if m["title"] != "Some Movie" || m["why"] != "ran_out" || m["will_do"] != "Stop looking for Some Movie." {
		t.Fatalf("summary: %v", m)
	}
	if len(g.decided) != 0 {
		t.Fatalf("nothing should run yet: %v", g.decided)
	}
	// The person approves in their browser, then the second call goes ahead.
	g.approve(t, tok)
	m, _, isErr = g.tool("decide", map[string]any{"slot_id": 5.0, "action": "stop", "confirm_token": tok})
	if isErr || m["done"] != true {
		t.Fatalf("second call: %v %v", m, isErr)
	}
	res, _ := m["result"].(map[string]any)
	if res["action"] != "stop" {
		t.Fatalf("result: %v", res)
	}
	if len(g.decided) != 1 || g.decided[0]["action"] != "stop" {
		t.Fatalf("route calls: %v", g.decided)
	}
	// The token works once.
	if _, text, isErr := g.tool("decide", map[string]any{"slot_id": 5.0, "action": "stop", "confirm_token": tok}); !isErr || !strings.Contains(text, "unknown") {
		t.Fatalf("replay: %q", text)
	}
}

// A token binds to the exact choice: another action or another slot is
// refused.
func TestDecideTokenBoundToTheChoice(t *testing.T) {
	g := newRig(t)
	m, _, isErr := g.tool("decide", map[string]any{"slot_id": 5.0, "action": "stop"})
	if isErr {
		t.Fatal(isErr)
	}
	tok, _ := m["confirm_token"].(string)
	// A token waiting for stop is not for a straight-away choice.
	if _, text, isErr := g.tool("decide", map[string]any{"slot_id": 5.0, "action": "search", "confirm_token": tok}); !isErr || !strings.Contains(text, "only stopping") {
		t.Fatalf("straight choice with a token: %q", text)
	}
	// Once approved, the stop token is not for another slot.
	g.approve(t, tok)
	if _, text, isErr := g.tool("decide", map[string]any{"slot_id": 6.0, "action": "stop", "confirm_token": tok}); !isErr || !strings.Contains(text, "given for something else") {
		t.Fatalf("other slot: %q", text)
	}
	if len(g.decided) != 0 {
		t.Fatalf("route calls: %v", g.decided)
	}
}

// A key without the Control box stops at it, straight choices and stopping alike.
func TestDecideWithoutControlRefused(t *testing.T) {
	g := newRig(t)
	g.who.MCPGroups = without(mcpkeys.Control)
	if _, text, isErr := g.tool("decide", map[string]any{"slot_id": 5.0, "action": "search"}); !isErr || !strings.Contains(text, "This key can't Control.") {
		t.Fatalf("without Control: %v %q", isErr, text)
	}
	m, _, isErr := g.tool("decide", map[string]any{"slot_id": 5.0, "action": "stop"})
	if isErr {
		t.Fatal(isErr)
	}
	tok, _ := m["confirm_token"].(string)
	g.approve(t, tok)
	if _, text, isErr := g.tool("decide", map[string]any{"slot_id": 5.0, "action": "stop", "confirm_token": tok}); !isErr || !strings.Contains(text, "This key can't Control.") {
		t.Fatalf("stop without Control: %v %q", isErr, text)
	}
	if len(g.decided) != 0 {
		t.Fatalf("route calls: %v", g.decided)
	}
}

func TestDecideBadArguments(t *testing.T) {
	g := newRig(t)
	if _, text, isErr := g.tool("decide", map[string]any{"action": "search"}); !isErr || !strings.Contains(text, "send slot_id") {
		t.Fatalf("no slot_id: %v %q", isErr, text)
	}
	if _, text, isErr := g.tool("decide", map[string]any{"slot_id": 0.0, "action": "search"}); !isErr || !strings.Contains(text, "send slot_id") {
		t.Fatalf("zero slot_id: %v %q", isErr, text)
	}
	if _, text, isErr := g.tool("decide", map[string]any{"slot_id": 5.0, "action": "nope"}); !isErr || !strings.Contains(text, "action is search") {
		t.Fatalf("bad action: %v %q", isErr, text)
	}
	if _, text, isErr := g.tool("decide", map[string]any{"slot_id": 99.0, "action": "search"}); !isErr || !strings.Contains(text, "does not need a decision") {
		t.Fatalf("no such slot: %v %q", isErr, text)
	}
	if len(g.decided) != 0 {
		t.Fatalf("route calls: %v", g.decided)
	}
}

// Review check: a member key (a Kid account is a member without
// ManageLibrary) with every box ticked still cannot decide by calling the
// tool by name, and nothing reaches the route.
func TestDecideRefusedForMemberEvenWithAllBoxes(t *testing.T) {
	g := newRig(t)
	g.who.Role = webserver.RoleMember
	g.who.Perms = []webserver.Perm{webserver.PermAsk}
	for _, action := range []string{"search", "turn_down", "import", "stop"} {
		if _, _, isErr := g.tool("decide", map[string]any{"slot_id": 5.0, "action": action}); !isErr {
			t.Fatalf("%s: member was allowed", action)
		}
	}
	if _, _, isErr := g.tool("needs_decision", nil); !isErr {
		t.Fatal("needs_decision: member was allowed")
	}
	if len(g.decided) != 0 {
		t.Fatalf("route reached: %v", g.decided)
	}
}

// Decisions that run straight away count against the key's actions an
// hour, so an AI app can't loop searches or imports; bad input and the
// first call of a stop (it only asks) cost nothing.
func TestDecideStraightCountsAgainstActsPerHour(t *testing.T) {
	g := newRig(t)
	r := httptest.NewRequest("POST", "/mcp", nil)
	r = r.WithContext(webserver.ContextWith(r.Context(), g.who))
	call := func(args map[string]any) (bool, bool) {
		res, wait := g.h.callTool(r, g.who, "decide", args)
		isErr, _ := res["isError"].(bool)
		return wait > 0, isErr
	}
	if waited, isErr := call(map[string]any{"slot_id": 999.0, "action": "search"}); waited || !isErr {
		t.Fatalf("unknown slot: waited=%v isErr=%v", waited, isErr)
	}
	if waited, _ := call(map[string]any{"slot_id": 5.0, "action": "stop"}); waited {
		t.Fatal("stop's first call waited")
	}
	for i := range ActsPerHour {
		if waited, isErr := call(map[string]any{"slot_id": 5.0, "action": "search"}); waited || isErr {
			t.Fatalf("search %d: waited=%v isErr=%v", i+1, waited, isErr)
		}
	}
	if waited, _ := call(map[string]any{"slot_id": 5.0, "action": "import"}); !waited {
		t.Fatalf("call %d went ahead past the limit", ActsPerHour+1)
	}
	if len(g.decided) != ActsPerHour {
		t.Fatalf("route calls: %d, want %d", len(g.decided), ActsPerHour)
	}
}

// An import that replaces the title's file deletes the old one, so it
// waits for the person like stopping does; a plain import goes straight on.
func TestDecideImportReplaceWaitsForThePerson(t *testing.T) {
	g := newRig(t)
	m, _, isErr := g.tool("decide", map[string]any{"slot_id": 5.0, "action": "import", "replace": true})
	if isErr || m["done"] != nil || m["confirm_token"] == nil {
		t.Fatalf("replace went ahead without the person: %v %v", m, isErr)
	}
	if len(g.decided) != 0 {
		t.Fatalf("route reached before approval: %v", g.decided)
	}
	// replace on a choice that is not import is not sent to the route.
	if m, _, isErr = g.tool("decide", map[string]any{"slot_id": 5.0, "action": "search", "replace": true}); isErr || m["done"] != true {
		t.Fatalf("search with replace: %v %v", m, isErr)
	}
	if len(g.decided) != 1 || g.decided[0]["replace"] == true {
		t.Fatalf("route calls: %v", g.decided)
	}
	if m, _, isErr = g.tool("decide", map[string]any{"slot_id": 5.0, "action": "import"}); isErr || m["done"] != true {
		t.Fatalf("plain import: %v %v", m, isErr)
	}
}
