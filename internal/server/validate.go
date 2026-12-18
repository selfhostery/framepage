package server

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Field problem codes sent in validation_failed responses. Clients translate
// them; keep them stable.
const (
	problemRequired = "required"
	problemTooShort = "too_short"
	problemTooLong  = "too_long"
	problemInvalid  = "invalid"
	// problemNotAllowed: a valid value that the current state doesn't accept
	// (a rating for a movie the user only plans to watch).
	problemNotAllowed = "not_allowed"
	problemWeak       = "weak"
	problemTaken      = "taken"
	// problemTypeOff: the value belongs to a type of titles the user turned off.
	problemTypeOff = "type_off"
)

// Limits clients show to the user as well; change them together.
const (
	emailMax       = 254
	displayNameMax = 64
	deviceNameMax  = 64 // the sessions.device column checks it too
	passwordMin    = 10
	passwordMax    = 256
)

// normalizeEmail trims and lower-cases; e-mails are case-insensitive here.
func normalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// checkEmail is a practical check, not full RFC 5322: one "@", something
// before it, a dotted domain after it, no spaces. Real proof of ownership
// would need a confirmation e-mail.
func checkEmail(e string) string {
	if e == "" {
		return problemRequired
	}
	if len(e) > emailMax {
		return problemTooLong
	}
	local, domain, ok := strings.Cut(e, "@")
	if !ok || local == "" || strings.Contains(domain, "@") || strings.ContainsAny(e, " \t\r\n") {
		return problemInvalid
	}
	dot := strings.LastIndex(domain, ".")
	if dot <= 0 || dot == len(domain)-1 || strings.Contains(domain, "..") {
		return problemInvalid
	}
	return ""
}

// checkDisplayName: the name is optional ("" clears it); the caller trims it first.
func checkDisplayName(n string) string {
	if utf8.RuneCountInString(n) > displayNameMax {
		return problemTooLong
	}
	return ""
}

// checkDeviceName: the name of the device an app signs in on ("Android ·
// Pixel 8"), required, at most deviceNameMax characters, no control or
// invisible format characters (Unicode Cc and Cf, such as U+200B), which
// would make one name look like another in a library of sessions; the caller
// trims it first.
func checkDeviceName(n string) string {
	switch {
	case n == "":
		return problemRequired
	case utf8.RuneCountInString(n) > deviceNameMax:
		return problemTooLong
	case !utf8.ValidString(n) || strings.ContainsFunc(n, isControlOrFormat):
		return problemInvalid
	}
	return ""
}

func isControlOrFormat(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
}

// checkPassword: 10–256 characters with a lowercase and an uppercase letter,
// a digit and a symbol (any alphabet counts).
func checkPassword(p string) string {
	n := utf8.RuneCountInString(p)
	switch {
	case n == 0:
		return problemRequired
	case n < passwordMin:
		return problemTooShort
	case n > passwordMax:
		return problemTooLong
	}
	var lower, upper, digit, symbol bool
	for _, c := range p {
		switch {
		case unicode.IsLower(c):
			lower = true
		case unicode.IsUpper(c):
			upper = true
		case unicode.IsDigit(c):
			digit = true
		case !unicode.IsLetter(c):
			symbol = true // punctuation, symbols, spaces
		}
	}
	if !(lower && upper && digit && symbol) {
		return problemWeak
	}
	return ""
}

// problems collects field problems; empty means valid.
type problems map[string]string

func (p problems) add(field, problem string) {
	if problem != "" {
		p[field] = problem
	}
}
