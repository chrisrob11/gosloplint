package awsclient

import (
	"strings"

	"github.com/aws/smithy-go"
)

var _ smithy.APIError

// A package that imports smithy-go gets the SDK's errors, which carry the
// code in smithy.APIError.
func explain(err error) string {
	if strings.Contains(err.Error(), "ExpiredTokenException") { // want `"ExpiredTokenException" is an AWS error code, which the SDK's errors carry in smithy.APIError: match it with var ae smithy.APIError; errors.As\(err, &ae\) && ae.ErrorCode\(\) == "ExpiredTokenException", from github.com/aws/smithy-go`
		return "log in again"
	}
	return ""
}
