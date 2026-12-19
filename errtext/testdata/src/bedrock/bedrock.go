package bedrock

import (
	"strings"

	"github.com/aws/aws-sdk-go-v2/config"
)

var _, _ = config.Load()

// This package loads AWS config but reaches AWS through another SDK,
// whose errors are its own type, not smithy.APIError: errors.As with
// smithy.APIError would miss them, so no AWS code fix is named.
func explain(err error) int {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "ExpiredTokenException"): // want `the text of err matched by strings.Contains: no sentinel`
		return 1
	case strings.Contains(msg, "failed to refresh cached credentials"): // want `the text of err matched by strings.Contains: no sentinel`
		return 2
	}
	return 0
}
