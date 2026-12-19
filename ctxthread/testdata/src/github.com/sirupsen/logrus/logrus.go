// Package logrus is a stub of github.com/sirupsen/logrus for the tests.
package logrus

import "context"

// Entry is a log entry. Context is nil unless WithContext set it.
type Entry struct {
	Context context.Context
}
