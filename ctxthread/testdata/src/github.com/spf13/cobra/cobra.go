// Package cobra is a stub of github.com/spf13/cobra for the tests.
package cobra

import "context"

// Command is a command line command.
type Command struct {
	Use  string
	RunE func(cmd *Command, args []string) error
}

// Context returns the context the command was executed with.
func (c *Command) Context() context.Context { return nil }
