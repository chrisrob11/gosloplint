package clean

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Reason is why a launch failed.
type Reason string

// ClassifyLaunch is the named helper already: every branch asks what the
// error is. From pinchtab's launch_failure.go.
func ClassifyLaunch(err error) Reason {
	if err == nil {
		return ""
	}
	if r, ok := carriedReason(err); ok {
		return r
	}
	msg := err.Error()
	if strings.Contains(msg, "chromium is missing") {
		return "missing"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if strings.Contains(msg, "process exited early") || strings.Contains(msg, "devtools not ready") {
		return "exited"
	}
	return "unknown"
}

func carriedReason(err error) (Reason, bool) { return "", false }

type client struct{ bedrock bool }

// explain says what to do about a service's rejection: a helper whose answer
// is an error. "not found" is the service's word, though this package says
// it too. From open-code-review's client.go.
func (c *client) explain(model string, err error) error {
	if err == nil || !c.bedrock {
		return err
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "inference profile") && strings.Contains(msg, "not found"):
		return fmt.Errorf("model %q is not offered here: %w", model, err)
	case strings.Contains(msg, "AccessDenied"):
		return fmt.Errorf("no access to %q: %w", model, err)
	}
	return err
}

func pick(name string) error { return fmt.Errorf("model %q not found", name) }

// example chooses an example by the type a schema error names: "string" is
// one of this package's own words, and proves nothing. From gh-aw's
// schema_validation.go.
func example(err error, field string, known map[string]string) string {
	if ex, ok := known[field]; ok {
		return ex
	}
	msg := err.Error()
	if strings.Contains(msg, "string") {
		return field + ": value"
	}
	if strings.Contains(msg, "boolean") {
		return field + ": true"
	}
	if strings.Contains(msg, "array") {
		return field + ": [a]"
	}
	return ""
}

func wantString(v any) error { return fmt.Errorf("%v is not a string", v) }

type validationError struct{ msg string }

func (e *validationError) Error() string { return e.msg }

// isPathMissing asks it of several errors. From prometheus' openapi.go.
func isPathMissing(errs []*validationError) bool {
	for _, err := range errs {
		msg := err.Error()
		if strings.Contains(msg, "path") && strings.Contains(msg, "not in the document") {
			return true
		}
	}
	return false
}

var sourceLine = regexp.MustCompile(`\n\s+\d+ \|`)

// sourceContext cuts the text where the source starts: data. From gh-aw's
// frontmatter_error.go.
func sourceContext(line int, err error) (int, string) {
	msg := err.Error()
	if loc := sourceLine.FindStringIndex(msg); loc != nil {
		return line, msg[loc[0]+1:]
	}
	return line, ""
}
