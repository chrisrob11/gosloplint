package schema

import "testing"

// schema_ is a prefix the siblings share, and fetch is in the name.
func TestFetchNamesPicksSetAsideBefore(t *testing.T) { _ = Validate("fetch") }
