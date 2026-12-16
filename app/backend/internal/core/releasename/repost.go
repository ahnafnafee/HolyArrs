package releasename

import "strings"

// repostMarks follow the group at the end of a reposted name.
// Indexers and posting tools add their own tag the same way ("-NTb-4P").
var repostMarks = setOf("xpost", "obfuscated", "scrambled", "postbot", "4p", "4planet", "rp", "rakuten", "asrequested",
	"alternativetorequested", "buymore", "chamele0n", "gerov", "inc0gnito", "nzbgeek", "whiterev", "captcha", "z0ids3n", "wrteam")

// IsRepostMark says g is a posting tool's or indexer's tag, not a group.
func IsRepostMark(g string) bool { return repostMarks[strings.ToLower(strings.TrimSpace(g))] }
