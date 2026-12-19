// Package logrus is a stub of github.com/sirupsen/logrus for the tests.
package logrus

import "context"

// Entry is a log entry. Context is nil unless WithContext set it.
type Entry struct {
	Context context.Context
}

// printer is what SetPrinter takes, as gorm's SetLogger takes its logger.
type printer interface{ Print(v ...any) }

// SetPrinter sends what is logged to p.
func SetPrinter(p printer) { _ = p }
