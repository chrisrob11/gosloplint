package match // want package:`sentinels \[ErrGone\] built \[\]`

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// statFile builds its own "does not exist", which the OS and a subprocess
// say too.
func statFile(path string) error {
	if path == "" {
		return fmt.Errorf("file %s does not exist", path)
	}
	return nil
}

func compose(args ...string) error { return exec.Command("docker", args...).Run() }

// The error of isMissing is of compose as well as of statFile, so a match
// on a sentinel of statFile's alone would miss the rest.
func isMissing(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "does not exist") || // want `this package builds this text: declare a sentinel or error type there, return it \(wrapped with %w\), and match it with errors.Is or errors.As. The error matched is not shown to come from there alone, and another producer \(the OS, a library, a subprocess\) may use the same words: keep the text match beside the new one for those$`
		strings.Contains(msg, "no such file") // want `syscall.ENOENT carries this message; match it with errors.Is\(err, fs.ErrNotExist\), and keep the text match beside it only for an error whose text comes from a subprocess or a remote system, which wraps nothing$`
}

func down(path string) error {
	if err := compose("down"); err != nil && !isMissing(err) {
		return err
	}
	if err := statFile(path); err != nil && !isMissing(err) {
		return err
	}
	return nil
}

// Here statFile alone set the error.
func isAbsent(path string) bool {
	err := statFile(path)
	return err != nil && strings.Contains(err.Error(), "does not exist") // want `this package builds this text: declare a sentinel or error type there, return it \(wrapped with %w\), and match it with errors.Is or errors.As$`
}

// inspect's text is no source of "executable file not found", though its
// last words are the same.
func inspect(path string) error { return fmt.Errorf("file not found: %s", path) }

var errStream = errors.New("stream closed")

func start(run func() error) int {
	if err := run(); err != nil && strings.Contains(err.Error(), "executable file not found") { // want `exec.ErrNotFound carries this text: where the error is of a program this process starts with os/exec, match it with errors.Is\(err, exec.ErrNotFound\); where another system reports it \(a container runtime, a remote shell\), only the text says so: keep the match, in one named helper$`
		return 1
	}
	return 0
}

func read(run func() error) int {
	if err := run(); err != nil && !strings.Contains(err.Error(), "input/output error") { // want `syscall.EIO carries this message; match it with errors.Is\(err, syscall.EIO\), and keep`
		return 1
	}
	return 0
}
