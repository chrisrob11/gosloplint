// Package domain has two interfaces of one implementation each: uow's
// interface returns Remotes, so fakes of it are written against Remotes, and
// uow only takes a Notes. From beads' remote.go.
package domain

type Remotes interface{ List() []string }

type remotes struct{}

func (*remotes) List() []string { return nil }

func NewRemotes() Remotes { return &remotes{} }

type Notes interface{ Read() string }

type notes struct{}

func (*notes) Read() string { return "" }

func NewNotes() Notes { return &notes{} } // want `sole-implementation: NewNotes returns the interface Notes, which only \*notes implements`
