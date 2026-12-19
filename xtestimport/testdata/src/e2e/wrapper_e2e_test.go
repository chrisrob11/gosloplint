// Not reported: an end-to-end test builds the program and runs it from
// outside, by design.
package e2e_test

import (
	"os/exec"
	"testing"
)

func TestWrapper(t *testing.T) {
	build := exec.Command("go", "build", "-o", "bin", "./testdata/wrapper")
	_ = build.Run()
	_ = exec.Command("bin").Run()
}
