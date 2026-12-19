package match // want package:`sentinels \[ErrGone\] built \[\]`

import (
	"bufio"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"example.com/store"
)

var ErrGone = errors.New("record gone")

var errBusy = errors.New("Resource busy.")

const busy = "resource busy"

// A text no error carries and this module does not build is fragile. Each
// func returns an int, so none is a helper that may hold the match.

func contains(err error) int {
	if strings.Contains(err.Error(), "timeout") { // want `the text of err matched by strings.Contains: no sentinel or error type in sight carries this text, so each match is a guess at wording that may change: if the producer's error type has a code or status that says the same, match that with errors.As; else put the match in one named helper, such as func isConnRefused\(err error\) bool, and call that everywhere \(if this module builds the error, declare a sentinel where it does instead\)`
		return 1
	}
	return 0
}

func prefix(err error) int {
	if strings.HasPrefix(err.Error(), "dial") { // want `the text of err matched by strings.HasPrefix: no sentinel`
		return 1
	}
	return 0
}

func equalFold(err error) int {
	if strings.EqualFold("NOGROUP", err.Error()) { // want `the text of err matched by strings.EqualFold: no sentinel`
		return 1
	}
	return 0
}

func index(err error) int {
	return strings.Index(err.Error(), "BUSYGROUP") // want `the text of err matched by strings.Index: no sentinel`
}

func viaVar(err error) int {
	msg := err.Error()
	if strings.HasPrefix(msg, "net::ERR_ABORTED") { // want `the text of err matched by strings.HasPrefix: no sentinel`
		return 1
	}
	return 0
}

func switched(err error) int {
	switch err.Error() { // want `the text of err switched on: no sentinel`
	case "msg_blocks_too_long":
		return 1
	}
	return 0
}

var fixed = regexp.MustCompile("time(d )?out")

func matched(err error) int {
	ok, _ := regexp.MatchString("time(d )?out", err.Error()) // want `the text of err matched by regexp.MatchString: no sentinel`
	if ok || fixed.MatchString(err.Error()) {                // want `the text of err matched by regexp.Regexp.MatchString: no sentinel`
		return 1
	}
	return 0
}

type wrapper struct{ err error }

func (w wrapper) unwrapText() int {
	return strings.Index(w.err.Error(), "timeout") // want `the text of w.err matched by strings.Index: no sentinel`
}

// An if on errors.Is that answers otherwise does not make the match after
// it a fallback.
func status(err error) int {
	if errors.Is(err, ErrGone) {
		return 410
	}
	if strings.Contains(err.Error(), "BUSYGROUP") { // want `the text of err matched by strings.Contains: no sentinel`
		return 409
	}
	return 500
}

// A text a sentinel of this package carries names the sentinel.

func sentinelText(err error) bool {
	return err.Error() == ErrGone.Error() // want `the text of err compared with ==: that is the text of ErrGone; match it with errors.Is\(err, ErrGone\)`
}

func carried(err error) bool {
	return strings.Contains(err.Error(), "record gone") // want `ErrGone carries this message; match it with errors.Is\(err, ErrGone\)`
}

func carriedPart(err error) bool {
	return strings.Contains(err.Error(), busy) // want `errBusy carries this message`
}

// Part of one, of fewer than three words, names it only in an error this
// package returned: "found" is in anyone's.
func carriedContained(err error) int {
	if strings.HasSuffix(err.Error(), "source busy") { // want `the text of err matched by strings.HasSuffix: no sentinel`
		return 1
	}
	if err := acquire(); strings.HasSuffix(err.Error(), "source busy") { // want `no sentinel`
		return 2
	}
	if err := acquire(); strings.Contains(err.Error(), "busy") { // want `no sentinel`
		return 3
	}
	if err := acquire(); strings.Contains(err.Error(), "Resource") { // want `errBusy carries this message`
		return 4
	}
	return 0
}

func acquire() error { return errBusy }

// A short text is too common to name the sentinel that holds it.
func carriedSubstring(err error) int {
	return strings.Index(err.Error(), "busy") // want `the text of err matched by strings.Index: no sentinel`
}

// A sentinel of an imported package, read from its fact, names it: by its
// message, or by a long enough part of it.

func imported(err error) bool {
	return strings.Contains(err.Error(), "store: record is locked by another writer") // want `store.ErrLocked carries this message; match it with errors.Is\(err, store.ErrLocked\)`
}

func importedPart(err error) bool {
	return strings.HasSuffix(err.Error(), "locked by another writer") // want `store.ErrLocked carries this message`
}

// A text of fewer than three words names no imported sentinel: many
// producers say "not found".
func importedGeneric(err error) int {
	if strings.Contains(err.Error(), "not found") { // want `the text of err matched by strings.Contains: no sentinel`
		return 1
	}
	if strings.HasSuffix(err.Error(), "already exists") { // want `the text of err matched by strings.HasSuffix: no sentinel`
		return 2
	}
	return 0
}

func noRows(err error) bool {
	return err.Error() == "sql: no rows in result set" // want `sql.ErrNoRows carries this message; match it with errors.Is\(err, sql.ErrNoRows\)`
}

var _ = sql.ErrNoRows

// A standard library text with no errors.New behind it names its error.

func refused(err error) bool {
	return strings.Contains(err.Error(), "connection refused") // want `syscall.ECONNREFUSED carries this message; match it with errors.Is\(err, syscall.ECONNREFUSED\)`
}

func missing(err error) bool {
	return strings.HasSuffix(err.Error(), "no such file or directory") // want `syscall.ENOENT carries this message; match it with errors.Is\(err, fs.ErrNotExist\)`
}

func timedOut(err error) bool {
	return strings.Contains(err.Error(), "i/o timeout") // want `a net.Error that timed out carries this message; match it with var ne net.Error; errors.As\(err, &ne\) && ne.Timeout\(\)`
}

// A helper is no excuse when an error carries the text.
func isEOF(err error) bool {
	return err.Error() == "EOF" // want `io.EOF carries this message; match it with errors.Is\(err, io.EOF\)`
}

// An error from a read path that holds "EOF" is io.EOF's.
func readLine(r *bufio.Reader) bool {
	_, err := r.ReadString('\n')
	return err != nil && strings.Contains(err.Error(), "EOF") // want `io.EOF carries this message; match it with errors.Is\(err, io.EOF\)`
}

// "EOF" inside a parser's message ("unexpected EOF") is part of its
// text, not io.EOF, which errors.Is would never find: no io.EOF fix, and
// the fragile match sits in a classifier, so it is not reported.
func syntaxHint(err error) string {
	if strings.Contains(err.Error(), "EOF") {
		return "the template is incomplete"
	}
	return ""
}

// A text this module builds names where: the fix is a sentinel there.

func quota(user string) error { return fmt.Errorf("quota exceeded for %s", user) }

func overQuota(err error) bool {
	return strings.HasPrefix(err.Error(), "quota exceeded for") // want `the text of err matched by strings.HasPrefix: this package builds this text: declare a sentinel or error type there, return it \(wrapped with %w\), and match it with errors.Is or errors.As`
}

func expired(err error) bool {
	return strings.Contains(err.Error(), "lease expired on") // want `package example.com/store builds this text`
}

func conflict(err error) bool {
	return strings.HasPrefix(err.Error(), "write conflict on key") // want `store.ConflictError carries this text; match it with errors.As: var target \*store.ConflictError; errors.As\(err, &target\)`
}

var _ = store.Renew
