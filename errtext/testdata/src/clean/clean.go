package clean // want package:`sentinels \[ErrGone\] built \[\]`

import (
	"context"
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

func ignored(err error) int {
	//gosloplint:ignore errtext:fragile the vendor API returns only this text
	return strings.Index(err.Error(), "gone")
}

// A match ORed with errors.Is on the same error is a fallback for a
// producer that does not wrap.
func canceled(err error) bool {
	return errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "operation was canceled")
}

// So is one ANDed with its negation.
func ignorable(err error) error {
	if err != nil && !errors.Is(err, fs.ErrExist) && !strings.Contains(err.Error(), "remote already exists") {
		return err
	}
	return nil
}

// And so is the statement after an if on it that returns, when it gives
// the same answer.
func classify(err error) string {
	if errors.Is(err, fs.ErrNotExist) {
		return "missing"
	}
	msg := err.Error()
	if strings.Contains(msg, "binary not found") {
		return "missing"
	}
	return "unknown"
}

func retryStartup(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "deadline exceeded")
}

type apiError struct{ code string }

func (e apiError) Error() string { return e.code }

func tooLong(err error) bool {
	var ae apiError
	if errors.As(err, &ae) {
		return ae.code == "msg_blocks_too_long"
	}
	return err != nil && err.Error() == "msg_blocks_too_long"
}

// A small named predicate on an error is the fix for a text no sentinel
// carries: the match inside it is not reported.
func isNoGroup(err error) bool {
	return err != nil && strings.Contains(err.Error(), "NOGROUP")
}

func isIgnorableLaunchError(err error) bool {
	if err == nil {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "exit status 5") ||
		strings.Contains(msg, "No such process") ||
		strings.Contains(msg, "Could not find service")
}

var pushRace = regexp.MustCompile(`(?i)rejected.*fetch first`)

func isPushRace(err error) bool {
	if err == nil {
		return false
	}
	return pushRace.MatchString(err.Error())
}

// Comparing two errors' texts with each other, to merge or deduplicate
// them, names no error to match with errors.Is.
func sameText(err, other error) bool {
	return err.Error() == other.Error()
}

// Pulling pieces out of a tool's output with submatches is reading data,
// not deciding which error it is.
var verifyDir = regexp.MustCompile(`dir has been modified \((.*?)\)`)

func modifiedDirs(err error) []string {
	var dirs []string
	for _, m := range verifyDir.FindAllStringSubmatch(err.Error(), -1) {
		dirs = append(dirs, m[1])
	}
	return dirs
}
