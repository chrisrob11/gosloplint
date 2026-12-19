package expect

import "fmt"

// Wait is from etcd's pkg/expect, a module of its own in the repository.
func Wait(code int) error {
	if code != 0 {
		return fmt.Errorf("unexpected exit code [%d] after running", code)
	}
	return nil
}
