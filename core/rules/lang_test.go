package rules

import (
	"strings"
	"testing"

	"litagent/core/model"
)

func bookWithLang(lang string, text string) *model.Book {
	return &model.Book{
		Meta: model.Metadata{Lang: lang, Title: "Test"},
		Bodies: []*model.Body{{Sections: []*model.Section{{
			Content: []model.Block{&model.Paragraph{
				Inlines: []model.Inline{&model.Text{Value: text}},
			}},
		}}}},
	}
}

func TestDetectLang(t *testing.T) {
	cases := []struct {
		name string
		book *model.Book
		want string
	}{
		{"ru tag", bookWithLang("ru", "Текст"), LangRU},
		{"ru-RU tag", bookWithLang("ru-RU", "Текст"), LangRU},
		{"en tag", bookWithLang("en", "Text"), LangEN},
		{"en-US tag", bookWithLang("en-US", "Text"), LangEN},
		{"mixed case tag", bookWithLang("EN_gb", "Text"), LangEN},
		{"other language", bookWithLang("de", "Das ist ein Text."), LangUniversal},
		{"missing lang, russian text", bookWithLang("", "Это длинный русский текст для проверки языка."), LangRU},
		{"missing lang, english text", bookWithLang("", "It is a long English text and the language is clear."), LangEN},
		{"missing lang, french-like latin", bookWithLang("", "Ceci est un texte en français avec des mots."), LangUniversal},
		{"empty book", bookWithLang("", ""), LangUniversal},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DetectLang(c.book); got != c.want {
				t.Errorf("DetectLang = %q, want %q", got, c.want)
			}
		})
	}

	b := bookWithLang("", "This is an English sentence and the text is clear enough.")
	if got := DetectLang(b); got != LangEN || b.Meta.Lang != LangEN {
		t.Errorf("missing lang resolved to profile %q, meta %q; want en/en", got, b.Meta.Lang)
	}
}

func profileHas(t *testing.T, lang, id string) bool {
	t.Helper()
	for _, m := range CatalogFor(lang) {
		if m.ID == id {
			return true
		}
	}
	return false
}

func TestLanguageProfiles(t *testing.T) {
	if !profileHas(t, LangRU, "quotes") || !profileHas(t, LangRU, "nbsp-prep") {
		t.Error("ru profile lost Russian rules")
	}
	if profileHas(t, LangRU, "quotes-en") || profileHas(t, LangRU, "nbsp-honorific-en") {
		t.Error("ru profile contains English-only rules")
	}

	if !profileHas(t, LangEN, "quotes-en") || !profileHas(t, LangEN, "sp-after-close-en") || !profileHas(t, LangEN, "nbsp-honorific-en") {
		t.Error("en profile missing English rules")
	}
	for _, id := range []string{"quotes", "dehyph", "nbsp-prep", "nbsp-abbr", "nbsp-dash", "dash-endash"} {
		if profileHas(t, LangEN, id) {
			t.Errorf("en profile contains Russian-only rule %q", id)
		}
	}

	if !profileHas(t, LangUniversal, "ctrl-clean") || !profileHas(t, LangUniversal, "dash-range") || !profileHas(t, LangUniversal, "missing-images") {
		t.Error("universal profile missing common rules")
	}
	for _, id := range []string{"quotes", "quotes-en", "dehyph", "nbsp-prep", "dash-endash", "nbsp-honorific-en"} {
		if profileHas(t, LangUniversal, id) {
			t.Errorf("universal profile contains language-specific rule %q", id)
		}
	}

	for _, lang := range []string{LangRU, LangEN, LangUniversal} {
		cat := CatalogFor(lang)
		ids := DefaultApplyIDsFor(lang)
		if len(cat) != len(ids) {
			t.Errorf("%s: catalog %d != default ids %d", lang, len(cat), len(ids))
		}
		seen := map[string]bool{}
		for _, m := range cat {
			if seen[m.ID] {
				t.Errorf("%s: duplicate rule %q in catalog", lang, m.ID)
			}
			seen[m.ID] = true
		}
	}
}

func applyEn(s string) string {
	book := bookWithLang("en", s)
	DefaultEngineFor(LangEN).Run(book)
	p := book.Bodies[0].Sections[0].Content[0].(*model.Paragraph)
	return p.Inlines[0].(*model.Text).Value
}

func applyRu(s string) string {
	book := bookWithLang("ru", s)
	DefaultEngineFor(LangRU).Run(book)
	p := book.Bodies[0].Sections[0].Content[0].(*model.Paragraph)
	return p.Inlines[0].(*model.Text).Value
}

func TestEnglishTypography(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"straight double quotes", `She said, "Hello," and left.`, `She said, “Hello,” and left.`},
		{"nested straight quotes", `She said, "He said, "wait", then left."`, `She said, “He said, ‘wait’, then left.”`},
		{"existing curly quotes untouched", `She said “hello” to him.`, `She said “hello” to him.`},
		{"space before opening quote kept", `She said “hello”.`, `She said “hello”.`},
		{"space after opening quote removed", `She said “ hello”.`, `She said “hello”.`},
		{"apostrophe in word", `I don't know, don't you?`, `I don’t know, don’t you?`},
		{"space after closing quote", `“Hi!”she said.`, `“Hi!” she said.`},
		{"space after bracket", `(text)word`, `(text) word`},
		{"honorific nbsp", `Mr. Smith met Dr. Jones.`, "Mr.\u00a0Smith met Dr.\u00a0Jones."},
		{"hyphenated word untouched", `well-known author`, `well-known author`},
		{"spaced en dash untouched", `London – Paris`, `London – Paris`},
		{"spaced hyphen to em dash", `London - Paris`, `London — Paris`},
		{"numeric range en dash", `1941-1945`, `1941–1945`},
		{"ellipsis", `wait...`, `wait…`},
		{"percent unchanged in en", `50 %`, `50 %`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := applyEn(c.in); got != c.want {
				t.Errorf("in %q: got %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestRussianProfileUnchangedOnEnglishPunctuation(t *testing.T) {
	// Russian profile still uses guillemets, as before.
	if got := applyEn(`"Hello"`); !strings.Contains(got, "“") {
		t.Errorf("en quotes = %q", got)
	}
	ru := applyRu(`"Привет"`)
	if ru != "«Привет»" {
		t.Errorf("ru quotes = %q, want «Привет»", ru)
	}
}
