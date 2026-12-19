// Package testscript is a stub of github.com/rogpeppe/go-internal/testscript
// for the tests.
package testscript

// TestScript holds the state of one script.
type TestScript struct{}

// Params holds the commands a script can run.
type Params struct {
	Cmds map[string]func(ts *TestScript, neg bool, args []string)
}
