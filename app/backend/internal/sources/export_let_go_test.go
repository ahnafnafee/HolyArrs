package sources

// noDownloadWaited is the Downloads rule. Downloads imports this package, so
// the external test file sets it.
var noDownloadWaited func(col string) string

// SetNoDownloadWaited hands the tests the rule.
func SetNoDownloadWaited(f func(col string) string) { noDownloadWaited = f }
