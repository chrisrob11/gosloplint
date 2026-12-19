package schema

import "testing"

// The words of the file's name are in the test's, in another order.
func TestSandboxMCPTrustedBotsSchema(t *testing.T) { _ = Validate("bots") }
