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
	if strings.Contains(err.Error(), "cannot contain") { // want `profiles.ErrInvalidProfileName is returned with this text; match it with errors.Is\(err, profiles.ErrInvalidProfileName\)`
		return 400
	}
	return 500
}

var _ = profiles.Validate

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
