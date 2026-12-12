package clean

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
)

var ErrGone = errors.New("record gone")

// matchedByIdentity is the fix: errors.Is sees through wrapping.
func matchedByIdentity(err error) bool {
	return errors.Is(err, ErrGone) || errors.Is(err, fs.ErrNotExist)
}

type codeError struct{ code int }

func (e *codeError) Error() string { return fmt.Sprint(e.code) }

func matchedByType(err error) bool {
	var ce *codeError
	return errors.As(err, &ce) && ce.code == 7
}

// wrapped is returned with %w, so a caller's errors.Is still matches.
func wrapped(err error) error {
	return fmt.Errorf("loading: %w", err)
}

// search looks for a value in a message: it says nothing of which error.
func search(err error, path string) bool {
	return strings.Contains(err.Error(), path)
}

func asserted(err error, want string) bool {
	return err.Error() == want
}

func hasText(err error) bool {
	return err.Error() != ""
}

func reassigned(err error) bool {
	msg := err.Error()
	msg = strings.ToLower(msg)
	return strings.HasPrefix(msg, "dial")
}

func addressed(err error) bool {
	msg := err.Error()
	lower(&msg)
	return strings.HasPrefix(msg, "dial")
}

func lower(s *string) { *s = strings.ToLower(*s) }

func notAnError(name string) bool {
	return strings.Contains(name, "timeout") || strings.HasPrefix("timeout", "time")
}

type coded struct{}

func (coded) Error(code int) string { return fmt.Sprint(code) }

func notTheErrorMethod(c coded) bool {
	return strings.Contains(c.Error(1), "7")
}

type labelled struct{ err error }

// Error builds the text; it may look at the wrapped error's.
func (l labelled) Error() string {
	if strings.HasPrefix(l.err.Error(), "dial") {
		return "network: " + l.err.Error()
	}
	return l.err.Error()
}

// patternFromCaller matches a pattern the caller chose.
func patternFromCaller(err error, pattern string, re *regexp.Regexp) bool {
	ok, _ := regexp.MatchString(pattern, err.Error())
	return ok || re.MatchString(err.Error())
}

func notAMatch(err error) []string {
	return strings.Split(err.Error(), ":")
}

func ignored(err error) bool {
	//gosloplint:ignore errtext the vendor API returns only this text
	return strings.HasSuffix(err.Error(), "gone")
}
