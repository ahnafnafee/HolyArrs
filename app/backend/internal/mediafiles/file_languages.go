package mediafiles

// FileLanguages is what language trait tests read for a File in the
// Library: its audio track languages, else the Version's audio languages;
// nil when neither is known (the tests then read the name).
func FileLanguages(mediaInfo map[string]any, version []string) []string {
	var out []string
	switch list := mediaInfo["audio_languages"].(type) {
	case []string: // just inspected, not read back from the database
		out = append(out, list...)
	case []any:
		for _, v := range list {
			if s, ok := v.(string); ok && s != "" {
				out = append(out, s)
			}
		}
	}
	if len(out) == 0 && len(version) > 0 {
		out = version
	}
	return out
}
