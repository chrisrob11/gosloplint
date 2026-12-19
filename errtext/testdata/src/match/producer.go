package match

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"example.com/errfmt"
	"example.com/kube"
	"example.com/store"
	"github.com/moby/moby/client"
)

// This package builds "out of range" through errfmt.Errorf, a wrapper of
// fmt.Errorf: its producer is the fix, not strconv.ErrRange, whose message
// is "value out of range".

func moveWindow(ws int) error { return errfmt.Errorf("workspace %d out of range (1-%d)", ws, 9) }

func resolve(target string) error { return errfmt.Errorf("window %q has no PTY", target) }

func newWindowErr(err error) int {
	if strings.Contains(err.Error(), "out of range") { // want `the text of err matched by strings.Contains: this package builds this text`
		return 1
	}
	if strings.Contains(err.Error(), "has no PTY") { // want `this package builds this text`
		return 2
	}
	return 0
}

// A standard library sentinel is named when the text is all its message.
func parseErr(err error) bool {
	return strings.HasSuffix(err.Error(), "value out of range") // want `strconv.ErrRange carries this message; match it with errors.Is\(err, strconv.ErrRange\)`
}

// So is one whose message, after its package's prefix, is the text, when
// the text says more than three words.
func noRowsLeft(err error) bool {
	return strings.Contains(err.Error(), "no rows in result set") // want `sql.ErrNoRows carries this message`
}

// A constant of another package is that package's wording, which it
// should carry in a sentinel: the match is fragile.
func unknownWord(err error) int {
	if strings.HasPrefix(err.Error(), store.UnknownWord) { // want `the text of err matched by strings.HasPrefix: no sentinel`
		return 1
	}
	return 0
}

// Part of its message names no standard library sentinel: io.ErrNoProgress
// says "multiple Read calls return no data or error", but this text may be
// anyone's.
func readErr(err error) int {
	if strings.Contains(err.Error(), "return no data or error") { // want `the text of err matched by strings.Contains: no sentinel`
		return 1
	}
	return 0
}

var _ = io.ErrNoProgress

var _ = strconv.ErrRange

// An error from the Kubernetes API, here through this module's own call
// into its client, carries its case in its type.
func suspend(name string) int {
	err := kube.Suspend(name)
	if err != nil && strings.Contains(err.Error(), "not found") { // want `the text of err matched by strings.Contains: err comes from the Kubernetes API, whose errors carry this case in their type: match it with apierrors.IsNotFound\(err\), from k8s.io/apimachinery/pkg/api/errors`
		return 404
	}
	return 500
}

// So does the Docker client's failure to reach its daemon.
func ping() int {
	cli, err := client.New()
	if err != nil {
		return 1
	}
	err = cli.Ping()
	if strings.Contains(err.Error(), "Cannot connect to the Docker daemon") { // want `err comes from the Docker client, whose errors carry this case in their type: match it with client.IsErrConnectionFailed\(err\), from github.com/moby/moby/client`
		return 2
	}
	return 0
}

// A long function whose ifs do not all test the text is no helper: its
// matches are reported.
func hint(err error, verbose bool) string {
	msg := err.Error()
	if verbose {
		return msg
	}
	if strings.Contains(msg, "unexpected") { // want `the text of err matched by strings.Contains: no sentinel`
		return "check the braces"
	}
	if strings.Contains(msg, "unclosed") { // want `the text of err matched by strings.Contains: no sentinel`
		return "close the action"
	}
	return "see the template docs"
}

// A text given to a helper that returns an error is built here, though
// the helper wraps it in a struct rather than errors.New.
type inputError struct{ Message string }

func (e *inputError) Error() string { return e.Message }

func plainError(message string) error { return &inputError{Message: message} }

func permissionOf(login string) error {
	if login == "" {
		return plainError("external_read_budget_exhausted")
	}
	return nil
}

func dependency(login string) error {
	if err := permissionOf(login); err != nil {
		if err.Error() == "external_read_budget_exhausted" { // want `the text of err compared with ==: this package builds this text`
			return err
		}
	}
	return nil
}

// So is a word of a format with verbs this package builds: no sentinel
// can carry such an error, so the fix is at the producer.
func extract(n int) error { return fmt.Errorf("archive exceeds %d MiB limit", n) }

func reason(err error) string {
	if strings.Contains(err.Error(), "exceeds") && strings.Contains(err.Error(), "limit") { // want `this package builds this text` `this package builds this text`
		return "archive exceeds size limit"
	}
	return "connection failed"
}

func extractAll() string { return reason(extract(3)) }
