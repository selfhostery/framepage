package server

import (
	"strings"
	"testing"
)

func TestCheckEmail(t *testing.T) {
	ok := []string{"a@b.co", "victor@example.com", "first.last+tag@mail.example.org", "имя@пример.рф"}
	for _, e := range ok {
		if p := checkEmail(e); p != "" {
			t.Errorf("%q: got %q, want valid", e, p)
		}
	}
	bad := map[string]string{
		"":                                 problemRequired,
		"victor":                           problemInvalid,
		"@example.com":                     problemInvalid,
		"victor@":                          problemInvalid,
		"victor@localhost":                 problemInvalid,
		"victor@example.":                  problemInvalid,
		"victor@.com":                      problemInvalid,
		"vic tor@example.com":              problemInvalid,
		"a@b@example.com":                  problemInvalid,
		"victor@exa..mple.com":             problemInvalid,
		strings.Repeat("a", 250) + "@b.co": problemTooLong,
	}
	for e, want := range bad {
		if got := checkEmail(e); got != want {
			t.Errorf("%q: got %q, want %q", e, got, want)
		}
	}
}

func TestCheckPassword(t *testing.T) {
	cases := map[string]string{
		"":                         problemRequired,
		"Ab1!":                     problemTooShort,
		"abcdefghij":               problemWeak, // only lowercase
		"Abcdefghij":               problemWeak, // no digit, no symbol
		"Abcdefghi1":               problemWeak, // no symbol
		"abcdefgh1!":               problemWeak, // no uppercase
		"ABCDEFGH1!":               problemWeak, // no lowercase
		"Abcdefgh1!":               "",
		"Пароль надёжный 7":        "", // Cyrillic letters, space as a symbol
		strings.Repeat("Aa1!", 65): problemTooLong,
	}
	for p, want := range cases {
		if got := checkPassword(p); got != want {
			t.Errorf("%q: got %q, want %q", p, got, want)
		}
	}
}
