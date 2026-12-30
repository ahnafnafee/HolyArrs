package mediafiles

import domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

// SourceIDRule marks a Release matched by the id its Source gave.
const SourceIDRule = "source_id"

// MatchedByID says a stored Release was matched by the id its Source gave.
func MatchedByID(rel domain.Release) bool {
	reasons, _ := rel.Verdict["reasons"].([]any)
	for _, r := range reasons {
		if m, _ := r.(map[string]any); m["rule"] == SourceIDRule && m["effect"] == "pass" {
			return true
		}
	}
	return false
}
