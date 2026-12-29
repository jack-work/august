package august

import (
	"errors"
	"regexp"
)

var ErrSecret = errors.New("a text looks like it holds a key or a password: name where it lives, never the thing itself")

var secretShapes = []*regexp.Regexp{
	regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY`),
	regexp.MustCompile(`AGE-SECRET-KEY-1[0-9A-Z]{20,}`),
	regexp.MustCompile(`\bgh[pousr]_[0-9A-Za-z]{30,}`),
	regexp.MustCompile(`\bgithub_pat_[0-9A-Za-z_]{30,}`),
	regexp.MustCompile(`\bsk-[0-9A-Za-z_-]{20,}`),
	regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`),
	regexp.MustCompile(`\bxox[abeprs]-[0-9A-Za-z-]{10,}`),
	regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}`),
	regexp.MustCompile(`\btskey-[a-z]+-[0-9A-Za-z-]{16,}`),
	regexp.MustCompile(`\b[0-9]{8,10}:AA[0-9A-Za-z_-]{33}`),
	regexp.MustCompile(`\beyJ[0-9A-Za-z_-]{10,}\.eyJ[0-9A-Za-z_-]{10,}\.[0-9A-Za-z_-]{10,}`),
	regexp.MustCompile(`(?i)\bbearer\s+[0-9a-z._~+/-]{24,}`),
}

var (
	saidSecret = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:password|passwd|passphrase|secret|token|api[_-]?key)["']?\s*[:=]\s*["']?([^\s"'<>{}]{12,})`)
	aDigit     = regexp.MustCompile(`[0-9]`)
	aPlace     = regexp.MustCompile(`^[/~@$.]`)
)

func secretIn(before, after World) error {
	old := map[string]bool{}
	for _, keys := range before {
		eachText(keys, func(s string) { old[s] = true })
	}
	found := false
	for _, keys := range after {
		eachText(keys, func(s string) { found = found || !old[s] && looksSecret(s) })
	}
	if found {
		return ErrSecret
	}
	return nil
}

func looksSecret(s string) bool {
	for _, shape := range secretShapes {
		if shape.MatchString(s) {
			return true
		}
	}
	for _, m := range saidSecret.FindAllStringSubmatch(s, -1) {
		if aDigit.MatchString(m[1]) && !aPlace.MatchString(m[1]) {
			return true
		}
	}
	return false
}

func eachText(value any, do func(string)) {
	switch v := value.(type) {
	case string:
		do(v)
	case object:
		for _, inner := range v {
			eachText(inner, do)
		}
	case []any:
		for _, inner := range v {
			eachText(inner, do)
		}
	}
}
