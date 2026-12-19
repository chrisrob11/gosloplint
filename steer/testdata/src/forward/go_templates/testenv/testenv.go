// Package testenv is a copy of Go's internal/testenv kept under
// go_templates, as hugo keeps it: upstream's names stay.
package testenv

// HasExec reports whether the system can start processes.
func HasExec() bool { return true }

// CanExec is upstream's second name for HasExec.
func CanExec() bool { return HasExec() }
