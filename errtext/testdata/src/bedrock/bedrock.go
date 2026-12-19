package bedrock

import (
	"strings"

	"github.com/aws/aws-sdk-go-v2/config"
)

var _, _ = config.Load()

// An AWS error code is carried by smithy.APIError, which errors.As reaches.
func explain(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "ExpiredTokenException"): // want `the text of err matched by strings.Contains: "ExpiredTokenException" is an AWS error code, which the SDK's errors carry in smithy.APIError: match it with var ae smithy.APIError; errors.As\(err, &ae\) && ae.ErrorCode\(\) == "ExpiredTokenException", from github.com/aws/smithy-go`
		return "log in again"
	case strings.Contains(msg, "failed to refresh cached credentials"): // want `the text of err matched by strings.Contains: no sentinel`
		return "refresh the credentials"
	}
	return ""
}
