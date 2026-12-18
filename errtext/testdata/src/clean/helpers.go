package clean

import (
	"regexp"
	"strings"
)

// A helper whose whole body is the match is the fix the fragile check
// asks for, whatever it returns: a value and whether it matched,
var chartValidation = regexp.MustCompile(`execution error at \([^()]*\): (.+)`)

func chartRefusal(err error) (string, bool) {
	m := chartValidation.FindStringSubmatch(err.Error())
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

// a hint, each of its ifs a match of the text,
func syntaxHint(err error) string {
	msg := err.Error()
	if strings.Contains(msg, "unexpected") || strings.Contains(msg, "expected") {
		return "check for a missing closing brace"
	}
	if strings.Contains(msg, "function") && strings.Contains(msg, "not defined") {
		return "unknown function"
	}
	if strings.Contains(msg, "unclosed") {
		return "the template is incomplete"
	}
	return "review the template syntax"
}

// or whether it answered, after doing so.
const invalidRegexMessage = "Invalid regular expression"

func refuseRegex(b *strings.Builder, err error, pattern string) bool {
	if pattern == "" || !strings.Contains(err.Error(), invalidRegexMessage) {
		return false
	}
	b.WriteString("400 label_regex: ")
	b.WriteString(pattern)
	return true
}

// A match against named constants alone is a wording declared once: the
// messages a remote sends over the wire, which no type survives.
const (
	errRemoteNoShare  = "remote doesn't share its quotas; update it"
	errRemoteReadOnly = "this key is read-only on the remote"
)

func remoteState(err error) string {
	switch {
	case err.Error() == errRemoteNoShare:
		return "old"
	case err.Error() == errRemoteReadOnly:
		return "refused"
	}
	return "unknown"
}
