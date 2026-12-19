// Package smithy stands in for github.com/aws/smithy-go.
package smithy

// APIError is an AWS service error.
type APIError interface{ ErrorCode() string }
