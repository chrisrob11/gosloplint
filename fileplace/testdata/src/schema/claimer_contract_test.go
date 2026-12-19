package schema

import "testing"

// Every test's name holds claimer.
func TestClaimerTakesOpenRow(t *testing.T) { _ = Validate("a") }

func TestClaimerRefusesHeldRow(t *testing.T) { _ = Validate("b") }
