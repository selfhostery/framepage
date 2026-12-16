package store

// Languages are the languages the catalog keeps texts in (title_texts and the
// other *_texts tables), which are also the interface languages an account
// can choose (accounts.locale).
var Languages = []string{"ru", "en", "de"}

// TextLangs is the order a text is looked up in for lang: lang itself, then
// English, then the other catalog languages in the order of Languages. A text
// missing in one language falls back to the next one that has it.
func TextLangs(lang string) []string {
	out := make([]string, 0, len(Languages)+1)
	out = append(out, lang)
	if lang != "en" {
		out = append(out, "en")
	}
	for _, l := range Languages {
		if l != lang && l != "en" {
			out = append(out, l)
		}
	}
	return out
}
