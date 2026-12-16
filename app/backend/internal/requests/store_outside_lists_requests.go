package requests

// Statements of outside_lists_requests.go. The text is the exact SQL the server runs.
const (
	listAskedSQL     = "SELECT count(*) FROM outside_list_asks WHERE list_id = ? AND entry_key = ?"
	rememberAskedSQL = "INSERT OR IGNORE INTO outside_list_asks (list_id, entry_key) VALUES (?, ?)"
	anyAskSQL        = "SELECT count(*) FROM asks WHERE kind = ? AND ("
)
