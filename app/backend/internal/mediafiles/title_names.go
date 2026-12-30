package mediafiles

import "strings"

// SearchName is the name releases, indexers and other apps know a Title by:
// the metadata source's name, even when the user gave their own title.
func (t Title) SearchName() string {
	if t.CustomName != nil && t.ProviderName != "" {
		return t.ProviderName
	}
	return t.Name
}

// SearchAliases are the Title's other names besides SearchName: its aliases
// and, when it has one, the user's own title.
func (t Title) SearchAliases() []string {
	main := strings.ToLower(t.SearchName())
	out := make([]string, 0, len(t.Aliases)+1)
	for _, a := range t.Aliases {
		if strings.ToLower(a) != main {
			out = append(out, a)
		}
	}
	if t.Name != "" && strings.ToLower(t.Name) != main {
		out = append(out, t.Name)
	}
	return out
}

// Original is the title's original language, such as en; "" when not known.
func (t Title) Original() string {
	if t.OriginalLanguage == nil {
		return ""
	}
	return *t.OriginalLanguage
}

// Names are the title's own name and its other names.
func (t TitleRef) Names() []string { return append([]string{t.Name}, t.Aliases...) }
