package carried

import (
	"fmt"
	"strings"

	"example.com/profiles"
	"github.com/spf13/pflag"
)

var _ = pflag.ValueRequiredError{}

// needsArg is from larkcli: pflag's error type carries the text.
func needsArg(ferr error) bool {
	return strings.Contains(ferr.Error(), "flag needs an argument: --") // want `pflag.ValueRequiredError carries this text; match it with errors.As: var target \*pflag.ValueRequiredError; errors.As\(ferr, &target\)`
}

// launchStatus is from pinchtab: the text is returned with a sentinel.
func launchStatus(err error) int {
	if strings.Contains(err.Error(), "name cannot contain") { // want `profiles.ErrInvalidProfileName is returned with this text; match it with errors.Is\(err, profiles.ErrInvalidProfileName\)`
		return 400
	}
	return 500
}

var _ = profiles.Validate

// unconfigured is from artex: the sentinel is every refusal's, so
// errors.Is would call each one an unconfigured server.
func unconfigured(err error) bool {
	return strings.Contains(err.Error(), "has no administrator runtime profile") // want `profiles.ErrBadRequest is returned with this text, but with others too, so errors.Is with it would match more: keep the text match, in one named helper, until this case has an error of its own`
}

// Two words are in many errors' texts, another package's sentinel is not
// profiles', and %v wraps nothing: no errors.Is would find these.
func other(err error) int {
	switch {
	case strings.Contains(err.Error(), "cannot contain"): // want `no sentinel or error type in sight carries this text`
		return 1
	case strings.Contains(err.Error(), "store ended too early"): // want `package example.com/profiles builds this text`
		return 2
	case strings.Contains(err.Error(), "label is not usable"): // want `package example.com/profiles builds this text`
		return 3
	case strings.Contains(err.Error(), "the main checkout"): // want `package example.com/profiles builds this text`
		return 4
	case strings.Contains(err.Error(), "main checkout has"): // want `profiles.DirtyError carries this text; match it with errors.As`
		return 5
	}
	return 0
}

// bounded is from gh-aw: whether the text holds markup is not which error
// it is.
func bounded(fetch func() ([]byte, error), html bool) string {
	out, err := fetch()
	if err != nil {
		err = fmt.Errorf("health API request failed: %w: %s", err, out)
		message := err.Error()
		if html && (len(message) > 256 || strings.Contains(message, "<")) {
			return "health HTML request failed: response omitted"
		}
		return message
	}
	return ""
}
