package match

import (
	"errors"
	"regexp"
	"strings"
)

var ErrGone = errors.New("record gone")

var errBusy = errors.New("Resource busy.")

const busy = "resource busy"

func contains(err error) bool {
	return strings.Contains(err.Error(), "timeout") // want `the text of err matched by strings.Contains: translate the producer's error once into a sentinel or typed error, and match it with errors.Is or errors.As`
}

func prefix(err error) bool {
	return strings.HasPrefix(err.Error(), "dial") // want `the text of err matched by strings.HasPrefix`
}

func suffix(err error) bool {
	return strings.HasSuffix(err.Error(), "refused") // want `the text of err matched by strings.HasSuffix`
}

func equalFold(err error) bool {
	return strings.EqualFold("TIMEOUT", err.Error()) // want `the text of err matched by strings.EqualFold`
}

func index(err error) bool {
	return strings.Index(err.Error(), "timeout") >= 0 // want `the text of err matched by strings.Index`
}

func compared(err error) bool {
	return "invalid cross-device link" == err.Error() // want `the text of err compared with ==`
}

func notEqual(err error) bool {
	return err.Error() != "eof" // want `the text of err compared with !=`
}

func viaVar(err error) bool {
	msg := err.Error()
	return strings.HasPrefix(msg, "dial") // want `the text of err matched by strings.HasPrefix`
}

func switched(err error) int {
	switch err.Error() { // want `the text of err switched on`
	case "timeout":
		return 1
	}
	return 0
}

func sentinelText(err error) bool {
	return err.Error() == ErrGone.Error() // want `the text of err compared with ==: that is the text of ErrGone; match it with errors.Is\(err, ErrGone\)`
}

func otherText(err, other error) bool {
	return err.Error() == other.Error() // want `the text of err compared with ==: translate`
}

func carried(err error) bool {
	return strings.Contains(err.Error(), "record gone") // want `ErrGone carries this message; match it with errors.Is\(err, ErrGone\)`
}

func carriedPart(err error) bool {
	return strings.Contains(err.Error(), busy) // want `errBusy carries this message`
}

func carriedSubstring(err error) bool {
	return strings.Contains(err.Error(), "busy") // want `the text of err matched by strings.Contains: translate`
}

func carriedContained(err error) bool {
	return strings.HasSuffix(err.Error(), "source busy") // want `errBusy carries this message`
}

var fixed = regexp.MustCompile("time(d )?out")

func matched(err error) bool {
	ok, _ := regexp.MatchString("time(d )?out", err.Error()) // want `the text of err matched by regexp.MatchString`
	return ok || fixed.MatchString(err.Error())              // want `the text of err matched by regexp.Regexp.MatchString`
}

type wrapper struct{ err error }

func (w wrapper) unwrapText() bool {
	return strings.Contains(w.err.Error(), "timeout") // want `the text of w.err matched by strings.Contains`
}
