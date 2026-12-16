package downloads

// RedactURLs swaps every address in free text for its scheme and host, so a
// passkey never leaves the client's answer.
func RedactURLs(msg string) string { return redactURLs(msg) }
