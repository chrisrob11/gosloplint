package failpoint

import (
	"strings"

	"example.com/pkg/expect"
)

// Kill is from etcd's tests module: the text is built by another module of
// the repository, replaced by its directory, so declare the error there.
func Kill() bool {
	err := expect.Wait(1)
	return err != nil && !strings.Contains(err.Error(), "unexpected exit code") // want `package example.com/pkg/expect builds this text: declare a sentinel or error type there`
}
